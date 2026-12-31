package scheduler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"filesystem-exporter/internal/config"
	"filesystem-exporter/internal/metrics"
	"filesystem-exporter/internal/queue"
	"filesystem-exporter/internal/state"
	promexporter_config "github.com/d0ugal/promexporter/config"
	promexporter_metrics "github.com/d0ugal/promexporter/metrics"
	"github.com/d0ugal/promexporter/tracing"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// The exporter runs for weeks, so each collection cycle needs its own trace.
func TestEachCollectionCycleIsARootSpan(t *testing.T) {
	sink := httptest.NewServer(http.NotFoundHandler())
	defer sink.Close()

	enabled := true

	tracer, err := tracing.NewTracer(&promexporter_config.TracingConfig{Enabled: &enabled, ServiceName: "test", Endpoint: sink.URL})
	if err != nil {
		t.Fatal(err)
	}

	recorder := tracetest.NewSpanRecorder()
	otel.GetTracerProvider().(*sdktrace.TracerProvider).RegisterSpanProcessor(recorder)

	cfg := &config.Config{Directories: map[string]config.DirectoryGroup{
		"a": {Path: "/a", Interval: config.Duration{Duration: time.Hour}},
	}}

	registry := metrics.NewFilesystemRegistry(promexporter_metrics.NewRegistry("filesystem_exporter_test_info"))
	tracked := state.NewTracker(tracer)
	s := NewScheduler(cfg, registry, tracked,
		queue.NewQueue("filesystem", 1, tracked, tracer),
		queue.NewQueue("directory", 1, tracked, tracer), tracer)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ctx, parent := tracer.StartSpan(ctx, "coordinator.start")
	s.Start(ctx)
	parent.End()

	// The job is never run, so its cycle span is still open: check as it starts.
	cycles := 0

	for _, span := range recorder.Started() {
		if span.Name() != "collection.cycle" {
			continue
		}

		cycles++

		if span.Parent().IsValid() {
			t.Error("collection.cycle is a child of the startup trace")
		}
	}

	if cycles == 0 {
		t.Fatal("no collection.cycle span recorded")
	}
}
