package telemetry

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// otelSlogHandler decorates a slog.Handler, injecting the current trace and
// span IDs into every log record whose context carries a span. That is what
// lets Part 6's log lesson correlate a log line with a distributed trace.
type otelSlogHandler struct {
	next slog.Handler
}

func (h *otelSlogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *otelSlogHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}
	return h.next.Handle(ctx, r)
}

func (h *otelSlogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &otelSlogHandler{next: h.next.WithAttrs(attrs)}
}

func (h *otelSlogHandler) WithGroup(name string) slog.Handler {
	return &otelSlogHandler{next: h.next.WithGroup(name)}
}

// NewLogger returns a JSON slog.Logger that attaches trace/span IDs when the
// calling code logs with a context (slog.InfoContext and friends).
func NewLogger(level slog.Level) *slog.Logger {
	base := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	return slog.New(&otelSlogHandler{next: base})
}

// statusRecorder captures the status code a handler writes, so the middleware
// can record it as a metric attribute after the handler has returned.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// RedAndTrace wraps an http.Handler with OpenTelemetry instrumentation: one span
// per request plus the three RED metrics (Rate, Errors, Duration).
//
// RED is derived from two instruments:
//   - http.server.requests   (counter)  -> rate(...) for Rate, filtered by
//     status_code >= 500 for Errors
//   - http.server.duration   (histogram, ms) -> Duration
//
// The attribute names follow the current OpenTelemetry HTTP semantic
// conventions. We hand-roll this rather than using otelhttp so the mechanics
// are visible; the comment-heavy version is easier to teach from.
func RedAndTrace(serviceName string) func(http.Handler) http.Handler {
	tracer := otel.Tracer(serviceName)
	meter := otel.Meter(serviceName)

	reqTotal, err := meter.Int64Counter("http.server.requests",
		metric.WithDescription("Total HTTP requests handled (RED: Rate and Errors derive from this)."))
	if err != nil {
		slog.Warn("creating http.server.requests counter failed; instrument is a no-op", "error", err)
	}
	reqDuration, err := meter.Int64Histogram("http.server.duration",
		metric.WithUnit("ms"),
		metric.WithDescription("HTTP request latency in milliseconds (RED: Duration)."))
	if err != nil {
		slog.Warn("creating http.server.duration histogram failed; instrument is a no-op", "error", err)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Probe and scrape endpoints are infrastructure noise, not business
			// traffic, so they are not part of RED.
			if r.URL.Path == "/healthz" || r.URL.Path == "/metrics" {
				next.ServeHTTP(w, r)
				return
			}

			// Pull any inbound trace context (from an ingress/load balancer) so
			// the request stays one distributed trace.
			ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
			start := time.Now()

			ctx, span := tracer.Start(ctx, r.Method+" "+r.URL.Path, trace.WithSpanKind(trace.SpanKindServer))
			defer span.End()

			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			r = r.WithContext(ctx)
			next.ServeHTTP(rec, r)

			// Go's ServeMux (1.22+) sets r.Pattern after matching; the pattern
			// already includes the method ("GET /contacts/{id}"), so use it for
			// both the route label and the span name. Fall back to the raw path
			// for unmatched requests (r.Pattern is empty on a 404).
			route := r.URL.Path
			if r.Pattern != "" {
				route = r.Pattern
				span.SetName(r.Pattern)
			}

			duration := time.Since(start).Milliseconds()
			attrs := metric.WithAttributes(
				attribute.String("http.request.method", r.Method),
				attribute.String("http.route", route),
				attribute.Int("http.response.status_code", rec.status),
			)
			reqTotal.Add(ctx, 1, attrs)
			reqDuration.Record(ctx, duration, attrs)

			span.SetAttributes(
				attribute.String("http.request.method", r.Method),
				attribute.String("http.route", route),
				attribute.Int("http.response.status_code", rec.status),
			)
			if rec.status >= 500 {
				span.SetStatus(codes.Error, http.StatusText(rec.status))
			}
		})
	}
}
