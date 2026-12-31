package worker

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"filesystem-exporter/internal/config"
	"filesystem-exporter/internal/metrics"
	"filesystem-exporter/internal/queue"
	promexporter_metrics "github.com/d0ugal/promexporter/metrics"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func directoryWorker(base string) (*Worker, queue.Job) {
	cfg := &config.Config{Directories: map[string]config.DirectoryGroup{
		"data": {Path: base, SubdirectoryLevels: 1},
	}}
	registry := promexporter_metrics.NewRegistry("filesystem_exporter_test_info")
	w := &Worker{config: cfg, metrics: metrics.NewFilesystemRegistry(registry)}

	return w, queue.Job{Name: "data", Path: base, Timeout: time.Minute}
}

func mkdir(t *testing.T, path string, mode os.FileMode) {
	t.Helper()

	if err := os.Mkdir(path, mode); err != nil {
		t.Fatal(err)
	}
}

func TestProcessDirectory_UnreadableSubdirectory(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read everything")
	}

	base := t.TempDir()
	mkdir(t, filepath.Join(base, "ok"), 0o750)
	mkdir(t, filepath.Join(base, "locked"), 0o000)

	w, job := directoryWorker(base)

	if err := w.processDirectory(context.Background(), job); err != nil {
		t.Fatalf("one unreadable directory failed the whole scan: %v", err)
	}

	if n := testutil.CollectAndCount(w.metrics.DirectorySizeGauge); n < 2 {
		t.Errorf("series = %d, want the base and readable directory", n)
	}
}

func TestProcessDirectory_DeletedSubdirectory(t *testing.T) {
	base := t.TempDir()
	gone := filepath.Join(base, "gone")
	mkdir(t, gone, 0o750)

	w, job := directoryWorker(base)

	if err := w.processDirectory(context.Background(), job); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}

	if err := w.processDirectory(context.Background(), job); err != nil {
		t.Fatal(err)
	}

	if n := testutil.CollectAndCount(w.metrics.DirectorySizeGauge); n != 1 {
		t.Errorf("series = %d, want only the base directory", n)
	}
}
