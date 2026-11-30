# Original architecture proposal

> Historical design document. The distributed services, AWS infrastructure and delivery features below describe the intended architecture, not the currently implemented single-instance monitor. See the [current README](../README.md) for supported features and execution instructions.

# API Health Monitoring System
A self-hosted, horizontally scalable API Health Monitoring platform designed to periodically evaluate the availability and performance of user-defined endpoints and notify users only on **meaningful health state transitions**.  
The system emphasizes reliability engineering, infrastructure-as-code, and operational scalability over UI or visual tooling.  
This repository demonstrates architectural reasoning, infrastructure design, and production-oriented DevOps practices rather than feature completeness.

---

## Problem Scope
Modern distributed systems rely on multiple third-party and internal APIs. Silent failures or degraded performance often go unnoticed until user impact occurs. The goal of this system is to continuously monitor API endpoints and surface **actionable health changes** instead of noisy failure logs.  
The platform is intentionally designed to operate without external managed monitoring tools, ensuring full control over scheduling, execution, storage, and alerting logic.

---

## Core Capabilities
* Periodic monitoring of user-defined API endpoints  
* Configurable timeout, retry, and cooldown policies  
* Detection of **state transitions** instead of raw failures  
* Email / webhook notification triggers  
* Horizontal scalability through stateless services  
* Infrastructure-as-Code driven deployment  
* Operational visibility through logs and metrics  
* Fault isolation using asynchronous messaging  

---

## High-Level Architecture
The system follows an **event-driven microservice architecture** where each component has a single responsibility and can scale independently.  

![High Level Architecture](../diagrams/01_High_Level_Architecture.png)

**Design Rationale**
* Loose coupling prevents cascading failures  
* Stateless services enable horizontal scaling  
* Queue-based execution absorbs workload spikes  
* Managed data stores reduce operational overhead  
* Independent scaling boundaries per service  

---

## Component Interaction Flow
![Component Interaction Flow](../diagrams/02_Component_Interaction_Flow.png)

**Flow Summary**
1. User registers endpoint configuration  
2. Scheduler periodically scans configurations  
3. Jobs are published to the queue  
4. Workers execute health checks with retry logic  
5. State transitions are evaluated  
6. Notification service triggers alerts if required  
7. Health state is persisted  

---

## Health State Lifecycle
![Health Lifecycle](../diagrams/03_API_Health_State_Lifecycle.png)

Health evaluation is **transition-based**, not failure-based.  

**States**
* Healthy  
* Degraded  
* Unreachable  
* Recovering  

This approach avoids alert fatigue and ensures only meaningful changes generate notifications.

---

## AWS Logical Infrastructure Layout
![AWS Logical Infrastructure](../diagrams/04_AWS_Logical_Infrastructure.png)

**Infrastructure Goals**
* Network isolation  
* Managed service utilization  
* Security-first IAM policies  
* Cost-aware scaling  
* Minimal operational friction  

---

## Services Overview

### API Service
* Endpoint registration and configuration management  
* Stateless REST interface with input validation middleware  
* Horizontally scalable behind a load balancer  
* Authentication / authorization ready  
* Configuration caching to reduce datastore read pressure  

### Scheduler Service
* Periodic scanning of endpoint configurations  
* Jittered scheduling to prevent synchronized spikes  
* Partitioned scanning strategy for large endpoint sets  
* Publishes jobs asynchronously instead of executing checks inline  
* Backpressure awareness based on queue depth  

### Worker Pool
* Consumes jobs from queue with visibility timeout control  
* Executes HTTP checks with timeout, retry, and exponential backoff  
* Concurrency control and rate-limiting safeguards  
* Evaluates previous vs current state to detect meaningful transitions  
* Emits structured events for notification triggers and observability metrics  

### Notification Service
* Email and webhook delivery with provider abstraction  
* Deduplication and cooldown logic to prevent alert fatigue  
* Idempotent alert generation and retry safety  
* Exponential retry with Dead Letter Queue fallback  
* Future-ready for multi-channel routing (SMS, Slack, etc.)

---

## Data and Messaging Layer

### DynamoDB
Used as the primary configuration and state store.

**Reasons**
* Fully managed, serverless operational model  
* Auto-scaling throughput with on-demand capacity  
* Low operational overhead and predictable latency  
* High availability with multi-AZ replication  
* TTL support for automatic stale state cleanup  
* Conditional writes for optimistic concurrency control  
* Fine-grained IAM access control and encryption at rest  

### SQS + Dead Letter Queue
Provides asynchronous decoupling and fault tolerance.

