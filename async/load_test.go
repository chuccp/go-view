package async

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestLoadTaskDeliversProgressBeforeResult(t *testing.T) {
	var mu sync.Mutex
	var progress []Progress
	var result int
	done := make(chan struct{}, 1)
	handle := Load[int]().
		Run(func(_ context.Context, reporter ProgressReporter) (int, error) {
			reporter.Report(Progress{Current: 1, Total: 4, Stage: "清单", Detail: "1 / 4"})
			reporter.Report(Progress{Current: 2, Total: 4, Stage: "图片"})
			return 9, nil
		}).
		OnProgress(func(update Progress) {
			mu.Lock()
			progress = append(progress, update)
			mu.Unlock()
		}).
		Then(func(value int, err error) {
			if err != nil {
				t.Errorf("load error = %v", err)
			}
			result = value
			done <- struct{}{}
		}).
		Start(context.Background())
	if handle == nil {
		t.Fatal("Load.Start returned nil")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for load")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(progress) != 2 || progress[0].Detail != "1 / 4" ||
		progress[1].Current != 2 || result != 9 {
		t.Fatalf("progress = %+v, result = %d", progress, result)
	}
}

func TestLoadTaskProgressWritesLatestStateWithoutQueue(t *testing.T) {
	reported := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	var got Progress
	Load[int]().
		Run(func(_ context.Context, reporter ProgressReporter) (int, error) {
			reporter.Report(Progress{Current: 1, Total: 4, Stage: "清单"})
			reporter.Report(Progress{Current: 3, Total: 4, Stage: "图片"})
			close(reported)
			<-release
			return 1, nil
		}).
		OnProgress(func(update Progress) {
			mu.Lock()
			got = update
			mu.Unlock()
		}).
		Then(func(int, error) {}).
		Start(context.Background())
	<-reported
	mu.Lock()
	current := got
	mu.Unlock()
	if current.Current != 3 || current.Stage != "图片" {
		t.Fatalf("latest progress = %+v", current)
	}
	close(release)
}

func TestLoadTaskCancelDropsResult(t *testing.T) {
	started := make(chan struct{})
	cancelled := make(chan struct{})
	handle := Load[int]().
		Run(func(ctx context.Context, _ ProgressReporter) (int, error) {
			close(started)
			<-ctx.Done()
			close(cancelled)
			return 0, ctx.Err()
		}).
		Then(func(int, error) { t.Error("result callback ran after cancel") }).
		Start(context.Background())
	<-started
	handle.Cancel()
	<-cancelled
	time.Sleep(20 * time.Millisecond)
}

func TestProgressRange(t *testing.T) {
	cases := []struct {
		progress Progress
		fraction float64
		percent  int
	}{
		{Progress{}, 0, 0},
		{Progress{Current: 1, Total: 4}, 0.25, 25},
		{Progress{Current: -1, Total: 4}, 0, 0},
		{Progress{Current: 8, Total: 4}, 1, 100},
	}
	for _, test := range cases {
		if got := test.progress.Fraction(); got != test.fraction {
			t.Fatalf("Fraction(%+v) = %v, want %v", test.progress, got, test.fraction)
		}
		if got := test.progress.Percent(); got != test.percent {
			t.Fatalf("Percent(%+v) = %d, want %d", test.progress, got, test.percent)
		}
	}
}

func TestLoadTaskNilWork(t *testing.T) {
	if handle := Load[int]().Run(nil).Start(context.Background()); handle != nil {
		t.Fatal("nil load work returned a handle")
	}
}
