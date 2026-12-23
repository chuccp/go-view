package async

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPoolLimitsWorkersAndRunsAllJobs(t *testing.T) {
	pool := NewPool(3, 32)
	defer pool.Close()
	const jobs = 30
	active := make(chan struct{}, jobs)
	release := make(chan struct{})
	done := make(chan struct{}, jobs)
	for range jobs {
		if err := pool.Submit(context.Background(), func() {
			active <- struct{}{}
			<-release
			done <- struct{}{}
		}); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		select {
		case <-active:
		case <-time.After(time.Second):
			t.Fatal("pool did not start maximum workers")
		}
	}
	close(release)
	for range jobs {
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("pool did not finish all jobs")
		}
	}
	workers, _, completed := pool.Stats()
	if workers > 3 || completed != jobs {
		t.Fatalf("workers=%d completed=%d", workers, completed)
	}
}

func TestPoolCancellationAndPanicHandler(t *testing.T) {
	pool := NewPool(1, 4)
	defer pool.Close()
	panicked := make(chan any, 1)
	pool.SetPanicHandler(func(value any) { panicked <- value })
	if err := pool.Submit(context.Background(), func() { panic("boom") }); err != nil {
		t.Fatal(err)
	}
	select {
	case value := <-panicked:
		if value != "boom" {
			t.Fatalf("panic = %v", value)
		}
	case <-time.After(time.Second):
		t.Fatal("panic handler did not run")
	}
	blocker := make(chan struct{})
	if err := pool.Submit(context.Background(), func() { <-blocker }); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := pool.Submit(ctx, func() { t.Error("canceled job ran") }); err == nil {
		t.Fatal("canceled submit succeeded")
	}
	close(blocker)
}

func TestPoolRequiresContext(t *testing.T) {
	pool := NewPool(1, 1)
	defer pool.Close()
	if err := pool.Submit(nil, func() {}); !errors.Is(err, ErrPoolContextRequired) {
		t.Fatalf("Submit(nil) error = %v", err)
	}
}
