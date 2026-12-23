package async

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRunAsyncAlias(t *testing.T) {
	done := make(chan int, 1)
	handle := RunAsync(context.Background(), Async[int]().
		Run(func() (int, error) { return 7, nil }).
		Then(func(value int, err error) {
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			done <- value
		}))
	if handle == nil {
		t.Fatal("RunAsync returned nil")
	}
	select {
	case got := <-done:
		if got != 7 {
			t.Fatalf("RunAsync value = %d, want 7", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for RunAsync")
	}
}

func TestAsyncErrorUnwrapAndStackTrace(t *testing.T) {
	want := errors.New("boom")
	err := NewError(want)
	if !errors.Is(err, want) || !errors.Is(err.Unwrap(), want) {
		t.Fatalf("async error does not unwrap to %v", want)
	}
	if len(err.StackTrace()) == 0 {
		t.Fatal("async error stack trace is empty")
	}
	var nilErr *Error
	if nilErr.Unwrap() != nil || nilErr.StackTrace() != nil || nilErr.Error() != "<nil>" {
		t.Fatal("nil async error methods are inconsistent")
	}
	if NewError(nil) != nil {
		t.Fatal("NewError(nil) returned a non-nil error")
	}
}
