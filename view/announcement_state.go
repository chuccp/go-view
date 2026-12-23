package view

type liveAnnouncement struct {
	view *View
	text string
}

func (r *viewRoot) enqueueAnnouncement(v *View, text string) {
	if r == nil || v == nil || text == "" {
		return
	}
	r.announcementMu.Lock()
	r.pendingAnnouncements = append(r.pendingAnnouncements, liveAnnouncement{
		view: v,
		text: text,
	})
	r.announcementMu.Unlock()
	r.queue.Invalidate()
}

func (r *viewRoot) processAnnouncements() {
	if r == nil {
		return
	}
	r.announcementMu.Lock()
	pending := r.pendingAnnouncements
	r.pendingAnnouncements = nil
	r.announcementMu.Unlock()
	for _, item := range pending {
		if item.view != nil && item.view.root == r {
			item.view.announceLiveNow(item.text)
		}
	}
}
