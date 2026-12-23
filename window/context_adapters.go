package window

import (
	"time"

	"github.com/chuccp/go-view/device"
	internalsystem "github.com/chuccp/go-view/internal/system"
	publicsystem "github.com/chuccp/go-view/system"
)

var (
	errAdapterUnsupported = internalsystem.ErrAdapterUnsupported
	errAdapterUIThread    = internalsystem.ErrAdapterUIThread
)

func (h *windowHost) deviceManager() *device.Manager {
	if h == nil {
		return device.NewManager()
	}
	if h.devices == nil {
		h.devices = device.NewManager()
	}
	return h.devices
}

func (h *windowHost) powerManager() *publicsystem.PowerManager {
	if h == nil {
		return publicsystem.NewPowerManager(nil)
	}
	if h.power == nil {
		h.power = newWindowPowerManager(h)
	}
	return h.power
}

type windowPowerBackend struct {
	host *windowHost
}

func newWindowPowerManager(host *windowHost) *publicsystem.PowerManager {
	var backend publicsystem.PowerBackend
	if host != nil && host.platform != nil {
		backend = windowPowerBackend{host: host}
	}
	return publicsystem.NewPowerManager(backend)
}

func (b windowPowerBackend) Supported() bool {
	if b.host == nil || b.host.platform == nil {
		return false
	}
	_, ok := b.host.platform.(internalsystem.PowerBackend)
	return ok
}

func (b windowPowerBackend) KeepAwake(reason string, keepDisplayOn bool) (func(), error) {
	if b.host == nil || b.host.platform == nil {
		return nil, errAdapterUnsupported
	}
	if !b.host.platform.IsUIThread() {
		return nil, errAdapterUIThread
	}
	backend, ok := b.host.platform.(internalsystem.PowerBackend)
	if !ok {
		return nil, errAdapterUnsupported
	}
	return backend.KeepAwake(reason, keepDisplayOn)
}

func (b windowPowerBackend) IsOnBattery() bool {
	if b.host == nil || b.host.platform == nil {
		return false
	}
	backend, _ := b.host.platform.(internalsystem.PowerBackend)
	return backend != nil && backend.IsOnBattery()
}

func (b windowPowerBackend) IdleTime() time.Duration {
	if b.host == nil || b.host.platform == nil {
		return 0
	}
	backend, _ := b.host.platform.(internalsystem.PowerBackend)
	if backend == nil {
		return 0
	}
	return backend.IdleTime()
}

func (b windowPowerBackend) SetPowerEventHandler(handler func(publicsystem.PowerEvent)) bool {
	if b.host == nil || b.host.platform == nil {
		return false
	}
	backend, _ := b.host.platform.(internalsystem.PowerBackend)
	if backend == nil {
		return false
	}
	return backend.SetPowerEventHandler(handler)
}

func (b windowPowerBackend) IsUIThread() bool {
	if b.host == nil || b.host.platform == nil {
		return true
	}
	return b.host.platform.IsUIThread()
}

func (h *windowHost) notificationManager() *publicsystem.NotificationManager {
	if h == nil {
		return publicsystem.NewNotificationManager(nil)
	}
	if h.notifications == nil {
		h.notifications = newWindowNotificationManager(h)
	}
	return h.notifications
}

type windowNotificationBackend struct {
	host *windowHost
}

func newWindowNotificationManager(host *windowHost) *publicsystem.NotificationManager {
	var backend publicsystem.NotificationBackend
	if host != nil && host.platform != nil {
		backend = windowNotificationBackend{host: host}
	}
	return publicsystem.NewNotificationManager(backend)
}

func (b windowNotificationBackend) Supported() bool {
	if b.host == nil || b.host.platform == nil {
		return false
	}
	_, ok := b.host.platform.(internalsystem.NotificationBackend)
	return ok
}

func (b windowNotificationBackend) IsUIThread() bool {
	if b.host == nil || b.host.platform == nil {
		return true
	}
	return b.host.platform.IsUIThread()
}

func (b windowNotificationBackend) internalBackend() (internalsystem.NotificationBackend, error) {
	if b.host == nil || b.host.platform == nil {
		return nil, errAdapterUnsupported
	}
	backend, _ := b.host.platform.(internalsystem.NotificationBackend)
	if backend == nil {
		return nil, errAdapterUnsupported
	}
	return backend, nil
}

func (b windowNotificationBackend) ShowNotification(options publicsystem.NotificationOptions) error {
	backend, err := b.internalBackend()
	if err != nil {
		return err
	}
	return backend.ShowNotification(internalsystem.NotificationOptions{
		ID:       options.ID,
		Group:    options.Group,
		Title:    options.Title,
		Subtitle: options.Subtitle,
		Body:     options.Body,
		Image:    options.Image,
		Silent:   options.Silent,
	})
}

func (b windowNotificationBackend) CloseNotification(id string) error {
	backend, err := b.internalBackend()
	if err != nil {
		return err
	}
	return backend.CloseNotification(id)
}

