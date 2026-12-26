# Analytics Platform

A scalable event-driven analytics backend built with Go, PostgreSQL, ClickHouse, Redis, and Docker.

## Overview

Analytics Platform is a backend system designed to collect, store, process, and query application events at scale. The platform provides a REST API that allows client applications to send events such as page views, user actions, and product interactions. These events are ingested through a Go API, validated using API-key authentication, stored in ClickHouse for high-performance analytics, and exposed through analytics endpoints.

The project demonstrates modern backend engineering concepts including multi-database architecture, repository pattern implementation, middleware-based authentication, event ingestion pipelines, analytics aggregation, and Redis-based caching.

The primary goal of this project is to simulate the architecture used by modern analytics products such as Google Analytics, Mixpanel, and PostHog while maintaining simplicity and developer-friendly deployment.

---

## Key Features

### Event Ingestion API

Applications can send analytics events through a REST endpoint.
The `event` field must contain a nonblank event name; missing or blank names
are rejected with HTTP 400.
Event request bodies are limited to 1 MiB; larger requests receive HTTP 413.

Example:

```json
{
  "event": "page_view",
  "page": "/pricing",
  "user_id": "u123",
  "project_id": 1
}
```

Supported event categories include:

* Page Views
* User Actions
* Product Interactions
* Custom Business Events

---

### Project Management

Projects are managed in PostgreSQL.

Each project receives a unique UUID API key used to authenticate analytics requests.

Example:

```text
64c28ccf-36c5-4785-af7b-5d1bffb9af64
```

---

### Analytics Query Layer

The platform exposes aggregated analytics through REST endpoints.

Current metrics:

* Total Events
* Top Pages
* Event counts by page

Example query:

```http
GET /analytics/events?project_id=1
X-API-Key: PROJECT_API_KEY
```

Response:

```json
{
  "total_events": 1200
}
```

---

### Redis Caching

The total event count at `GET /analytics/events?project_id=...` is cached
per project for five minutes. Ingesting an event does not invalidate that
count, so a successful ingest can take up to one cache window to appear in
the total. Top pages are queried directly from ClickHouse and can reflect
new events before the cached total does.

For a local demo with a fresh project, send all sample events before the
first total-count request. The API can start while Redis is unavailable and
falls back to ClickHouse if the cache lookup fails. Each cache read or write
has a 300 ms deadline so an unhealthy cache does not hold up the request
indefinitely.

Benefits:

* Reduced database load
* Lower latency
* Faster dashboard responses
* Improved scalability

Cache Flow:

```text
Request
   ↓
Redis Lookup
   ↓
Cache Hit → Return Response
   ↓
Cache Miss
   ↓
ClickHouse Query
   ↓
Store Result in Redis
   ↓
Return Response
```

---

## System Architecture

```text
                    ┌─────────────────┐
                    │ Client / Browser│
                    └────────┬────────┘
                             │
                             ▼
                    ┌─────────────────┐
                    │     Go API      │
                    └────────┬────────┘
                             │
         ┌───────────────────┼───────────────────┐
         │                   │                   │
         ▼                   ▼                   ▼
 ┌──────────────┐   ┌──────────────┐   ┌──────────────┐
 │ PostgreSQL   │   │ ClickHouse   │   │ Redis Cache  │
 └──────────────┘   └──────────────┘   └──────────────┘
         │                   │                   │
         │                   │                   │
 Users & Projects      Analytics Events      Cached Results
```

---

## Technology Stack

### Backend

* Go 1.25+
* Standard Library HTTP Server
* Context-based Database Operations

### Databases

#### PostgreSQL

Used for transactional data:

* Users
* Projects
* API Keys

#### ClickHouse

Used for analytical workloads:

* Event Storage
* Aggregations
* Analytics Queries

Why ClickHouse?

* Columnar storage engine
* High compression ratio
* Extremely fast analytical queries
* Designed for large-scale event data

#### Redis

Used for:

* Analytics caching
* Fast lookups
* Reduced database pressure

---

## Design Patterns

### Repository Pattern

Database logic is separated from business logic.

Repositories:

```text
UserRepository
ProjectRepository
EventRepository
AnalyticsRepository
```

Benefits:

* Cleaner architecture
* Easier testing
* Database abstraction
* Improved maintainability

---

### Middleware Pattern

Authentication is implemented using HTTP middleware.

```text
Request
   ↓
API Key Middleware
   ↓
Route Handler
   ↓
Database
```

Responsibilities:

* Extract API Key
* Validate Project
* Reject Unauthorized Requests

---

## Starting the API

From the repository root, start the development databases before running the Go
server. This requires Go 1.25 or newer and Docker Compose.

```bash
docker compose up -d
docker compose ps
```

The API runs on the host, not in Compose. It expects PostgreSQL on port 5432,
ClickHouse on port 9000, and Redis on port 6380. If the API reports a connection
error immediately after starting the containers, inspect
`docker compose logs postgres clickhouse` and wait for the databases to finish
initializing before retrying. Redis is optional for startup.

