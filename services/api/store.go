package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

var errStorage = errors.New("configuration storage unavailable")

type storedEndpoint struct {
	ID string `json:"id"`
	Config Config `json:"config"`
}

type snapshot struct {
	Version int `json:"version"`
	NextID uint64 `json:"next_id"`
	Endpoints []storedEndpoint `json:"endpoints"`
}

// openStore is called before the scheduler starts. Only configuration is
// persisted; observed health is re-established after each process restart.
func (m *Monitor) openStore(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil { return err }
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		m.storePath = path
		return m.saveLocked()
	}
	if err != nil { return err }
	defer f.Close()
	const maxSize = 2 << 20
	info, err := f.Stat()
	if err != nil { return err }
	if info.Size() > maxSize { return errors.New("configuration snapshot too large") }
	d := json.NewDecoder(io.LimitReader(f, maxSize))
	d.DisallowUnknownFields()
	var s snapshot
	if err := d.Decode(&s); err != nil { return err }
	if err := d.Decode(new(any)); err != io.EOF { return errors.New("trailing snapshot data") }
	if s.Version != 1 || len(s.Endpoints) > maxEndpoints { return errors.New("unsupported configuration snapshot") }
	endpoints := make(map[string]*Endpoint)
	urls := make(map[string]bool)
	for _, item := range s.Endpoints {
		id, err := strconv.ParseUint(item.ID, 10, 64)
		if err != nil || id == 0 || id > s.NextID || strconv.FormatUint(id,10) != item.ID || endpoints[item.ID] != nil || urls[item.Config.URL] {
			return errors.New("invalid or duplicate endpoint identity")
		}
		if err := item.Config.validate(); err != nil { return err }
		urls[item.Config.URL] = true
		endpoints[item.ID] = &Endpoint{ID:item.ID, Config:item.Config, Status:"unknown", NextCheck:time.Now().UTC()}
	}
	m.endpoints, m.nextID, m.storePath = endpoints, s.NextID, path
	return nil
}

// saveLocked writes a complete snapshot to a temporary file in the same
// directory, flushes it and replaces the old file with an atomic rename.
func (m *Monitor) saveLocked() error {
	if m.storePath == "" { return nil }
	s := snapshot{Version:1, NextID:m.nextID, Endpoints:make([]storedEndpoint,0,len(m.endpoints))}
	for _, ep := range m.endpoints { s.Endpoints = append(s.Endpoints, storedEndpoint{ep.ID,ep.Config}) }
	f, err := os.CreateTemp(filepath.Dir(m.storePath), ".endpoints-*")
	if err != nil { return fmt.Errorf("%w: %v",errStorage,err) }
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	if err == nil { err = f.Sync() }
	closeErr := f.Close()
	if err == nil { err = closeErr }
	if err == nil { err = os.Rename(f.Name(), m.storePath) }
	if err != nil { return fmt.Errorf("%w: %v",errStorage,err) }
	return nil
}
