# API Health Monitor

[![Monitor CI](https://github.com/Rajneesh180/api-health-monitor/actions/workflows/ci.yml/badge.svg)](https://github.com/Rajneesh180/api-health-monitor/actions/workflows/ci.yml)

A self-hosted Go service that schedules HTTP health checks, bounds concurrent work, retries transient failures and records confirmed health-state changes. Runs locally or in a single Docker container without a cloud account.

## Architecture

```mermaid
flowchart LR
    A[Authenticated REST API] --> B[Endpoint registry]
    B --> C[Atomic JSON configuration]
    B --> D[Due-time scheduler]
    D --> E[Bounded job queue]
    E --> F[8 probe workers]
    F --> G[Public HTTP endpoints]
    F --> H[Health state and transition log]
    H --> B
    H --> A
```

The scheduler selects the oldest due endpoints every 250 ms. The queue holds up to twice the worker count; an in-flight flag prevents overlapping jobs for the same endpoint. The next check is scheduled relative to completion, so slow endpoints do not accumulate overdue jobs.

## Reliability and security

| Concern | Implementation |
|---|---|
| Concurrency | Eight workers by default, bounded queue, synchronized registry |
| Network failures | Per-attempt context timeout; retry network errors, HTTP 429 and 5xx with capped exponential backoff |
| Alert flapping | First observation establishes a baseline; two consecutive observations confirm a subsequent transition |
| State | 2xx = healthy, other HTTP responses = degraded, network errors = unreachable |
| SSRF defense | HTTP/S only, standard ports, private and special-purpose address rejection, DNS validation at dial time, direct IP dialing, no redirects or environment proxies |
| Access control | Bearer token for management endpoints; service health is public |
| Persistence | Versioned configuration snapshot, temporary-file write and atomic rename; failed mutations roll back |
| Shutdown | Signal-aware worker cancellation and HTTP server shutdown |

Application health is distinct from monitored endpoint health. Probe latency measures time to response headers or failure on the last attempt, not a full response-body download. Transition events are available through the API; email and webhook delivery are not implemented.

## Run locally

Requires Go 1.25.7 or later within the supported toolchain.

```sh
git clone https://github.com/Rajneesh180/api-health-monitor.git
cd api-health-monitor/services/api
export MONITOR_TOKEN="$(openssl rand -hex 32)"
go run .
```

The default listener is `127.0.0.1:8080`. Run the following in a second terminal with the same token in its environment.

```sh
curl -fsS http://127.0.0.1:8080/health

curl -fsS -X POST http://127.0.0.1:8080/endpoints \
  -H "Authorization: Bearer $MONITOR_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/","interval_seconds":30,"timeout_ms":3000,"retries":2}'

curl -fsS http://127.0.0.1:8080/endpoints \
  -H "Authorization: Bearer $MONITOR_TOKEN"
curl -fsS http://127.0.0.1:8080/events \
  -H "Authorization: Bearer $MONITOR_TOKEN"
```

## Docker

From the repository root, set a strong token and start the service.

```sh
export MONITOR_TOKEN="$(openssl rand -hex 32)"
docker compose up --build -d
docker compose logs -f monitor
```

The multi-stage image runs as a non-root user. Compose exposes port 8080 only on localhost and stores configuration in the named `monitor-data` volume. Use `docker compose down` to stop it without deleting configuration; `docker compose down -v` also removes the stored configuration.

| Environment variable | Default |
|---|---|
| MONITOR_TOKEN | Required; at least 24 characters |
| MONITOR_ADDR | 127.0.0.1:8080 (container: 0.0.0.0:8080) |
| MONITOR_STORE | ./data/endpoints.json (container: /data/endpoints.json) |

## REST API

All routes except GET /health require the bearer token.

| Method | Path | Behavior |
|---|---|---|
| GET | /health | Service liveness |
| POST | /endpoints | Register endpoint; returns 201 |
| GET | /endpoints | List configurations and latest observations |
| GET | /endpoints/{id} | Inspect one endpoint |
| DELETE | /endpoints/{id} | Stop monitoring; returns 204 |
| GET | /events | Retrieve recent confirmed state changes |

Registration accepts a URL, interval in seconds (5–86400; default 30), timeout in milliseconds (100–10000; default 3000), and retries (0–3; default 0). The service accepts up to 256 endpoints and keeps the latest 256 transition events.

## Verification

```sh
cd services/api
go vet ./...
go test -race -count=1 -v ./...
go test -run '^$' -bench BenchmarkSchedule256 -benchmem -count=3
go build ./...
```

On [GitHub Actions run 46390695531](https://github.com/Rajneesh180/api-health-monitor/actions/runs/46390695531), all 16 tests passed under the race detector. Coverage includes authentication, invalid JSON, SSRF/DNS handling, retry classification, timeouts, cancellation, bounded work, state transitions, duplicate registration and configuration recovery.

### Scheduler microbenchmark

| Metric | Observed result |
|---|---:|
| Due endpoints per cycle | 256 |
| Three measurements | 34.742 / 36.527 / 35.536 µs |
| Median | 35.536 µs |
| Allocated bytes per cycle | 4,528 B |
| Allocations per cycle | 11 |

Measured on the CI runner at commit `edc76a2`. The benchmark uses a synthetic in-memory queue and resets in-flight flags between iterations. It does not include HTTP traffic, DNS, storage writes or notification delivery; it is not an end-to-end throughput or latency claim.

## Scope and trade-offs

The working service is deliberately single-instance. Configurations survive restart; current health state, check counts and transition history are rebuilt after restart. The snapshot is not a multi-process database or a power-loss durability guarantee. A production multi-tenant deployment would need stronger egress enforcement, TLS at ingress, per-tenant quotas, persistent history and authenticated notification delivery.

The [original architecture proposal](docs/architecture-proposal.md), [design document](docs/Design%20%26%20Architecture.pdf), diagrams, separate service scaffolds and Terraform definitions are retained as design history. SQS, DynamoDB, distributed scheduling and external alert delivery are proposed extensions, not features of the current runnable service. No AWS infrastructure is needed to run the implementation.
