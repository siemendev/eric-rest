package eric

import (
	"context"
	"errors"
	"testing"
	"time"
)

func worker() *Library {
	l := &Library{jobs: make(chan func(*api))}
	go func() {
		for job := range l.jobs {
			job(nil)
		}
	}()
	return l
}

func TestCancelledJobNeverRuns(t *testing.T) {
	l := worker()
	defer l.Close()

	release := make(chan struct{})
	started := make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- l.do(context.Background(), func(*api) {
			close(started)
			<-release
		})
	}()
	<-started

	ctx, cancel := context.WithCancel(context.Background())
	ran := false
	waited := make(chan error, 1)
	go func() { waited <- l.do(ctx, func(*api) { ran = true }) }()
	cancel()
	select {
	case err := <-waited:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("queued job: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled caller still waits for the running job")
	}

	close(release)
	if err := <-first; err != nil {
		t.Fatalf("running job: %v", err)
	}
	if err := l.do(context.Background(), func(*api) {}); err != nil {
		t.Fatal(err)
	}
	if ran {
		t.Fatal("cancelled job ran")
	}
}

func TestEndedContextNeverRunsOnAnIdleQueue(t *testing.T) {
	l := worker()
	defer l.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for range 100 {
		ran := false
		if err := l.do(ctx, func(*api) { ran = true }); !errors.Is(err, context.Canceled) || ran {
			t.Fatalf("err %v ran %v", err, ran)
		}
	}
}

func TestRunningJobFinishes(t *testing.T) {
	l := worker()
	defer l.Close()
	ctx, cancel := context.WithCancel(context.Background())
	finished := false
	err := l.do(ctx, func(*api) {
		cancel()
		finished = true
	})
	if err != nil || !finished {
		t.Fatalf("err %v finished %v", err, finished)
	}
}
