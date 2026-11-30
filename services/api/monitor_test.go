package main

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testConfig(i int) Config {
	return Config{URL: fmt.Sprintf("https://example.com/%d", i), IntervalSeconds: 5, TimeoutMS: 100}
}

func TestTransitions(t *testing.T) {
	m := NewMonitor(1, nil)
	ep, err := m.Register(testConfig(1))
	if err != nil { t.Fatal(err) }
	for _, state := range []string{"healthy", "unreachable", "healthy", "unreachable", "unreachable", "unreachable", "healthy", "healthy"} {
		m.complete(ep.ID, ProbeResult{Status: state})
	}
	events := m.Events()
	if len(events) != 2 || events[0].From != "healthy" || events[0].To != "unreachable" || events[1].To != "healthy" {
		t.Fatalf("unexpected transitions: %+v", events)
	}
	if m.List()[0].Checks != 8 { t.Fatal("check count mismatch") }
}

func TestQueueBackpressureAndNoOverlap(t *testing.T) {
	m := NewMonitor(2, nil)
	for i := 0; i < 8; i++ {
		if _, err := m.Register(testConfig(i)); err != nil { t.Fatal(err) }
	}
	now := time.Now().Add(time.Second)
	m.schedule(now)
	m.schedule(now)
	if len(m.jobs) != 4 { t.Fatalf("queue length = %d", len(m.jobs)) }
	seen := map[string]bool{}
	for len(m.jobs) > 0 {
		j := <-m.jobs
		if seen[j.id] { t.Fatal("duplicate job") }
		seen[j.id] = true
	}
	m.schedule(now)
	for len(m.jobs) > 0 {
		j := <-m.jobs
		if seen[j.id] { t.Fatal("in-flight endpoint scheduled twice") }
		seen[j.id] = true
	}
	if len(seen) != 8 { t.Fatalf("scheduled %d endpoints", len(seen)) }
}

func TestConcurrentDuplicateRegistration(t *testing.T) {
	m := NewMonitor(2, nil)
	var wg sync.WaitGroup
	var success atomic.Int32
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := m.Register(testConfig(1)); err == nil { success.Add(1) }
		}()
	}
	wg.Wait()
	if success.Load() != 1 || len(m.List()) != 1 { t.Fatal("duplicate registration accepted") }
}

func TestWorkerBoundAndShutdown(t *testing.T) {
	var active, peak atomic.Int32
	started := make(chan struct{}, 8)
	m := NewMonitor(2, func(ctx context.Context, c Config) ProbeResult {
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {}
		started <- struct{}{}
		<-ctx.Done()
		return ProbeResult{Status: "unreachable"}
	})
	for i := 0; i < 8; i++ { if _, err := m.Register(testConfig(i)); err != nil { t.Fatal(err) } }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	for i := 0; i < 2; i++ {
		select { case <-started: case <-time.After(2*time.Second): t.Fatal("worker did not start") }
	}
	cancel()
	select { case <-done: case <-time.After(2*time.Second): t.Fatal("shutdown blocked") }
	if peak.Load() != 2 || active.Load() != 0 { t.Fatal("worker bound or shutdown violated") }
}

func TestRemovedJobCannotRestoreEndpoint(t *testing.T) {
	m := NewMonitor(1, nil)
	ep, _ := m.Register(testConfig(1))
	m.Remove(ep.ID)
	m.complete(ep.ID, ProbeResult{Status:"healthy"})
	if len(m.List()) != 0 { t.Fatal("deleted endpoint restored") }
}

func BenchmarkSchedule256(b *testing.B) {
	m := NewMonitor(128, nil)
	for i := 0; i < 256; i++ { if _, err := m.Register(testConfig(i)); err != nil { b.Fatal(err) } }
	now := time.Now().Add(time.Second)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.schedule(now)
		for len(m.jobs) > 0 { j := <-m.jobs; m.endpoints[j.id].InFlight = false }
	}
}
