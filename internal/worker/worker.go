// Package worker is the async consumer that drains jobs from Redis. Its job is
// to make the API -> Redis -> worker distributed trace real, and to demonstrate
// feature-flag-driven behaviour on the processing side.
package worker

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/contacts"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/flags"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/storage"
)

type job struct {
	Type         string            `json:"type"`
	ContactID    int64             `json:"contact_id"`
	TraceContext map[string]string `json:"trace_context,omitempty"`
}

// Worker consumes jobs from Redis and applies them to Postgres.
type Worker struct {
	rdb         *redis.Client
	store       *contacts.Store
	serviceName string

	tracer       trace.Tracer
	jobsTotal    metric.Int64Counter
	jobsDuration metric.Int64Histogram
}

func New(rdb *redis.Client, store *contacts.Store, serviceName string) *Worker {
	meter := otel.Meter(serviceName)
	jobsTotal, err := meter.Int64Counter("worker.jobs",
		metric.WithDescription("Jobs processed by the worker (RED: Rate and Errors)."))
	if err != nil {
		slog.Warn("creating worker.jobs counter failed; instrument is a no-op", "error", err)
	}
	jobsDuration, err := meter.Int64Histogram("worker.job.duration",
		metric.WithUnit("ms"),
		metric.WithDescription("Time to process one job (RED: Duration)."))
	if err != nil {
		slog.Warn("creating worker.job.duration histogram failed; instrument is a no-op", "error", err)
	}
	return &Worker{
		rdb:          rdb,
		store:        store,
		serviceName:  serviceName,
		tracer:       otel.Tracer(serviceName),
		jobsTotal:    jobsTotal,
		jobsDuration: jobsDuration,
	}
}

// Run blocks, popping jobs from Redis until ctx is cancelled. On cancellation it
// finishes the job already in flight, then returns.
func (w *Worker) Run(ctx context.Context) error {
	slog.Info("worker started")
	for {
		select {
		case <-ctx.Done():
			slog.InfoContext(ctx, "worker stopping")
			return nil
		default:
		}

		payload, err := storage.DequeueJob(ctx, w.rdb, 5*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return nil // shutdown
			}
			slog.Error("dequeue failed", "error", err)
			time.Sleep(time.Second)
			continue
		}
		if payload == nil {
			continue // timeout with no work
		}

		// context.WithoutCancel lets an in-flight job finish even after the
		// shutdown signal arrives — that is the worker's graceful drain.
		if err := w.handle(context.WithoutCancel(ctx), payload); err != nil {
			slog.Error("job failed", "error", err)
		}
	}
}

func (w *Worker) handle(ctx context.Context, payload []byte) error {
	var j job
	if err := json.Unmarshal(payload, &j); err != nil {
		return err
	}

	// Rehydrate the trace context the API injected so this job becomes a child
	// span of the HTTP request that enqueued it — one distributed trace across
	// API -> Redis -> worker.
	carrier := propagation.MapCarrier(j.TraceContext)
	jobCtx := otel.GetTextMapPropagator().Extract(ctx, carrier)
	jobCtx, span := w.tracer.Start(jobCtx, "worker."+j.Type, trace.WithSpanKind(trace.SpanKindConsumer))
	defer span.End()

	start := time.Now()
	status := "ok"
	defer func() {
		w.jobsTotal.Add(jobCtx, 1, metric.WithAttributes(
			attribute.String("job.type", j.Type),
			attribute.String("job.status", status),
		))
		w.jobsDuration.Record(jobCtx, time.Since(start).Milliseconds(),
			metric.WithAttributes(attribute.String("job.type", j.Type)))
	}()

	span.SetAttributes(
		attribute.String("job.type", j.Type),
		attribute.Int64("contact_id", j.ContactID),
	)

	contact, err := w.store.Get(jobCtx, j.ContactID)
	if err != nil {
		status = "error"
		span.RecordError(err)
		span.SetStatus(codes.Error, "contact lookup failed")
		return err
	}

	greeting := contacts.Greeting(contact.Name, flags.GreetingStyle(jobCtx))
	if err := w.store.SetGreeting(jobCtx, contact.ID, greeting); err != nil {
		status = "error"
		span.RecordError(err)
		span.SetStatus(codes.Error, "greeting update failed")
		return err
	}

	// Logged with jobCtx so the trace_id matches the API request's trace — the
	// correlation the Part 6 log lesson demonstrates.
	slog.InfoContext(jobCtx, "greeting stored", "contact_id", contact.ID, "greeting", greeting)
	return nil
}