**Benefits**
* Burst absorption during traffic spikes  
* Retry isolation with visibility timeout control  
* Dead Letter Queue for persistent failure inspection  
* Worker elasticity through queue-depth based scaling  
* At-least-once delivery guarantees with idempotent processing  
* Backpressure handling between scheduler and workers  
* Message retention configuration for audit/debug scenarios  


---

## Infrastructure as Code
Terraform scripts provision:

* Virtual Private Cloud (VPC) with public and private subnets  
* Route tables, Internet Gateway, and NAT configuration  
* Security groups with least-privilege ingress/egress rules  
* DynamoDB tables with TTL and encryption enabled  
* SQS queues with Dead Letter Queue and retention policies  
* IAM roles, policies, and service-level permissions  
* CloudWatch log groups and metric alarms  
* Load balancer and target groups (optional / environment based)  
* Environment-specific variables and reusable modules  

All infrastructure definitions are **declarative, version-controlled, and reproducible**.  
Terraform validation and plan outputs are included to demonstrate configuration correctness and predictable change management.  
State management is isolated per environment to prevent cross-environment drift and ensure safe rollbacks.


---

## Scalability Strategy
* Stateless services enable horizontal container replication  
* Worker auto-scaling driven by queue depth and processing latency metrics  
* DynamoDB on-demand capacity and adaptive throughput scaling  
* SQS elasticity for burst absorption without producer throttling  
* Independent service scaling boundaries to avoid cross-service contention  
* Partitioned scheduling for large endpoint sets (shard-based distribution)  
* Read/write caching layers to reduce datastore pressure (future ready)  
* Region-agnostic design for potential multi-region failover  

---

## Reliability and Failure Handling
* Exponential backoff retries with capped retry limits  
* Dead Letter Queue for persistent failure inspection and replay  
* Idempotent job execution to prevent duplicate state mutations  
* Cooldown windows and deduplication to prevent alert fatigue  
* Strict timeout enforcement on all external API calls  
* Visibility timeout control to avoid double processing  
* Asynchronous fault isolation via message queues  
* Circuit-breaker readiness for unstable downstream endpoints  
* Structured error classification for retry vs discard decisions  


---

## Security Considerations
* Least-privilege IAM roles with service-specific policies  
* Private subnets for internal services and restricted ingress rules  
* HTTPS-only communication with TLS enforcement  
* Secrets externalization via environment variables or secret managers  
* Encryption at rest for DynamoDB and message queues  
* Input validation, rate limiting, and network isolation controls  
* Security group segmentation and VPC-level isolation  
* No credentials or sensitive keys committed to repository  
* Audit logging readiness for access and configuration changes  

---

## Observability
* Structured, JSON-formatted logs for traceability and correlation  
* Metrics for latency, retry counts, error rates, and failure ratios  
* Centralized logging readiness (e.g., CloudWatch / ELK compatible)  
* Distributed tracing readiness for cross-service request tracking  
* Capacity monitoring and anomaly detection support  
* Alert thresholds for queue depth, error spikes, and worker lag  
* Health dashboards and metric export compatibility (Prometheus/OpenTelemetry ready)  


---

## Trade-Offs and Design Decisions

| Decision | Reason | Trade-Off |
|---------------------------|------------------------------|---------------------------|
| DynamoDB over RDS | Scalability, serverless ops | Limited relational querying |
| SQS over direct execution | Fault isolation, burst control | Slight latency overhead |
| Stateless services | Horizontal scalability | Requires shared storage |
| Transition-based alerts | Reduced noise | More evaluation logic |
| Self-hosted monitoring | Full control | Higher engineering effort |
| Event-driven architecture | Loose coupling, elasticity | Increased system complexity |
| Queue-based retries vs sync retries | Fault isolation | Eventual consistency delay |
| On-demand capacity mode | Automatic scaling | Potential cost spikes under heavy load |

---

## Assumptions
* Endpoints are HTTP/HTTPS based  
* Average monitoring interval ≥ 30 seconds  
* Initial endpoint scale < 50k  
* Notification channels limited to email/webhook  
* Moderate latency tolerance per health check  
* Users configure reasonable retry and timeout limits  
* API endpoints expose stable and reachable health URLs  
* Infrastructure deployed in a single AWS region initially


---

## Failure Scenarios Handled

| Scenario | Handling |
|----------------------|---------------------------|
| Endpoint timeout | Retry with exponential backoff and capped limits |
| Worker crash | Queue visibility timeout + automatic re-delivery |
| Notification failure | DLQ fallback with replay capability |
| DynamoDB throttling | Exponential backoff + adaptive retry |
| Scheduler overload | Jitter + partitioned scanning strategy |
| Duplicate jobs | Idempotent execution with state comparison |
| Message processing delay | Queue depth monitoring + worker auto-scaling |
| Downstream API instability | Circuit-breaker readiness + cooldown windows |
| Partial infrastructure outage | Stateless service restart + rehydration from state store |
| Alert spam / flapping endpoints | Transition validation + cooldown enforcement |

