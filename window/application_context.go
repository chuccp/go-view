package window

import (
	"context"
	"reflect"
	"time"
)

// ApplicationContext provides access to the Application, application-scoped
// dependencies, and a context.Context lifecycle. The process-wide instance uses
// the application lifetime; each Window generation and Worker run receives its
// own lifecycle-scoped instance.
type ApplicationContext struct {
	host *windowHost
	context.Context
}

var _ context.Context = (*ApplicationContext)(nil)

// Deadline returns the context deadline, if any.
func (c *ApplicationContext) Deadline() (time.Time, bool) {
	if c == nil || c.Context == nil {
		return time.Time{}, false
	}
	return c.Context.Deadline()
}

// Done returns the context cancellation channel.
func (c *ApplicationContext) Done() <-chan struct{} {
	if c == nil || c.Context == nil {
		return nil
	}
	return c.Context.Done()
}

// Err returns the context cancellation cause.
func (c *ApplicationContext) Err() error {
	if c == nil || c.Context == nil {
		return nil
	}
	return c.Context.Err()
}

// Value returns a context value.
func (c *ApplicationContext) Value(key any) any {
	if c == nil || c.Context == nil {
		return nil
	}
	return c.Context.Value(key)
}

// App returns the process-wide Application.
func (c *ApplicationContext) App() Application {
	if c == nil || c.host == nil {
		return nil
	}
	return c.host.app
}

// GetDependency returns the application-scoped dependency assignable to T.
// Dependencies have no lifecycle and are resolved by type only.
func (c *ApplicationContext) GetDependency[T any]() (T, bool) {
	var zero T
	if c == nil || c.host == nil || c.host.dependencies == nil {
		return zero, false
	}
	return c.host.dependencies.Dependency[T]()
}

// MustGetDependency returns a dependency or panics when it is unavailable.
func (c *ApplicationContext) MustGetDependency[T any]() T {
	dependency, ok := c.GetDependency[T]()
	if !ok {
		panic(dependencyUnavailableMessage[T]())
	}
	return dependency
}

func dependencyUnavailableMessage[T any]() string {
	return "goview: dependency " + reflect.TypeFor[T]().String() + " is unavailable"
}
