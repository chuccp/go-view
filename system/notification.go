package system

import (
	"errors"
	"sync"

	internalsystem "github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/internal/util"
)

// NotificationOptions describes one application notification.
type NotificationOptions struct {
	ID       string
	Group    string
	Title    string
	Subtitle string
	Body     string
	Image    []byte
	Silent   bool
}

// NotificationEvent is delivered when the user activates a notification.
type NotificationEvent struct {
	ID    string
	Group string
}

// NotificationAdapter is the system notification adapter.
type NotificationAdapter interface {
	Supported() bool
	Show(options NotificationOptions) error
	Close(id string) error
	Clear() error
	OnClick(fn func(NotificationEvent)) (cancel func())
}

// NotificationBackend is the platform contract consumed by NotificationManager.
type NotificationBackend interface {
	Supported() bool
	IsUIThread() bool
	ShowNotification(options NotificationOptions) error
	CloseNotification(id string) error
	ClearNotifications() error
	SetNotificationClickHandler(handler func(id string)) bool
}

var _ NotificationAdapter = (*NotificationManager)(nil)

// NotificationManager presents application notifications.
type NotificationManager struct {
	backend NotificationBackend

	mu         sync.Mutex
	groups     map[string]string
	listeners  []func(NotificationEvent)
	handlerSet bool
}

// NewNotificationManager creates a notification manager backed by backend. A
// nil backend yields an unsupported manager.
func NewNotificationManager(backend NotificationBackend) *NotificationManager {
	return &NotificationManager{backend: backend, groups: make(map[string]string)}
}

// Supported reports whether the backend can present notifications.
func (n *NotificationManager) Supported() bool {
	return n != nil && n.backend != nil && n.backend.Supported()
}

// Show presents a notification. Reusing an ID replaces the previous
// notification when the backend supports replacement.
func (n *NotificationManager) Show(options NotificationOptions) error {
	backend, err := n.requireBackend()
	if err != nil {
		return err
	}
	if util.IsBlank(options.Title) && util.IsBlank(options.Body) {
		return errors.New("goview: notification title or body is required")
	}
	n.installClickHandler()
	n.mu.Lock()
	if options.ID == "" {
		options.ID = "notification"
	}
	n.groups[options.ID] = options.Group
	options.Image = append([]byte(nil), options.Image...)
	n.mu.Unlock()
	return backend.ShowNotification(options)
}

// Close removes one delivered notification by ID.
func (n *NotificationManager) Close(id string) error {
	backend, err := n.requireBackend()
	if err != nil {
		return err
	}
	n.mu.Lock()
	delete(n.groups, id)
	n.mu.Unlock()
	return backend.CloseNotification(id)
}

// Clear removes all notifications owned by the application.
func (n *NotificationManager) Clear() error {
	backend, err := n.requireBackend()
	if err != nil {
		return err
	}
	n.mu.Lock()
	clear(n.groups)
	n.mu.Unlock()
	return backend.ClearNotifications()
}

// OnClick installs a notification activation callback. The returned function
// removes the listener.
func (n *NotificationManager) OnClick(fn func(NotificationEvent)) (cancel func()) {
	if n == nil || fn == nil {
		return func() {}
	}
	n.installClickHandler()
	n.mu.Lock()
	n.listeners = append(n.listeners, fn)
	index := len(n.listeners) - 1
	n.mu.Unlock()
	return func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		if index < 0 || index >= len(n.listeners) {
			return
		}
		n.listeners[index] = nil
	}
}

func (n *NotificationManager) requireBackend() (NotificationBackend, error) {
	if n == nil || n.backend == nil {
		return nil, internalsystem.ErrAdapterUnsupported
	}
	if !n.backend.IsUIThread() {
		return nil, internalsystem.ErrAdapterUIThread
	}
	if !n.backend.Supported() {
		return nil, internalsystem.ErrAdapterUnsupported
	}
	return n.backend, nil
}

func (n *NotificationManager) installClickHandler() {
	n.mu.Lock()
	if n.handlerSet {
		n.mu.Unlock()
		return
	}
	n.handlerSet = true
	n.mu.Unlock()
	if n.backend == nil || !n.backend.Supported() {
		return
	}
	if !n.backend.SetNotificationClickHandler(n.dispatchClick) {
		n.mu.Lock()
		n.handlerSet = false
		n.mu.Unlock()
	}
}

func (n *NotificationManager) dispatchClick(id string) {
	if n == nil {
		return
	}
	n.mu.Lock()
	group := n.groups[id]
	listeners := append([]func(NotificationEvent){}, n.listeners...)
	n.mu.Unlock()
	event := NotificationEvent{ID: id, Group: group}
	for _, listener := range listeners {
		if listener != nil {
			listener(event)
		}
	}
}
