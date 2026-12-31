//go:build !windows

package windownotify

func NeedsTopmostNotificationPopup() bool             { return false }
func ShowTopmostNotificationPopup(title, body string) {}
