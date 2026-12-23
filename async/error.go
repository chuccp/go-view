package async

import "runtime/debug"

// Error wraps an asynchronous panic with the stack of the goroutine that
// produced it. Panic handlers registered with Goroutine.Panic receive an error
// that can be inspected with errors.As:
//
//	async.Go(work).Panic(func(err error) {
//		var asyncErr *async.Error
//		if errors.As(err, &asyncErr) {
//			log.Printf("%v\n%s", asyncErr.Err, asyncErr.Stack)
//		}
//	})
type Error struct {
	// Err is the underlying failure, for example a recovered panic.
	Err error
	// Stack is the stack captured with debug.Stack at the failure site.
	Stack []byte
}

// NewError wraps err and captures the current goroutine stack. It returns nil
// when err is nil.
func NewError(err error) *Error {
	if err == nil {
		return nil
	}
	return &Error{Err: err, Stack: debug.Stack()}
}

// Error returns the underlying message followed by the captured stack.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Err == nil {
		return "async: <nil>"
	}
	if len(e.Stack) == 0 {
		return e.Err.Error()
	}
	return e.Err.Error() + "\n" + string(e.Stack)
}

// Unwrap returns the underlying error.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// StackTrace returns the stack captured with debug.Stack.
func (e *Error) StackTrace() []byte {
	if e == nil {
		return nil
	}
	return e.Stack
}
