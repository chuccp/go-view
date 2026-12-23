package window

// StartWorker starts a configured Worker for ctx's application. Repeated calls
// while the Worker is running deliver another OnStart intent.
func StartWorker(ctx *Context, worker Worker, intent *Intent) bool {
	if ctx == nil || ctx.core == nil || ctx.core.appHost == nil || ctx.core.appHost.workers == nil {
		return false
	}
	return ctx.core.appHost.workers.Start(worker, intent)
}

// StopWorker stops a running Worker and destroys its instance.
func StopWorker(ctx *Context, worker Worker) bool {
	if ctx == nil || ctx.core == nil || ctx.core.appHost == nil || ctx.core.appHost.workers == nil {
		return false
	}
	return ctx.core.appHost.workers.Stop(worker)
}
