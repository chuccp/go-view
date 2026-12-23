package view

import "time"

// Option configures an in-Window View feature at construction.
type Option func(*optionConfig)

type optionConfig struct {
	content                ViewRef
	cancelable             bool
	cancelableSet          bool
	canceledOnOutside      bool
	cancelOutsideSet       bool
	dismissOnDeactivate    bool
	dismissOnDeactivateSet bool
	dismissHandlers        []func()
	title                  string
	message                string
	text                   string
	actionText             string
	actionCallback         func()
	duration               time.Duration
	width                  float32
	anchor                 *View
	anchorRect             Rect
	offsetX                float32
	offsetY                float32
	placement              PopoverPlacement
	alertButtons           []AlertButton
	defaultButtonID        string
	cancelButtonID         string
}

func applyViewOptions(c *optionConfig, options ...Option) {
	for _, option := range options {
		if option != nil {
			option(c)
		}
	}
}

func configureView(options ...Option) optionConfig {
	var config optionConfig
	applyViewOptions(&config, options...)
	config.dismissHandlers = append([]func(){}, config.dismissHandlers...)
	config.alertButtons = append([]AlertButton(nil), config.alertButtons...)
	return config
}

func WithContent(content ViewRef) Option {
	return func(c *optionConfig) { c.content = content }
}

func WithCancelable(cancelable bool) Option {
	return func(c *optionConfig) {
		c.cancelable = cancelable
		c.cancelableSet = true
	}
}

func WithCanceledOnTouchOutside(cancel bool) Option {
	return func(c *optionConfig) {
		c.canceledOnOutside = cancel
		c.cancelOutsideSet = true
	}
}

// WithDismissOnDeactivate controls whether a modal layer is removed when its
// host Window loses activation. It defaults to true. Pass false for a dialog
// that should stay open while the user switches away from the Window.
func WithDismissOnDeactivate(dismiss bool) Option {
	return func(c *optionConfig) {
		c.dismissOnDeactivate = dismiss
		c.dismissOnDeactivateSet = true
	}
}

func WithDismiss(handler func()) Option {
	return func(c *optionConfig) {
		if handler != nil {
			c.dismissHandlers = append(c.dismissHandlers, handler)
		}
	}
}

func WithTitle(title string) Option     { return func(c *optionConfig) { c.title = title } }
func WithMessage(message string) Option { return func(c *optionConfig) { c.message = message } }
func WithText(text string) Option       { return func(c *optionConfig) { c.text = text } }

func WithAction(text string, callback func()) Option {
	return func(c *optionConfig) {
		c.actionText = text
		c.actionCallback = callback
	}
}

func WithDuration(duration time.Duration) Option {
	return func(c *optionConfig) { c.duration = duration }
}

func WithWidth(width float32) Option {
	return func(c *optionConfig) { c.width = max(width, 0) }
}

func WithAnchor(anchor *View) Option {
	return func(c *optionConfig) {
		c.anchor = anchor
		c.anchorRect = Rect{}
	}
}

func WithAnchorRect(rect Rect) Option {
	return func(c *optionConfig) {
		c.anchor = nil
		c.anchorRect = rect
	}
}

func WithOffset(x, y float32) Option {
	return func(c *optionConfig) { c.offsetX, c.offsetY = x, y }
}

func WithPlacement(placement PopoverPlacement) Option {
	return func(c *optionConfig) { c.placement = placement }
}

func WithAlertButton(button AlertButton) Option {
	return func(c *optionConfig) {
		c.alertButtons = append(c.alertButtons, button)
	}
}

func WithAlertButtons(buttons ...AlertButton) Option {
	return func(c *optionConfig) {
		c.alertButtons = append([]AlertButton(nil), buttons...)
	}
}

func WithDefaultButtonID(id string) Option {
	return func(c *optionConfig) { c.defaultButtonID = id }
}

func WithCancelButtonID(id string) Option {
	return func(c *optionConfig) { c.cancelButtonID = id }
}
