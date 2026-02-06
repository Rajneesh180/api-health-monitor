# API Health Monitoring System

A self-hosted, scalable API health monitoring platform designed to periodically check the availability and performance of user-defined API endpoints and notify users when meaningful health state changes occur.

This project focuses on reliability, scalability, and operational clarity rather than UI complexity. The system is intentionally designed around stateless services, asynchronous processing, and infrastructure-as-code principles.

---

## Key Objectives

- Monitor user-defined API endpoints at configurable intervals
- Detect meaningful health state transitions rather than continuous failures
- Notify users through email or webhooks
- Scale horizontally without service coupling
- Provide operational observability through logs and metrics
- Demonstrate production-oriented system design and infrastructure thinking

---

## Architecture Overview

The system follows an event-driven architecture where scheduling, execution, storage, and notification responsibilities are clearly separated so that individual components can scale or fail independently without cascading impact.

### High Level Architecture
![High Level Architecture](diagrams/01_High_Level_Architecture.png)

---

## Component Interaction Flow

This diagram illustrates how endpoint registration, scheduling, health checks, retries, and notifications interact over time.

![Component Interaction Flow](diagrams/02_Component_Interaction_Flow.png)

---

## Health State Lifecycle

Health evaluation is based on state transitions rather than raw failures. Retry logic and cooldown windows prevent alert fatigue and reduce false negatives.

![Health State Lifecycle](diagrams/03_API_Health_State_Lifecycle.png)

---

## AWS Logical Infrastructure Layout

The infrastructure design demonstrates network isolation, managed services usage, and scalability considerations using AWS primitives.

![AWS Logical Infrastructure](diagrams/04_AWS_Logical_Infrastructure.png)

---

## Core Services

### API Service (Go)
- Endpoint registration and configuration management
- Stateless and horizontally scalable
- Fronted by a load balancer

### Scheduler Service (Go)
- Periodic scanning of endpoint configurations
- Jittered scheduling to avoid synchronized spikes
- Publishes jobs to queue instead of executing checks directly

### Worker Pool (Go Containers)
- Consumes jobs from queue
- Executes HTTP health checks
- Applies timeout and retry policies
- Compares previous and current state
- Triggers notifications on meaningful transitions

### Notification Service
- Email and Webhook alerts
- Cooldown windows and deduplication logic

---

## Data & Messaging

### DynamoDB
Primary source of truth for endpoint configurations, health status, cooldown windows, and optional historical event tracking.

### SQS + Dead Letter Queue
Decouples scheduling from execution, absorbs workload bursts, and isolates persistent job failures.

---

## Observability

- CloudWatch Logs for centralized logging
- Metrics for latency, success rate, retries, and failures
- Enables anomaly detection and capacity awareness

---

## Scalability Strategy

- Stateless services allow horizontal replication
- Workers scale based on queue depth
- API scales with request volume
- DynamoDB and SQS auto-scale throughput
- Future enhancement: partitioned scheduling

---

## Reliability & Failure Handling

- Exponential backoff retries
- Dead Letter Queue for persistent failures
- Idempotent job execution
- Cooldown windows to prevent alert spam
- Graceful timeout handling

---

## Security Considerations

- Least-privilege IAM roles
- Private subnets for internal services
- HTTPS-only communication
- Secrets stored in AWS Secrets Manager
- Input validation and network isolation

---

## Repository Structure

```
api-health-monitor/
├── services/
│   ├── api/
│   ├── scheduler/
│   ├── worker/
│   └── notifier/
├── internal/
│   ├── models/
│   ├── config/
│   └── utils/
├── docker/
├── terraform/
├── diagrams/
├── docs/
├── README.md
└── docker-compose.yml
```

---

## Assumptions

- User authentication is out of scope
- Moderate but growing traffic volume
- Single AWS region for initial deployment
- Email and webhook notifications are sufficient
- Dashboard UI is not required

---

## Future Improvements

- Multi-region deployment
- Advanced alert routing
- Circuit breaker strategies
- Historical analytics dashboard
- Role-based access control

---

## Status

Project scaffolding and architectural design completed. Infrastructure and service implementations are structured for incremental development using Terraform and containerized services.