Set `DATABASE_URL` to use a different PostgreSQL server. For example,
`DATABASE_URL=postgres://localhost:15432/analytics go run ./cmd/api`
uses port 15432 and the local PostgreSQL account.

Set `CLICKHOUSE_DSN` to use a different ClickHouse server. For example,
`CLICKHOUSE_DSN=clickhouse://admin@localhost:19000/default go run ./cmd/api`
connects to port 19000 as `admin`. The selected database must contain the
`events` table.

Set `REDIS_ADDR` to the Redis host and port, such as `127.0.0.1:6379`.

On a fresh Compose database, PostgreSQL runs `migrations/001_init.sql` to
create the user and project tables. If you already started PostgreSQL with an
empty database before the migration was mounted, apply it once from the repo root:

```bash
docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U admin -d analytics < migrations/001_init.sql
```

On a fresh ClickHouse container, Compose loads `migrations/002_clickhouse_events.sql`
to create `default.events`. For an existing ClickHouse data directory, apply
the migration from the repo root:

```bash
docker compose exec -T clickhouse clickhouse-client --user admin --password admin --multiquery < migrations/002_clickhouse_events.sql
```

After setting up the databases, run `go run ./cmd/api` to start the server
without creating sample records. For local development, run
`go run ./cmd/api -seed-demo` to create a sample user, project, and event.
The demo startup prints the new project's API key.

### Try the seeded project locally

With a fresh demo project from `-seed-demo`, copy its numeric ID and API key
from the server log into a second terminal. Use only the local development
database and key; do not share the key or run this against an existing project.

```bash
(
set -e
read -r -p 'Demo project ID: ' PROJECT_ID
[[ $PROJECT_ID =~ ^[1-9][0-9]*$ ]] || { echo 'Enter a numeric project ID'; exit 1; }
read -r -s -p 'Demo API key: ' API_KEY
printf '\n'
API=http://localhost:8080

for PAGE in /pricing /docs; do
  curl --fail-with-body -sS -X POST "$API/events" \
    -H "X-API-Key: $API_KEY" -H 'Content-Type: application/json' \
    -d "{\"event\":\"page_view\",\"page\":\"$PAGE\",\"user_id\":\"demo\",\"project_id\":$PROJECT_ID}"
  printf '\n'
done

curl --fail-with-body -sS -H "X-API-Key: $API_KEY" "$API/analytics/events?project_id=$PROJECT_ID"
printf '\n'
curl --fail-with-body -sS -H "X-API-Key: $API_KEY" "$API/analytics/pages?project_id=$PROJECT_ID"
printf '\n'

)
```

If both POSTs succeed before the first HTTP totals read, the expected total
is 3 (the seed event plus two new events), with 2 events on `/pricing` and
1 on `/docs`. Use a newly seeded project for each fresh-count walkthrough;
repeating these POSTs creates additional events.

## API Endpoints

Send `X-API-Key` on all three endpoints below, including both analytics
reads. The `project_id` in the body or query string must match the project
that owns the key. A missing or unknown key returns `401`; a valid key for a
different project returns `403`. If the project lookup is unavailable, the API
returns `503` rather than treating the key as invalid.

### Create Event

```http
POST /events
```

Headers:

```http
X-API-Key: PROJECT_API_KEY
```

Request:

```json
{
  "event": "page_view",
  "page": "/pricing",
  "user_id": "u123",
  "project_id": 1
}
```

---

### Get Total Events

```http
GET /analytics/events?project_id=1
X-API-Key: PROJECT_API_KEY
```

Response:

```json
{
  "total_events": 1200
}
```

---

### Get Top Pages

```http
GET /analytics/pages?project_id=1
X-API-Key: PROJECT_API_KEY
```

Counts all event types by page for the selected project, not just page views.
For example, if the project has one `page_view` and one `cta_click` on
`/pricing` and one `page_view` on `/docs`, the response is:

```json
[
  { "page": "/pricing", "count": 2 },
  { "page": "/docs", "count": 1 }
]
```

---

## Tests

Run `go test ./...` from the repo root. If `redis-server` is on your PATH,
the cache integration tests start their own Redis processes on temporary
loopback ports with test-only passwords. They check project key isolation,
five-minute TTLs, and cache fallback and refill across a real Redis restart
using the analytics HTTP handler with stubbed project lookup and event counts.
They do not use configured Redis or require PostgreSQL or ClickHouse.

---

## Project Structure

```text
analytics-platform
├── cmd
│   └── api
├── internal
│   ├── database
│   ├── handlers
│   ├── middleware
│   ├── models
│   ├── repositories
│   ├── server
│   └── services
├── migrations
├── docker-compose.yml
├── go.mod
└── README.md
```
Updated project documentation.
Analytics API secured with project API keys.
Cache layer powered by Redis.

On SIGINT or SIGTERM, the API stops accepting new connections, allows active
HTTP requests up to 15 seconds to finish, then closes its database clients.
