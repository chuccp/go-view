package system

// NotificationOptions describes one system notification.
type NotificationOptions struct {
	ID       string
	Group    string
	Title    string
	Subtitle string
	Body     string
	Image    []byte
	Silent   bool
}

// NotificationBackend presents notifications and reports activation clicks.
type NotificationBackend interface {
	ShowNotification(options NotificationOptions) error
	CloseNotification(id string) error
	ClearNotifications() error
	SetNotificationClickHandler(handler func(id string)) bool
}
