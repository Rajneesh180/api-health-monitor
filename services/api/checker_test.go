package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

func TestUnsafeURLs(t *testing.T) {
	for _, raw := range []string{"file:///etc/passwd", "http://127.0.0.1", "http://169.254.169.254", "http://10.0.0.1", "http://[::1]", "http://[::ffff:127.0.0.1]", "http://localhost", "http://user:secret@example.com", "http://example.com:8080", "http://100.64.1.1"} {
		if validateURL(raw) == nil { t.Errorf("accepted %s", raw) }
	}
	if err := validateURL("https://example.com/health"); err != nil { t.Fatal(err) }
}

type fakeResolver []netip.Addr
func (r fakeResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) { return r, nil }

func TestDialRejectsMixedPublicPrivateDNS(t *testing.T) {
	dial := publicDialer(fakeResolver{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("127.0.0.1")}, func(context.Context,string,string)(net.Conn,error){
		t.Fatal("unsafe destination reached dial"); return nil,nil
	})
	if _, err := dial(context.Background(),"tcp","example.com:443"); err == nil { t.Fatal("expected rejection") }
}

func TestDialUsesValidatedIP(t *testing.T) {
	var target string
	dial := publicDialer(fakeResolver{netip.MustParseAddr("8.8.8.8")}, func(_ context.Context, _, addr string)(net.Conn,error){
		target = addr; return nil,errors.New("fixture")
	})
	_, _ = dial(context.Background(),"tcp","example.com:443")
	if target != "8.8.8.8:443" { t.Fatalf("dialed %s",target) }
}

func TestProbeRetriesTransientFailure(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if calls.Add(1) == 1 { w.WriteHeader(503); return }; w.WriteHeader(204)
	}))
	defer s.Close()
	result := (Prober{client:s.Client()}).Check(context.Background(),Config{URL:s.URL,TimeoutMS:1000,Retries:2})
	if result.Status != "healthy" || result.Attempts != 2 || calls.Load() != 2 { t.Fatalf("%+v",result) }
}

func TestProbeDoesNotRetryPermanentFailure(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){ w.WriteHeader(404) }))
	defer s.Close()
	result := (Prober{client:s.Client()}).Check(context.Background(),Config{URL:s.URL,TimeoutMS:1000,Retries:3})
	if result.Status != "degraded" || result.Attempts != 1 { t.Fatalf("%+v",result) }
}

func TestProbeTimeout(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){ <-r.Context().Done() }))
	defer s.Close()
	result := (Prober{client:s.Client()}).Check(context.Background(),Config{URL:s.URL,TimeoutMS:30})
	if result.Status != "unreachable" || result.Attempts != 1 { t.Fatalf("%+v",result) }
}

func TestBackoffCancellation(t *testing.T) {
	ctx,cancel := context.WithCancel(context.Background())
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){ cancel(); w.WriteHeader(503) }))
	defer s.Close()
	defer cancel()
	start := time.Now()
	_ = (Prober{client:s.Client()}).Check(ctx,Config{URL:s.URL,TimeoutMS:1000,Retries:3})
	if time.Since(start) > time.Second { t.Fatal("cancellation blocked") }
}
