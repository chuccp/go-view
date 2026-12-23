package async

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func requireAsyncStack(t *testing.T, err error) *Error {
	t.Helper()
	var asyncErr *Error
	if !errors.As(err, &asyncErr) {
		t.Fatalf("error type = %T, want *async.Error", err)
	}
	if len(asyncErr.Stack) == 0 {
		t.Fatal("async.Error.Stack is empty")
	}
	return asyncErr
}

func TestAsyncTask(t *testing.T) {
	type result struct {
		value int
		err   error
	}
	done := make(chan result, 1)
	handle := Async[int]().
		Run(func() (int, error) { return 42, nil }).
		Then(func(v int, err error) { done <- result{value: v, err: err} }).
		Start(context.Background())
	if handle == nil {
		t.Fatal("Start returned nil")
	}
	select {
	case got := <-done:
		if got.value != 42 || got.err != nil {
			t.Fatalf("got %d, %v", got.value, got.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for result")
	}
}

func TestAsyncErrorAndPanic(t *testing.T) {
	errCh := make(chan error, 1)
	Async[int]().
		Run(func() (int, error) { panic("boom") }).
		Then(func(v int, err error) {
			if v != 0 {
				t.Errorf("value = %d, want zero", v)
			}
			errCh <- err
		}).
		Start(context.Background())
	select {
	case gotErr := <-errCh:
		if gotErr == nil || !strings.Contains(gotErr.Error(), "async: panic") {
			t.Fatalf("error = %v", gotErr)
		}
		requireAsyncStack(t, gotErr)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for panic result")
	}
}

func TestAsyncWorkError(t *testing.T) {
	want := context.Canceled
	errCh := make(chan error, 1)
	Async[int]().
		Run(func() (int, error) { return 0, want }).
		Then(func(_ int, err error) { errCh <- err }).
		Start(context.Background())
	select {
	case got := <-errCh:
		if got != want {
			t.Fatalf("error = %v, want %v", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for work error")
	}
}

func TestAsyncCancelDropsUpdate(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	workDone := make(chan struct{})
	handle := Async[int]().
		Run(func() (int, error) {
			close(started)
			<-release
			close(workDone)
			return 1, nil
		}).
		Then(func(int, error) { t.Error("update ran after cancel") }).
		Start(context.Background())
	<-started
	handle.Cancel()
	close(release)
	<-workDone
	time.Sleep(20 * time.Millisecond)
}

func TestAsyncRunCtxCancellation(t *testing.T) {
	started := make(chan struct{})
	done := make(chan struct{})
	handle := Async[int]().
		RunCtx(func(c context.Context) (int, error) {
			close(started)
			<-c.Done()
			close(done)
			return 0, c.Err()
		}).
		Then(func(int, error) { t.Error("update ran after RunCtx cancel") }).
		Start(context.Background())
	<-started
	handle.Cancel()
	<-done
	time.Sleep(20 * time.Millisecond)
}

func TestLatestAsync(t *testing.T) {
	startA := make(chan struct{})
	releaseA := make(chan struct{})
	doneA := make(chan struct{})
	result := make(chan int, 2)
	var latest LatestAsync[int]
	latest.Run(context.Background(), Async[int]().
		Run(func() (int, error) {
			close(startA)
			<-releaseA
			close(doneA)
			return 1, nil
		}).
		Then(func(value int, _ error) { result <- value }))
	<-startA

	latest.Run(context.Background(), Async[int]().
		Run(func() (int, error) { return 2, nil }).
		Then(func(value int, err error) {
			if err != nil {
				t.Errorf("err = %v", err)
			}
			result <- value
		}))
	close(releaseA)
	<-doneA
	select {
	case got := <-result:
		if got != 2 {
			t.Fatalf("got %d, want 2", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for latest result")
	}
	select {
	case value := <-result:
		t.Fatalf("stale task delivered %d", value)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestAsyncNilWork(t *testing.T) {
	if handle := Async[int]().Run(nil).Start(context.Background()); handle != nil {
		t.Fatal("task with nil work returned a handle")
	}
}

func TestGo(t *testing.T) {
	done := make(chan struct{})
	g := Go(func() error {
		close(done)
		return nil
	})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Go did not run the function")
	}
	if err := g.Wait(); err != nil {
		t.Fatalf("normal completion error = %v", err)
	}
	if err := Go(nil).Wait(); err == nil {
		t.Fatal("Go(nil) did not return an error")
	}
}

func TestGoErrorHandler(t *testing.T) {
	want := errors.New("work failed")
	errCh := make(chan error, 1)
	g := Go(func() error { return want }).Error(func(err error) {
		errCh <- err
	})
	select {
	case err := <-errCh:
		if !errors.Is(err, want) {
			t.Fatalf("error = %v, want %v", err, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the error handler")
	}
	if err := g.Wait(); !errors.Is(err, want) {
		t.Fatalf("Wait = %v, want %v", err, want)
	}
}

func TestGoPanicHandler(t *testing.T) {
	errCh := make(chan error, 1)
	errorCalled := make(chan struct{}, 1)
	g := Go(func() error { panic("boom") }).
		Error(func(error) { errorCalled <- struct{}{} }).
		Panic(func(err error) {
			errCh <- err
		})
	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "async: panic: boom") {
			t.Fatalf("error = %v, want async panic", err)
		}
		requireAsyncStack(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the panic handler")
	}
	select {
	case <-errorCalled:
		t.Fatal("Error handler ran for a panic")
	case <-time.After(50 * time.Millisecond):
	}
	if err := g.Wait(); err == nil {
		t.Fatal("Wait did not return the panic")
	}
}

func TestGoLateErrorHandler(t *testing.T) {
	want := errors.New("later")
	g := Go(func() error { return want })
	if err := g.Wait(); !errors.Is(err, want) {
		t.Fatalf("Wait = %v, want %v", err, want)
	}
	errCh := make(chan error, 1)
	g.Error(func(err error) { errCh <- err })
	select {
	case err := <-errCh:
		if !errors.Is(err, want) {
			t.Fatalf("error = %v, want %v", err, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("late Error handler did not run")
	}
}

func TestGoLatePanicHandler(t *testing.T) {
	g := Go(func() error { panic("later") })
	if err := g.Wait(); err == nil {
		t.Fatal("Wait did not return the panic")
	}
	errCh := make(chan error, 1)
	g.Panic(func(err error) { errCh <- err })
	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("panic handler got nil")
		}
		requireAsyncStack(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("late Panic handler did not run")
	}
}

func TestGoSuccessDoesNotCallHandlers(t *testing.T) {
	errCalled := make(chan struct{}, 1)
	panicCalled := make(chan struct{}, 1)
	g := Go(func() error { return nil }).
		Error(func(error) { errCalled <- struct{}{} }).
		Panic(func(error) { panicCalled <- struct{}{} })
	if err := g.Wait(); err != nil {
		t.Fatalf("error = %v", err)
	}
	for name, called := range map[string]chan struct{}{"Error": errCalled, "Panic": panicCalled} {
		select {
		case <-called:
			t.Fatalf("%s handler ran on success", name)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func TestGoErrorDoesNotRunPanicHandler(t *testing.T) {
	panicCalled := make(chan struct{}, 1)
	g := Go(func() error { return errors.New("user") }).
		Panic(func(error) { panicCalled <- struct{}{} })
	if err := g.Wait(); err == nil {
		t.Fatal("Wait did not return the user error")
	}
	select {
	case <-panicCalled:
		t.Fatal("Panic handler ran for a returned error")
	case <-time.After(50 * time.Millisecond):
	}
}
