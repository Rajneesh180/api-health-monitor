package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func publicAddress(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.Zone() != "" {
		return false
	}
	if addr.Is6() && !netip.MustParsePrefix("2000::/3").Contains(addr) {
		return false
	}
	for _, prefix := range blockedPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func validateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return errors.New("invalid endpoint URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("only HTTP and HTTPS are supported")
	}
	if port := u.Port(); port != "" && !((u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443")) {
		return errors.New("only standard HTTP and HTTPS ports are supported")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return errors.New("local endpoints are not allowed")
	}
	if ip, err := netip.ParseAddr(host); err == nil && !publicAddress(ip) {
		return errors.New("non-public endpoint addresses are not allowed")
	}
	if strings.Contains(host, "%") {
		return errors.New("scoped addresses are not allowed")
	}
	return nil
}

type resolver interface {
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}

func publicDialer(r resolver, dial func(context.Context, string, string) (net.Conn, error)) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := r.LookupNetIP(ctx, "ip", host)
		if err != nil || len(ips) == 0 {
			return nil, errors.New("endpoint DNS resolution failed")
		}
		for _, ip := range ips {
			if !publicAddress(ip) {
				return nil, errors.New("endpoint resolves to a non-public address")
			}
		}
		var lastErr error
		for _, ip := range ips {
			conn, err := dial(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		return nil, lastErr
	}
}

func newProbeClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		DialContext: publicDialer(net.DefaultResolver, dialer.DialContext),
		MaxIdleConns: 32, MaxIdleConnsPerHost: 2, MaxConnsPerHost: 4,
		IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 5 * time.Second,
		ForceAttemptHTTP2: true,
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type ProbeResult struct {
	Status string `json:"status"`
	Code int `json:"http_status,omitempty"`
	LatencyMS int64 `json:"latency_ms"`
	Attempts int `json:"attempts"`
	Error string `json:"error,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
}

type Prober struct {
	client *http.Client
}

func (p Prober) Check(ctx context.Context, cfg Config) ProbeResult {
	result := ProbeResult{}
	for attempt := 0; attempt <= cfg.Retries; attempt++ {
		if ctx.Err() != nil {
			break
		}
		requestCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutMS)*time.Millisecond)
		start := time.Now()
		req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, cfg.URL, nil)
		var response *http.Response
		if err == nil {
			response, err = p.client.Do(req)
		}
		result = ProbeResult{Attempts: attempt+1, LatencyMS: time.Since(start).Milliseconds(), CheckedAt: time.Now().UTC()}
		retry := false
		if err != nil {
			result.Status, result.Error, retry = "unreachable", "network or timeout error", true
		} else {
			response.Body.Close()
			result.Code = response.StatusCode
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				result.Status = "healthy"
			} else {
				result.Status = "degraded"
				result.Error = fmt.Sprintf("HTTP %d", response.StatusCode)
				retry = response.StatusCode == 429 || response.StatusCode >= 500
			}
		}
		cancel()
		if !retry || attempt == cfg.Retries {
			break
		}
		timer := time.NewTimer(time.Duration(100 << attempt)*time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return result
		case <-timer.C:
		}
	}
	return result
}
