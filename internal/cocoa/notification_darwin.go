//go:build darwin

package cocoa

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego/objc"
)

var (
	_ system.NotificationBackend = (*Platform)(nil)

	notificationClickMu sync.RWMutex
	notificationClick   func(string)
	nextNotificationID  atomic.Uint64
)

func notificationDelegateMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{
			Cmd: selector("userNotificationCenter:shouldPresentNotification:"),
			Fn:  func(objc.ID, objc.SEL, objc.ID, objc.ID) bool { return true },
		},
		{Cmd: selector("userNotificationCenter:didActivateNotification:"), Fn: notificationActivated},
	}
}

func notificationActivated(_ objc.ID, _ objc.SEL, _ objc.ID, notification objc.ID) {
	if notification == 0 {
		return
	}
	identifier := notification.Send(selector("identifier"))
	if identifier == 0 {
		return
	}
	notificationClickMu.RLock()
	handler := notificationClick
	notificationClickMu.RUnlock()
	if handler != nil {
		handler(stringFromID(identifier))
	}
}

// SetNotificationClickHandler installs the application notification callback.
func (p *Platform) SetNotificationClickHandler(handler func(id string)) bool {
	notificationClickMu.Lock()
	notificationClick = handler
	notificationClickMu.Unlock()
	return true
}

// ShowNotification delivers one NSUserNotification.
func (p *Platform) ShowNotification(options system.NotificationOptions) error {
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	center := notificationCenter()
	if center == 0 {
		return errors.New("goview: NSUserNotificationCenter is unavailable")
	}
	if notificationDelegate == 0 {
		notificationDelegate = retain(
			objc.ID(notificationDelegateClass).Send(selector("alloc")).Send(selector("init")),
		)
		center.Send(selector("setDelegate:"), notificationDelegate)
	}
	note := objc.ID(objc.GetClass("NSUserNotification")).
		Send(selector("alloc")).
		Send(selector("init"))
	if note == 0 {
		return errors.New("goview: failed to create NSUserNotification")
	}
	defer autorelease(note)
	id := options.ID
	if id == "" {
		id = fmt.Sprintf("go-view-%d", nextNotificationID.Add(1))
	}
	note.Send(selector("setIdentifier:"), nsString(id))
	if options.Title != "" {
		note.Send(selector("setTitle:"), nsString(options.Title))
	}
	if options.Subtitle != "" {
		note.Send(selector("setSubtitle:"), nsString(options.Subtitle))
	}
	if options.Body != "" {
		note.Send(selector("setInformativeText:"), nsString(options.Body))
	}
	if len(options.Image) > 0 {
		data := objc.ID(objc.GetClass("NSData")).Send(
			selector("dataWithBytes:length:"),
			unsafe.Pointer(&options.Image[0]),
			uint64(len(options.Image)),
		)
		if data != 0 {
			image := objc.ID(objc.GetClass("NSImage")).
				Send(selector("alloc")).
				Send(selector("initWithData:"), data)
			if image != 0 {
				note.Send(selector("setContentImage:"), image)
				autorelease(image)
			}
		}
	}
	center.Send(selector("deliverNotification:"), note)
	return nil
}

// CloseNotification removes a delivered notification with the matching ID.
func (p *Platform) CloseNotification(id string) error {
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	center := notificationCenter()
	delivered := center.Send(selector("deliveredNotifications"))
	count := objc.Send[uint64](delivered, selector("count"))
	for index := uint64(0); index < count; index++ {
		note := delivered.Send(selector("objectAtIndex:"), index)
		identifier := note.Send(selector("identifier"))
		if identifier != 0 && stringFromID(identifier) == id {
			center.Send(selector("removeDeliveredNotification:"), note)
		}
	}
	return nil
}

// ClearNotifications removes delivered and scheduled notifications.
func (p *Platform) ClearNotifications() error {
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	center := notificationCenter()
	center.Send(selector("removeAllDeliveredNotifications"))
	center.Send(selector("removeAllScheduledNotifications"))
	return nil
}

func notificationCenter() objc.ID {
	class := objc.GetClass("NSUserNotificationCenter")
	if class == 0 {
		return 0
	}
	return objc.ID(class).Send(selector("defaultUserNotificationCenter"))
}
