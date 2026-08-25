// Package telemetry wires up OpenTelemetry tracing and metrics for the whole
// application. It exists from commit #1 so the canary-analysis and SLO lessons
// in Parts 5-6 have real signal, not synthetic data.
//
// Two export paths are set up:
//   - Prometheus (always): the app exposes RED metrics on /metrics, scraped
//     locally with no collector required.
//   - OTLP over HTTP (optional): enabled only when OTEL_EXPORTER_OTLP_ENDPOINT
//     is set, which feeds a collector/Jaeger for distributed tracing.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.41.0"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// newResource identifies this service in every span and metric it emits.
func newResource(serviceName, serviceVersion string) (*resource.Resource, error) {
	return resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName(serviceName),
			semconv.ServiceVersion(serviceVersion),
		),
	)
}

// newTracerProvider builds the trace pipeline. Without an OTLP endpoint the
// provider still generates real trace/span IDs (so trace context propagates
// API -> Redis -> worker) but drops the finished spans instead of exporting.
func newTracerProvider(ctx context.Context, res *resource.Resource, otlpEndpoint string) (*sdktrace.TracerProvider, error) {
	if otlpEndpoint == "" {
		return sdktrace.NewTracerProvider(sdktrace.WithResource(res)), nil
	}
	exp, err := otlptracehttp.New(ctx) // reads OTEL_EXPORTER_OTLP_ENDPOINT itself
	if err != nil {
		return nil, fmt.Errorf("creating OTLP trace exporter: %w", err)
	}
	return sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
	), nil
}

// newMeterProvider builds the metrics pipeline: a Prometheus reader for the
// /metrics scrape endpoint, plus an OTLP reader when a collector is configured.
func newMeterProvider(ctx context.Context, res *resource.Resource, otlpEndpoint string) (*metric.MeterProvider, error) {
	promReader, err := prometheus.New()
	if err != nil {
		return nil, fmt.Errorf("creating prometheus exporter: %w", err)
	}

	opts := []metric.Option{
		metric.WithResource(res),
		metric.WithReader(promReader),
	}
	if otlpEndpoint != "" {
		exp, err := otlpmetrichttp.New(ctx)
		if err != nil {
			return nil, fmt.Errorf("creating OTLP metric exporter: %w", err)
		}
		opts = append(opts, metric.WithReader(metric.NewPeriodicReader(exp)))
	}

	return metric.NewMeterProvider(opts...), nil
}

// Setup initialises the global tracer provider, meter provider and propagator.
// It returns a shutdown function that flushes buffered spans/metrics; call it
// (via defer) after the process has finished serving.
func Setup(ctx context.Context, serviceName, serviceVersion, otlpEndpoint string) (func(context.Context) error, error) {
	res, err := newResource(serviceName, serviceVersion)
	if err != nil {
		return nil, err
	}

	tp, err := newTracerProvider(ctx, res, otlpEndpoint)
	if err != nil {
		return nil, err
	}
	mp, err := newMeterProvider(ctx, res, otlpEndpoint)
	if err != nil {
		return nil, err
	}

	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)

	// W3C traceparent/tracestate + baggage. This is what carries a trace across
	// the API -> Redis -> worker boundary in Part 6.
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return func(ctx context.Context) error {
		return errors.Join(tp.Shutdown(ctx), mp.Shutdown(ctx))
	}, nil
}

// MetricsHandler is the handler Prometheus scrapes at GET /metrics.
func MetricsHandler() http.Handler {
	return promhttp.Handler()
}
