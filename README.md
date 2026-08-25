# DevOps App

A small, real Go service built to be the thing you containerise, ship, deploy, break and observe
across this course. Two binaries — an HTTP **API** and an async **worker** — backed by **Postgres**
and **Redis**.

**You receive the application. Everything around it — the container image, the CI/CD pipeline, the
infrastructure, the cluster and the deployment — you build.** This README is the map from the code
to what's inside it.

```
cmd/
  api/       the HTTP process
  worker/    the async consumer (Redis -> Postgres)
internal/
  api/       route table + HTTP handlers
  worker/    the consume loop
  contacts/  the one domain object + data access
  config/    env-var configuration (no hardcoded values)
  telemetry/ OpenTelemetry tracing + RED metrics + JSON logging
  storage/   Postgres/Redis connections + the migration runner
  chaos/     failure injection for the incident drills
  flags/     OpenFeature integration (env-backed provider)
  version/   build metadata injected via -ldflags
migrations/  plain SQL migrations (embedded, forward-only)
```

## Quick start

```sh
# Bring up the backing services:
docker compose up -d postgres redis

# Run the app against them — natively for now; containerising it is your job later:
make run
```

Then: `curl localhost:8080/version`, create a contact with
`curl -X POST localhost:8080/contacts -d '{"name":"Fatima"}'`, and watch the worker fill in the
greeting via `curl localhost:8080/contacts`.

## What's built in, and what it's for

The app ships with the hooks the course leans on later. You don't need them yet — this is a map so
you know they're there when a chapter reaches for one.

| Feature | What it is | What it's for |
|---|---|---|
| **OTel traces + RED from commit #1** | Every HTTP handler and worker job emits a span and RED metrics (Rate, Errors, Duration). See `internal/telemetry/`. | Instrumenting the app; tracing across services; RED dashboards and SLOs; and computing your delivery metrics. |
| **Trace context API → Redis → worker** | `POST /contacts` injects the W3C traceparent into the job; the worker rehydrates it, so one trace spans both processes. | Distributed tracing — following one request across two processes. |
| **`/metrics` Prometheus endpoint** | RED metrics scraped locally, no collector required. | Dashboards, and later the metric gate that decides whether a rollout is safe. |
| **Schema built to need expand/contract** | `contacts` starts with a single `name` column (`migrations/000001`), deliberately *not* pre-split. | The zero-downtime `name` → `given_name`/`family_name` migration under live traffic. |
| **Embedded forward-only migration runner** | `internal/storage/migrate.go` — ordered, versioned, advisory-locked, ~60 lines. | Understanding what a migration actually is; forward-only is the premise of expand/contract. |
| **Chaos endpoints** | `POST /chaos/leak`, `/chaos/latency?ms=`, `/chaos/500?rate=`, `/chaos/slow-start`, plus `/chaos/reset` and `/chaos/status`. Gated by `CHAOS_ENABLED`. | The incident drills — OOMKill, latency, error storms, slow starts. |
| **OpenFeature feature flags** | `internal/flags/` — an env-backed provider; `greeting-style` ("casual"/"formal") and `show-beta-banner`. | Deployment ≠ release: dark launching, kill switches. The provider swaps out without touching evaluation code. |
| **`GET /version` + a visible v1/v2 difference** | Build metadata via ldflags, plus a `flavour` (colour) shown as the home-page banner. | Blue-green and canary you can *see* in a browser: build `v1` green, `v2` blue. |
| **Graceful shutdown + `SHUTDOWN_DELAY`** | SIGTERM → readiness flips → optional delay → drain → close DB/Redis. `cmd/api/main.go`. | Zero-downtime deploys: SIGTERM handling, connection draining, disruption budgets. |
| **`/healthz` vs `/readyz`** | Liveness = process alive; readiness = dependencies reachable + not draining. They genuinely differ. | The liveness/readiness distinction, and why conflating them causes outages. |
| **Structured JSON logging + trace id** | `log/slog` with a handler that stamps `trace_id`/`span_id` on every contextual line. | Correlating a log line with a trace. |
| **Unit + integration tests** | `go test ./...`; the integration test runs the real migrations against a real Postgres. | The test pyramid: unit → integration → contract → e2e in CI. |

## Configuration

Everything is read from environment variables with sane local defaults
(`internal/config/config.go`). Notable ones:

| Variable | Default | Purpose |
|---|---|---|
| `APP_NAME` | `devops-app` | OpenTelemetry `service.name` |
| `APP_FLAVOUR` | (ldflags) | the visible v1/v2 colour |
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/devops?sslmode=disable` | Postgres DSN |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | *(unset)* | set to enable OTLP export (collector/Jaeger) |
| `CHAOS_ENABLED` | `false` | gates the `/chaos/*` endpoints |
| `CHAOS_SLOW_START_FILE` | `/tmp/chaos-slow-start` | slow-start marker file |
| `SHUTDOWN_DELAY` | `0` | deliberate shutdown slowness |
| `SHUTDOWN_GRACE_SECONDS` | `30s` | bound on the final drain |

Feature flags are read from `FLAG_<NAME>`: e.g. `FLAG_GREETING_STYLE=formal`,
`FLAG_SHOW_BETA_BANNER=true`.

## Building and testing

```sh
make build     # both binaries, version metadata injected via -ldflags
make test      # go test ./...  (skips the integration test if Docker is absent)
make vet       # go vet ./...
```
