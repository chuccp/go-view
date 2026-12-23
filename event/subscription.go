// Package event provides the lifecycle handle shared by Window and View event
// subscriptions.
package event

// SubscriptionState is the effective state of an event subscription.
type SubscriptionState uint8

const (
	// SubscriptionActive means events are delivered to the listener.
	SubscriptionActive SubscriptionState = iota
	// SubscriptionPaused means the listener remains registered but is skipped.
	SubscriptionPaused
	// SubscriptionClosed means the listener was permanently removed or its
	// owning window or view was released.
	SubscriptionClosed
)

// Subscription controls one registered event listener.
type Subscription interface {
	// State reports whether the listener is active, paused or permanently closed.
	State() SubscriptionState
	// Pause temporarily stops delivery. It returns false after Cancel.
	Pause() bool
	// Resume restores delivery when the owner is still alive and attached.
	// Manual pause state is cleared even when the owner is currently unavailable.
	Resume() bool
	// Cancel permanently removes the listener. It is idempotent.
	Cancel()
}
