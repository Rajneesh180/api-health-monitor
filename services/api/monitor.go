package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

const maxEndpoints = 256
const maxEvents = 256

type Config struct {
	URL string `json:"url"`
	IntervalSeconds int `json:"interval_seconds"`
	TimeoutMS int `json:"timeout_ms"`
	Retries int `json:"retries"`
}

func (c *Config) validate() error {
	if len(c.URL) > 2048 {
		return errors.New("URL too long")
	}
	if err := validateURL(c.URL); err != nil {
		return err
	}
	if c.IntervalSeconds == 0 { c.IntervalSeconds = 30 }
	if c.TimeoutMS == 0 { c.TimeoutMS = 3000 }
	if c.IntervalSeconds < 5 || c.IntervalSeconds > 86400 || c.TimeoutMS < 100 || c.TimeoutMS > 10000 || c.Retries < 0 || c.Retries > 3 {
		return errors.New("interval must be 5–86400 seconds, timeout 100–10000 ms, retries 0–3")
	}
	return nil
}

type Endpoint struct {
	ID string `json:"id"`
	Config Config `json:"config"`
	Status string `json:"status"`
	LastResult *ProbeResult `json:"last_result,omitempty"`
	NextCheck time.Time `json:"next_check"`
	Checks uint64 `json:"checks"`
	InFlight bool `json:"in_flight"`
	candidate string
	streak int
}

type Event struct {
	ID uint64 `json:"id"`
	EndpointID string `json:"endpoint_id"`
	From string `json:"from"`
	To string `json:"to"`
	At time.Time `json:"at"`
}

type job struct { id string; config Config }

type Monitor struct {
	mu sync.Mutex
	endpoints map[string]*Endpoint
	events []Event
	nextID uint64
	nextEvent uint64
	jobs chan job
	check func(context.Context, Config) ProbeResult
	workers int
	storePath string
}

func NewMonitor(workers int, check func(context.Context, Config) ProbeResult) *Monitor {
	if workers < 1 { panic("workers must be positive") }
	return &Monitor{endpoints: make(map[string]*Endpoint), jobs: make(chan job, workers*2), check: check, workers: workers}
}

func (m *Monitor) Register(cfg Config) (Endpoint, error) {
	if err := cfg.validate(); err != nil { return Endpoint{}, err }
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.endpoints) >= maxEndpoints { return Endpoint{}, errors.New("endpoint capacity reached") }
	for _, ep := range m.endpoints {
		if ep.Config.URL == cfg.URL { return Endpoint{}, errors.New("endpoint already registered") }
	}
	m.nextID++
	ep := &Endpoint{ID: fmt.Sprint(m.nextID), Config: cfg, Status: "unknown", NextCheck: time.Now().UTC()}
	m.endpoints[ep.ID] = ep
	if err := m.saveLocked(); err != nil {
		delete(m.endpoints, ep.ID)
		return Endpoint{}, err
	}
	return *ep, nil
}

func (m *Monitor) List() []Endpoint {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Endpoint, 0, len(m.endpoints))
	for _, ep := range m.endpoints { out = append(out, *ep) }
	sort.Slice(out, func(i,j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (m *Monitor) Remove(id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ep, ok := m.endpoints[id]
	if !ok { return false, nil }
	delete(m.endpoints, id)
	if err := m.saveLocked(); err != nil {
		m.endpoints[id] = ep
		return false, err
	}
	return true, nil
}

func (m *Monitor) Events() []Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Event{}, m.events...)
}

func (m *Monitor) schedule(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	due := make([]*Endpoint, 0)
	for _, ep := range m.endpoints {
		if !ep.InFlight && !ep.NextCheck.After(now) { due = append(due, ep) }
	}
	sort.Slice(due, func(i,j int) bool {
		if due[i].NextCheck.Equal(due[j].NextCheck) { return due[i].ID < due[j].ID }
		return due[i].NextCheck.Before(due[j].NextCheck)
	})
	for _, ep := range due {
		select {
		case m.jobs <- job{ep.ID, ep.Config}:
			ep.InFlight = true
		default:
			return
		}
	}
}

func (m *Monitor) complete(id string, result ProbeResult) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ep, ok := m.endpoints[id]
	if !ok { return }
	ep.InFlight = false
	ep.NextCheck = time.Now().UTC().Add(time.Duration(ep.Config.IntervalSeconds)*time.Second)
	ep.LastResult = &result
	ep.Checks++
	if result.Status == ep.Status {
		ep.candidate, ep.streak = "", 0
		return
	}
	if result.Status != ep.candidate {
		ep.candidate, ep.streak = result.Status, 1
	} else { ep.streak++ }
	if ep.Status != "unknown" && ep.streak < 2 { return }
	from := ep.Status
	ep.Status, ep.candidate, ep.streak = result.Status, "", 0
	// Initial observations establish baseline, not incident notifications.
	if from == "unknown" { return }
	m.nextEvent++
	if len(m.events) == maxEvents {
		copy(m.events, m.events[1:])
		m.events = m.events[:maxEvents-1]
	}
	m.events = append(m.events, Event{m.nextEvent, id, from, ep.Status, time.Now().UTC()})
}

func (m *Monitor) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for i := 0; i < m.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done(): return
				case j := <-m.jobs:
					if ctx.Err() != nil { return }
					m.mu.Lock()
					_, exists := m.endpoints[j.id]
					m.mu.Unlock()
					if exists { m.complete(j.id, m.check(ctx, j.config)) }
				}
			}
		}()
	}
	tick := time.NewTicker(250*time.Millisecond)
	defer tick.Stop()
	defer wg.Wait()
	m.schedule(time.Now())
	for {
		select {
		case <-ctx.Done(): return
		case now := <-tick.C: m.schedule(now)
		}
	}
}
