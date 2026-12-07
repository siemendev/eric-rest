package eric

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func worker() *Library {
	l := newLibrary()
	go func() {
		defer close(l.stopped)
		l.serve(nil)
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

func TestWaitingCallAfterCloseReturns(t *testing.T) {
	l := worker()
	release := make(chan struct{})
	started := make(chan struct{})
	go func() {
		_ = l.do(context.Background(), func(*api) {
			close(started)
			<-release
		})
	}()
	<-started

	waited := make(chan error, 1)
	go func() { waited <- l.do(context.Background(), func(*api) { t.Error("ran after Close") }) }()
	closed := make(chan struct{})
	go func() { l.Close(); close(closed) }()
	select {
	case err := <-waited:
		if !errors.Is(err, ErrClosed) {
			t.Fatalf("waiting call: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("waiting call still blocks after Close")
	}
	close(release)
	<-closed
	l.Close()
	if err := l.do(context.Background(), func(*api) {}); !errors.Is(err, ErrClosed) {
		t.Fatalf("call after Close: %v", err)
	}
}

type queueLog struct {
	mu     sync.Mutex
	events []string
}

func (q *queueLog) add(e string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.events = append(q.events, e)
}

func (q *queueLog) Enqueued()               { q.add("enqueued") }
func (q *queueLog) Started(time.Duration)   { q.add("started") }
func (q *queueLog) Abandoned(time.Duration) { q.add("abandoned") }
func (q *queueLog) Finished()               { q.add("finished") }
func (q *queueLog) String() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return strings.Join(q.events, " ")
}

func TestObserverFollowsTheQueue(t *testing.T) {
	l := worker()
	defer l.Close()
	q := &queueLog{}
	l.Observe(q)

	if err := l.do(context.Background(), func(*api) {}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = l.do(ctx, func(*api) {})
	if got := q.String(); got != "enqueued started finished enqueued abandoned" {
		t.Fatalf("events: %s", got)
	}
}
