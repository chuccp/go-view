package system

import (
	"github.com/chuccp/go-view/view"
)

// AccessibilityProvider exposes the current semantic tree for one Window.
type AccessibilityProvider interface {
	AccessibilityTree() []view.AccessibilityNode
	PerformAccessibilityAction(id uint64, action string) bool
}

// AccessibilityAnnouncer lets the active window request an assistive
// technology announcement.
type AccessibilityAnnouncer interface {
	Announce(text string, priority view.AccessibilityAnnouncementPriority) bool
}
