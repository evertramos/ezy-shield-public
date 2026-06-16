//go:build linux

package collector_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/evertramos/ezy-shield/internal/collector"
	"github.com/evertramos/ezy-shield/pkg/sdk"
)

// testLogger returns a logger that writes to the test log.
func testLogger(t *testing.T) *slog.Logger {
	t.Helper()
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// TestFileTailCollector_NoPreexistingContent verifies that the collector does NOT
// emit lines that were already in the file before Run was called (tail -f semantics).
func TestFileTailCollector_NoPreexistingContent(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "auth*.log")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	// Write existing content before the collector starts.
	if _, err := f.WriteString("existing line\n"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	out := make(chan sdk.RawLine, 16)
	c := &collector.FileTailCollector{Path: f.Name(), Logger: testLogger(t)}

	done := make(chan error, 1)
	go func() {
		done <- c.Run(ctx, out)
	}()

	<-ctx.Done()
	err = <-done
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	close(out)
	var lines []string
	for rl := range out {
		lines = append(lines, string(rl.Line))
	}
	// Existing content must NOT appear.
	for _, l := range lines {
		if l == "existing line" {
			t.Errorf("pre-existing content was emitted: %q", l)
		}
	}
}

// TestFileTailCollector_EmitsNewLines verifies that lines written after startup are emitted.
func TestFileTailCollector_EmitsNewLines(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "auth*.log")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	defer func() { _ = os.Remove(f.Name()) }()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	out := make(chan sdk.RawLine, 16)
	c := &collector.FileTailCollector{Path: f.Name(), Logger: testLogger(t)}

	done := make(chan error, 1)
	go func() {
		done <- c.Run(ctx, out)
	}()

	// Give the collector a moment to open and seek to end.
	time.Sleep(100 * time.Millisecond)

	// Write a new line.
	const want = "new line after start"
	if _, err := f.WriteString(want + "\n"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// Wait for it to appear on the channel (or timeout).
	select {
	case rl := <-out:
		got := string(rl.Line)
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		// Verify Source is set correctly.
		if rl.Source != "file:"+c.Path {
			t.Errorf("source: got %q, want %q", rl.Source, "file:"+c.Path)
		}
	case <-time.After(2 * time.Second):
		t.Error("timeout waiting for new line to appear")
	}

	cancel()
	<-done
}

// TestFileTailCollector_ContextCancellation verifies that Run returns when ctx is cancelled.
func TestFileTailCollector_ContextCancellation(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "auth*.log")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	out := make(chan sdk.RawLine, 16)
	c := &collector.FileTailCollector{Path: f.Name(), Logger: testLogger(t)}

	done := make(chan error, 1)
	go func() {
		done <- c.Run(ctx, out)
	}()

	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned error on cancellation: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Error("Run did not return after context cancellation")
	}
}

// TestFileTailCollector_MissingFile verifies that Run returns an error when the
// file does not exist at startup.
func TestFileTailCollector_MissingFile(t *testing.T) {
	ctx := context.Background()
	out := make(chan sdk.RawLine, 1)
	c := &collector.FileTailCollector{
		Path:   "/tmp/ezyshield-nonexistent-test-file-abc123.log",
		Logger: testLogger(t),
	}
	err := c.Run(ctx, out)
	if err == nil {
		t.Error("expected error for missing file, got nil")
	}
}
