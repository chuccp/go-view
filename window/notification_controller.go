package window

import (
	"fmt"
	"sync"
	"time"

	"github.com/chuccp/go-view/internal/windownotify"
	publicsystem "github.com/chuccp/go-view/system"
	"github.com/chuccp/go-view/view"
)

type windowNotice struct {
	title string
	body  string
}

// windowNotifier is owned by WindowController. It bridges worker completion
// callbacks to the UI thread and delivers one notice through every available
// channel in a single place: Windows notification + taskbar flash, an in-app
// transient banner, and a topmost auto-closing dialog on Windows 10 where tray
// balloons may be suppressed.
type windowNotifier struct {
	owner   *WindowController
	adapter publicsystem.NotificationAdapter
	signal  *view.State[uint64]
	mu      sync.Mutex
	next    uint64
	pending []windowNotice
}

// EnableNotifications initializes unified notification handling for this
// window. Call it on the UI thread after SetContentView has installed a root.
// It is idempotent.
func (w *WindowController) EnableNotifications() *WindowController {
	if w == nil || w.core == nil || w.core.host == nil || w.notifier != nil {
		return w
	}
	root := w.core.host.Content()
	if root == nil {
		return w
	}
	n := &windowNotifier{owner: w}
	if w.core.appHost != nil {
		manager := w.core.appHost.notificationManager()
		if manager != nil && manager.Supported() {
			n.adapter = manager
		}
	}
	n.signal = view.NewState(uint64(0))
	n.signal.Bind(root, view.StateReadDraw, func(seq uint64) {
		if seq != 0 {
			n.flush()
		}
	})
	w.notifier = n
	return w
}

// Notify sends a unified completion notification. It is safe to call from a
// worker goroutine; delivery is deferred to a fresh UI invalidation so it also
// works when called from inside another view.State callback.
func (w *WindowController) Notify(title, body string) bool {
	if w == nil || w.notifier == nil {
		return false
	}
	n := w.notifier
	n.mu.Lock()
	n.pending = append(n.pending, windowNotice{title: title, body: body})
	n.next++
	seq := n.next
	n.mu.Unlock()
	time.AfterFunc(10*time.Millisecond, func() {
		if n.signal != nil {
			n.signal.Store(seq)
		}
	})
	return true
}

func (n *windowNotifier) flush() {
	if n == nil || n.owner == nil {
		return
	}
	n.mu.Lock()
	items := n.pending
	n.pending = nil
	n.mu.Unlock()
	w := n.owner
	for i, item := range items {
		delivered := false
		if n.adapter != nil {
			err := n.adapter.Show(publicsystem.NotificationOptions{
				ID: fmt.Sprintf("go-view-notice-%d-%d", n.next, i), Group: "go-view-notifications",
				Title: item.title, Body: item.body,
			})
			delivered = err == nil
		}
		if !delivered {
			// Even if system notifications are unavailable, still provide the
			// QQ-style taskbar attention cue through the window controller.
			w.RequestAttention()
		}
		if w.core != nil && w.core.ctx != nil {
			view.ShowToast(w.core.ctx, view.WithText("通知："+item.title+"｜"+item.body), view.WithDuration(8*time.Second))
		}
		if windownotify.NeedsTopmostNotificationPopup() {
			windownotify.ShowTopmostNotificationPopup(item.title, item.body)
		}
	}
}
