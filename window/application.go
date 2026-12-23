package window

// Application is the process-wide object created before the root Window.
// OnCreate runs once before the root Window is created; OnTerminate runs after
// the root Window and all other windows are destroyed, when the message loop
// exits normally.
type Application interface {
	OnCreate()
	OnTerminate()
}

// ApplicationBase supplies no-op Application callbacks. Embed it in a custom
// Application to avoid implementing both methods.
type ApplicationBase struct{}

// OnCreate does nothing.
func (ApplicationBase) OnCreate() {}

// OnTerminate does nothing.
func (ApplicationBase) OnTerminate() {}
