package view

import "time"

func (r *viewRoot) updateTooltip(v *View) {
	if r == nil {
		return
	}
	r.tooltipSeq++
	if r.tooltipVisible || r.tooltipTarget != nil {
		r.tooltipVisible = false
		r.tooltipTarget = nil
		r.tooltipText = ""
		r.tooltipDue = time.Time{}
		r.queue.Invalidate()
	}
	if v == nil || r.ctx == nil || !r.mouseInside {
		return
	}
	text, delay := tooltipFor(v)
	if text == "" {
		return
	}
	r.tooltipTarget = v
	r.tooltipText = text
	r.tooltipDue = time.Now().Add(delay)
	r.wakeAfter(delay)
}

func (r *viewRoot) hideTooltip() {
	if r == nil {
		return
	}
	r.tooltipSeq++
	if !r.tooltipVisible && r.tooltipTarget == nil {
		return
	}
	r.tooltipTarget = nil
	r.tooltipText = ""
	r.tooltipVisible = false
	r.tooltipDue = time.Time{}
	r.queue.Invalidate()
}

func (r *viewRoot) wakeAfter(delay time.Duration) {
	if r == nil || delay < 0 {
		return
	}
	time.AfterFunc(delay, func() {
		if r != nil {
			r.queue.Invalidate()
		}
	})
}

func (r *viewRoot) processTimers() {
	if r == nil {
		return
	}
	now := time.Now()
	if !r.longPressDue.IsZero() && !now.Before(r.longPressDue) {
		r.longPressDue = time.Time{}
		press := r.press
		if press != nil && press.root == r && press.IsShown() && !press.isDisabled() {
			r.longPressTarget = press
			ev := r.makeEvent(EventLongPress, press, r.mouseX, r.mouseY, MouseLeft)
			r.dispatchEvent(ev, press, true, nil)
		}
	}
	if !r.tooltipDue.IsZero() && !now.Before(r.tooltipDue) {
		r.tooltipDue = time.Time{}
		target := r.tooltipTarget
		text := r.tooltipText
		if target != nil && target.root == r && target == r.hover && r.mouseInside &&
			r.press == nil && text != "" {
			r.tooltipVisible = true
		}
	}
	if !r.toastDeadline.IsZero() && !now.Before(r.toastDeadline) {
		r.toastDeadline = time.Time{}
		r.DismissToast(nil)
	}
}

func tooltipFor(v *View) (string, time.Duration) {
	delay := defaultTooltipWait
	for n := v; n != nil; n = n.parentView() {
		if n.tooltip != "" {
			if n.tooltipDelay > 0 {
				delay = n.tooltipDelay
			}
			return n.tooltip, delay
		}
	}
	return "", delay
}
