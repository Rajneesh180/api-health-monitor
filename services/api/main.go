package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("response encoding failed: %v", err)
	}
}

func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func routes(m *Monitor, token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	protected := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
				fail(w, http.StatusUnauthorized, "valid bearer token required")
				return
			}
			next(w, r)
		}
	}
	register := protected(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		var cfg Config
		if err := dec.Decode(&cfg); err != nil {
			fail(w, http.StatusBadRequest, "invalid registration payload")
			return
		}
		if err := dec.Decode(new(any)); err != io.EOF {
			fail(w, http.StatusBadRequest, "expected exactly one JSON object")
			return
		}
		ep, err := m.Register(cfg)
		if err != nil {
			if errors.Is(err, errStorage) {
				fail(w, http.StatusServiceUnavailable, "configuration storage unavailable")
			} else {
				fail(w, http.StatusBadRequest, err.Error())
			}
			return
		}
		w.Header().Set("Location", "/endpoints/"+ep.ID)
		writeJSON(w, http.StatusCreated, ep)
	})
	mux.HandleFunc("POST /endpoints", register)
	mux.HandleFunc("POST /register", register)
	mux.HandleFunc("GET /endpoints", protected(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, m.List())
	}))
	mux.HandleFunc("GET /endpoints/{id}", protected(func(w http.ResponseWriter, r *http.Request) {
		for _, ep := range m.List() {
			if ep.ID == r.PathValue("id") {
				writeJSON(w, http.StatusOK, ep)
				return
			}
		}
		fail(w, http.StatusNotFound, "endpoint not found")
	}))
	mux.HandleFunc("DELETE /endpoints/{id}", protected(func(w http.ResponseWriter, r *http.Request) {
		removed, err := m.Remove(r.PathValue("id"))
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "configuration storage unavailable")
			return
		}
		if !removed {
			fail(w, http.StatusNotFound, "endpoint not found")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /events", protected(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, m.Events())
	}))
	return mux
}

func main() {
	token := strings.TrimSpace(os.Getenv("MONITOR_TOKEN"))
	if len(token) < 24 {
		log.Fatal("MONITOR_TOKEN must contain at least 24 characters")
	}
	addr := os.Getenv("MONITOR_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := newProbeClient()
	defer client.CloseIdleConnections()
	m := NewMonitor(8, Prober{client: client}.Check)
	storePath := os.Getenv("MONITOR_STORE")
	if storePath == "" { storePath = "./data/endpoints.json" }
	if err := m.openStore(storePath); err != nil { log.Fatalf("configuration store: %v", err) }
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.Run(ctx)
	}()
	server := &http.Server{
		Addr: addr, Handler: routes(m, token),
		ReadHeaderTimeout: 5*time.Second, ReadTimeout: 10*time.Second,
		WriteTimeout: 10*time.Second, IdleTimeout: 30*time.Second,
		MaxHeaderBytes: 16 << 10,
	}
	go func() {
		log.Printf("monitor listening on %s", addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP server failed: %v", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		log.Printf("shutdown: %v", err)
	}
	<-done
}