func (b windowNotificationBackend) ClearNotifications() error {
	backend, err := b.internalBackend()
	if err != nil {
		return err
	}
	return backend.ClearNotifications()
}

func (b windowNotificationBackend) SetNotificationClickHandler(handler func(id string)) bool {
	backend, err := b.internalBackend()
	if err != nil {
		return false
	}
	return backend.SetNotificationClickHandler(handler)
}

func (h *windowHost) shellManager() *publicsystem.ShellManager {
	if h == nil {
		return publicsystem.NewShellManager(nil)
	}
	if h.shell == nil {
		h.shell = newWindowShellManager(h)
	}
	return h.shell
}

type windowShellBackend struct {
	host *windowHost
}

func newWindowShellManager(host *windowHost) *publicsystem.ShellManager {
	var backend publicsystem.ShellBackend
	if host != nil && host.platform != nil {
		backend = windowShellBackend{host: host}
	}
	return publicsystem.NewShellManager(backend)
}

func (b windowShellBackend) Supported() bool {
	if b.host == nil || b.host.platform == nil {
		return false
	}
	_, ok := b.host.platform.(internalsystem.ShellBackend)
	return ok
}

func (b windowShellBackend) IsUIThread() bool {
	if b.host == nil || b.host.platform == nil {
		return true
	}
	return b.host.platform.IsUIThread()
}

func (b windowShellBackend) internalBackend() (internalsystem.ShellBackend, error) {
	if b.host == nil || b.host.platform == nil {
		return nil, errAdapterUnsupported
	}
	backend, _ := b.host.platform.(internalsystem.ShellBackend)
	if backend == nil {
		return nil, errAdapterUnsupported
	}
	return backend, nil
}

func (b windowShellBackend) OpenExternal(address string) error {
	backend, err := b.internalBackend()
	if err != nil {
		return err
	}
	return backend.OpenExternal(address)
}

func (b windowShellBackend) OpenPath(path string) error {
	backend, err := b.internalBackend()
	if err != nil {
		return err
	}
	return backend.OpenPath(path)
}

func (b windowShellBackend) ShowInFolder(path string) error {
	backend, err := b.internalBackend()
	if err != nil {
		return err
	}
	return backend.ShowInFolder(path)
}

func (b windowShellBackend) Trash(path string) error {
	backend, err := b.internalBackend()
	if err != nil {
		return err
	}
	return backend.Trash(path)
}

func (b windowShellBackend) Beep() error {
	backend, err := b.internalBackend()
	if err != nil {
		return err
	}
	return backend.Beep()
}

func (h *windowHost) screenManager() *publicsystem.ScreenManager {
	if h == nil {
		return publicsystem.NewScreenManager(nil)
	}
	if h.screens == nil {
		h.screens = newWindowScreenManager(h)
	}
	return h.screens
}

type windowDisplayProvider struct {
	host *windowHost
}

func newWindowScreenManager(host *windowHost) *publicsystem.ScreenManager {
	var provider publicsystem.DisplayProvider
	if host != nil && host.platform != nil {
		if _, ok := host.platform.(internalsystem.DisplayProvider); ok {
			provider = windowDisplayProvider{host: host}
		}
	}
	return publicsystem.NewScreenManager(provider)
}

func (p windowDisplayProvider) Displays() []publicsystem.Display {
	if p.host == nil || p.host.platform == nil {
		return nil
	}
	provider, _ := p.host.platform.(internalsystem.DisplayProvider)
	if provider == nil {
		return nil
	}
	return provider.Displays()
}

func (h *windowHost) clipboardManager() *publicsystem.ClipboardManager {
	if h == nil {
		return publicsystem.NewClipboardManager(nil)
	}
	if h.clipboardMgr == nil {
		h.clipboardMgr = newWindowClipboardManager(h)
	}
	return h.clipboardMgr
}

type windowClipboardBackend struct {
	host *windowHost
}

func newWindowClipboardManager(host *windowHost) *publicsystem.ClipboardManager {
	var backend publicsystem.ClipboardBackend
	if host != nil && host.platform != nil {
		backend = windowClipboardBackend{host: host}
	}
	return publicsystem.NewClipboardManager(backend)
}

func (b windowClipboardBackend) Supported() bool {
	return b.RichClipboard() != nil || b.BasicClipboard() != nil
}

func (b windowClipboardBackend) IsUIThread() bool {
	if b.host == nil || b.host.platform == nil {
		return true
	}
	return b.host.platform.IsUIThread()
}

func (b windowClipboardBackend) RichClipboard() publicsystem.RichClipboardBackend {
	if b.host == nil || b.host.platform == nil {
		return nil
	}
	if _, ok := b.host.platform.(internalsystem.RichClipboardBackend); !ok {
		return nil
	}
	return windowRichClipboard{host: b.host}
}

