package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigurationSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(),"endpoints.json")
	m := NewMonitor(1,nil)
	if err := m.openStore(path); err != nil { t.Fatal(err) }
	first, err := m.Register(testConfig(1))
	if err != nil { t.Fatal(err) }
	second, err := m.Register(testConfig(2))
	if err != nil { t.Fatal(err) }
	m.complete(second.ID,ProbeResult{Status:"healthy"})
	if ok,err := m.Remove(first.ID); !ok || err != nil { t.Fatal(ok,err) }
	loaded := NewMonitor(1,nil)
	if err := loaded.openStore(path); err != nil { t.Fatal(err) }
	rows := loaded.List()
	if len(rows)!=1 || rows[0].ID!=second.ID || rows[0].Status!="unknown" || rows[0].Checks!=0 { t.Fatalf("%+v",rows) }
	third,err := loaded.Register(testConfig(3))
	if err != nil || third.ID!="3" { t.Fatal(third,err) }
}

func TestStoreFailureRollsBackMutation(t *testing.T) {
	dir := t.TempDir()
	m := NewMonitor(1,nil)
	if err := m.openStore(filepath.Join(dir,"endpoints.json")); err != nil { t.Fatal(err) }
	ep,err := m.Register(testConfig(1))
	if err != nil { t.Fatal(err) }
	m.storePath = filepath.Join(dir,"missing","endpoints.json")
	if _,err := m.Register(testConfig(2)); err == nil { t.Fatal("expected storage failure") }
	if ok,err := m.Remove(ep.ID); ok || err == nil { t.Fatal("expected storage failure") }
	if rows := m.List(); len(rows)!=1 || rows[0].ID!=ep.ID { t.Fatalf("%+v",rows) }
}

func TestCorruptSnapshotFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(),"endpoints.json")
	if err := os.WriteFile(path,[]byte("{"),0600); err != nil { t.Fatal(err) }
	if err := NewMonitor(1,nil).openStore(path); err == nil { t.Fatal("corrupt snapshot accepted") }
}