---

## Constraints Addressed
* No third-party or managed monitoring tools used  
* Backend, infrastructure, and operational design prioritized  
* UI intentionally excluded from evaluation scope  
* Scalability reasoning explicitly documented  
* Reliability and fault isolation engineered at architecture level  
* Infrastructure-as-Code ensures reproducible environments  
* Design optimized for clarity over feature completeness


---

## Setup and Execution

### Prerequisites
Ensure the following tools are installed and available in PATH:

- Docker >= 24
- Docker Compose
- Terraform >= 1.5
- AWS CLI configured with programmatic access
- Git
- Make (optional but recommended)

Verify versions:
```bash
docker --version
terraform --version
aws --version
```

---

### Clone Repository
```bash
git clone https://github.com/<your-username>/api-health-monitor.git
cd api-health-monitor
```

---

### Environment Setup
Create environment configuration file and update secrets / variables.

```bash
cp .env.example .env
```

Typical variables to update:
- AWS_REGION
- DYNAMODB_TABLE
- SQS_QUEUE_URL
- SMTP_HOST
- SMTP_PORT
- API_TIMEOUT_MS
- MAX_RETRIES

---

### Local Development (Containerized)
Build and start all services locally using Docker Compose.

```bash
docker compose up --build
```

Run in detached mode:
```bash
docker compose up -d
```

Stop services:
```bash
docker compose down
```

---

### Terraform Validation
Validate infrastructure configuration before applying.

```bash
cd terraform
terraform init
terraform validate
```

---

### AWS Deployment
Provision infrastructure resources in AWS.

```bash
cd terraform
terraform init
terraform plan
terraform apply
```

View outputs:
```bash
terraform output
```

---

### Verify Running Services
```bash
docker ps
docker logs api-service
docker logs scheduler-service
```

---

### Quick Health Test
Confirm API responsiveness.

```bash
curl http://localhost:8080/health
```

---

### Queue / Database Verification (Optional)
- Check SQS queue depth in AWS Console
- Confirm DynamoDB tables created
- Inspect CloudWatch logs for worker execution

---

### Scaling Workers (Optional)
```bash
docker compose up --scale worker=3
```

---

### Destroy Infrastructure (Cleanup)
Removes all provisioned AWS resources.

```bash
cd terraform
terraform destroy
```

---

### Repository Inspection
```bash
tree
```

---

### Troubleshooting
- Ensure AWS credentials are valid: `aws sts get-caller-identity`
- If ports are blocked, change service ports in `docker-compose.yml`
- Rebuild containers if dependencies change: `docker compose build --no-cache`
- Check logs for retry/failure patterns

---


---

## Environment Variables

| Variable        | Purpose                     |
|----------------|-----------------------------|
| AWS_REGION      | Deployment region           |
| DYNAMODB_TABLE  | State and config storage    |
| SQS_QUEUE_URL   | Job queue URL               |
| SMTP_HOST       | Email provider host         |
| SMTP_PORT       | Email provider port         |
| SMTP_USER       | SMTP authentication user    |
| SMTP_PASS       | SMTP authentication secret  |
| API_TIMEOUT_MS  | Health check timeout (ms)   |
| MAX_RETRIES     | Retry policy limit          |

---

## Endpoint Registration Example

**Request**  
POST `/endpoint`

```json
{
  "url": "https://api.example.com/health",
  "timeout": 3000,
  "retries": 2,
  "cooldown": 120
}
```

---

## Repository Structure

```
api-health-monitor/
├── diagrams/
├── docker/
├── docs/
├── internal/
├── services/
│   ├── api/
│   ├── scheduler/
│   ├── worker/
│   └── notification/
├── terraform/
├── docker-compose.yml
├── LICENSE
└── README.md
```

---

## Future Enhancements

* Multi-region active-active deployment  
* Circuit breaker and adaptive retry strategies  
* Historical analytics and SLA dashboards  
* Advanced alert routing and escalation policies  
* Role-based access control and audit trails  
* Metric-driven autoscaling policies  
* Pluggable notification channels (Slack, SMS, etc.)  
* Cost optimization and usage insights  

---

## Engineering Focus

This system is intentionally engineered around **scalability, fault isolation, and operational clarity**.  
The emphasis is on **infrastructure quality, reasoning, and design discipline**, enabling the platform to evolve into a production-grade monitoring system without architectural rework.  
The repository reflects **Infrastructure-as-Code maturity, container orchestration readiness, observability awareness, and service-level reliability considerations** expected in real-world DevOps environments.