func (b windowClipboardBackend) BasicClipboard() publicsystem.BasicClipboardBackend {
	if b.host == nil || b.host.platform == nil {
		return nil
	}
	if _, ok := b.host.platform.(internalsystem.Clipboard); !ok {
		return nil
	}
	return windowBasicClipboard{host: b.host}
}

type windowRichClipboard struct {
	host *windowHost
}

func (c windowRichClipboard) backend() (internalsystem.RichClipboardBackend, error) {
	if c.host == nil || c.host.platform == nil {
		return nil, errAdapterUnsupported
	}
	backend, _ := c.host.platform.(internalsystem.RichClipboardBackend)
	if backend == nil {
		return nil, errAdapterUnsupported
	}
	return backend, nil
}

func (c windowRichClipboard) ReadClipboard(formats []string) (publicsystem.ClipboardData, error) {
	backend, err := c.backend()
	if err != nil {
		return publicsystem.ClipboardData{}, err
	}
	data, err := backend.ReadClipboard(formats)
	if err != nil {
		return publicsystem.ClipboardData{}, err
	}
	return copyClipboardData(data), nil
}

func (c windowRichClipboard) WriteClipboard(data publicsystem.ClipboardData) error {
	backend, err := c.backend()
	if err != nil {
		return err
	}
	return backend.WriteClipboard(internalClipboardData(data))
}

func (c windowRichClipboard) ClearClipboard() error {
	backend, err := c.backend()
	if err != nil {
		return err
	}
	return backend.ClearClipboard()
}

type windowBasicClipboard struct {
	host *windowHost
}

func (c windowBasicClipboard) backend() internalsystem.Clipboard {
	if c.host == nil || c.host.platform == nil {
		return nil
	}
	backend, _ := c.host.platform.(internalsystem.Clipboard)
	return backend
}

func (c windowBasicClipboard) GetClipboardText() (string, bool) {
	backend := c.backend()
	if backend == nil {
		return "", false
	}
	return backend.GetClipboardText()
}

func (c windowBasicClipboard) SetClipboardText(text string) bool {
	backend := c.backend()
	if backend == nil {
		return false
	}
	return backend.SetClipboardText(text)
}

func copyClipboardData(data internalsystem.ClipboardData) publicsystem.ClipboardData {
	out := publicsystem.ClipboardData{
		Items: make([]publicsystem.ClipboardItem, 0, len(data.Items)),
		Files: append([]string(nil), data.Files...),
	}
	for _, item := range data.Items {
		out.Items = append(out.Items, publicsystem.ClipboardItem{
			MIME: item.MIME,
			Data: append([]byte(nil), item.Data...),
		})
	}
	return out
}

func internalClipboardData(data publicsystem.ClipboardData) internalsystem.ClipboardData {
	out := internalsystem.ClipboardData{
		Items: make([]internalsystem.ClipboardItem, 0, len(data.Items)),
		Files: append([]string(nil), data.Files...),
	}
	for _, item := range data.Items {
		out.Items = append(out.Items, internalsystem.ClipboardItem{
			MIME: item.MIME,
			Data: item.Data,
		})
	}
	return out
}

func (h *windowHost) globalShortcutManager() *publicsystem.GlobalShortcutManager {
	if h == nil {
		return publicsystem.NewGlobalShortcutManager(nil)
	}
	if h.shortcuts == nil {
		h.shortcuts = newWindowGlobalShortcutManager(h)
	}
	return h.shortcuts
}

type windowShortcutBackend struct {
	host *windowHost
}

func newWindowGlobalShortcutManager(host *windowHost) *publicsystem.GlobalShortcutManager {
	var backend publicsystem.GlobalShortcutBackend
	if host != nil && host.platform != nil {
		backend = windowShortcutBackend{host: host}
	}
	return publicsystem.NewGlobalShortcutManager(backend)
}

func (b windowShortcutBackend) Supported() bool {
	if b.host == nil || b.host.platform == nil {
		return false
	}
	_, ok := b.host.platform.(internalsystem.GlobalShortcutBackend)
	return ok
}

func (b windowShortcutBackend) IsUIThread() bool {
	if b.host == nil || b.host.platform == nil {
		return true
	}
	return b.host.platform.IsUIThread()
}

func (b windowShortcutBackend) RegisterGlobalShortcut(
	shortcut publicsystem.GlobalShortcut,
	handler func(),
) (publicsystem.ShortcutHandle, error) {
	if b.host == nil || b.host.platform == nil {
		return nil, errAdapterUnsupported
	}
	backend, _ := b.host.platform.(internalsystem.GlobalShortcutBackend)
	if backend == nil {
		return nil, errAdapterUnsupported
	}
	handle, err := backend.RegisterGlobalShortcut(internalsystem.Shortcut{
		Key:     shortcut.Key,
		Ctrl:    shortcut.Ctrl,
		Shift:   shortcut.Shift,
		Alt:     shortcut.Alt,
		Command: shortcut.Command,
	}, handler)
	if err != nil || handle == nil {
		return nil, err
	}
	return handle, nil
}
