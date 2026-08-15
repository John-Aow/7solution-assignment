package worker

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type countRepository struct{ calls atomic.Int32 }

func (r *countRepository) Count(context.Context) (int64, error) {
	r.calls.Add(1)
	return 1, nil
}

func TestLogUserCountStopsAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	repository := &countRepository{}
	done := make(chan struct{})
	go func() {
		LogUserCount(ctx, repository, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Millisecond)
		close(done)
	}()
	time.Sleep(5 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop")
	}
	if repository.calls.Load() == 0 {
		t.Fatal("worker did not count users")
	}
}

type failingCountRepository struct{ calls atomic.Int32 }

func (r *failingCountRepository) Count(context.Context) (int64, error) {
	r.calls.Add(1)
	return 0, context.DeadlineExceeded
}

func TestLogUserCountLogsCountErrorsAndContinues(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var output bytes.Buffer
	repository := &failingCountRepository{}
	done := make(chan struct{})
	go func() {
		LogUserCount(ctx, repository, slog.New(slog.NewTextHandler(&output, nil)), time.Millisecond)
		close(done)
	}()

	deadline := time.After(time.Second)
	for repository.calls.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("worker did not call repository")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop")
	}
	if !strings.Contains(output.String(), "count users") {
		t.Fatalf("error log = %q", output.String())
	}
}
