package view

import (
	"context"
	"slices"
)

// Axis selects a horizontal or vertical virtual-list main axis.
type Axis uint8

const (
	AxisVertical Axis = iota
	AxisHorizontal
)

// ItemViewType identifies a concrete item presentation.
type ItemViewType int

// NoStableID marks a ViewHolder without a stable identity.
const NoStableID int64 = -1

// ViewHolder owns one reusable item View.
type ViewHolder struct {
	View     ViewRef
	ViewType ItemViewType
	Position int
	StableID int64
}

// NewViewHolder initializes a reusable item holder.
func NewViewHolder(item ViewRef, viewType ItemViewType) *ViewHolder {
	return &ViewHolder{View: item, ViewType: viewType, Position: -1, StableID: NoStableID}
}

// VirtualAdapter supplies items to VirtualListView.
type VirtualAdapter interface {
	Count() int
	ViewType(position int) ItemViewType
	CreateViewHolder(ctx Context, viewType ItemViewType) *ViewHolder
	BindViewHolder(holder *ViewHolder, position int, payloads ...any)
}

// StableIDAdapter optionally provides stable item identities.
type StableIDAdapter interface {
	StableID(position int) int64
}

// PrefetchDirection identifies the scroll direction for speculative work.
type PrefetchDirection uint8

const (
	PrefetchForward PrefetchDirection = iota + 1
	PrefetchBackward
)

// PrefetchRequest asks an adapter to prepare data or resources for an
// off-screen range. It must not create or mutate Views.
type PrefetchRequest struct {
	First       int
	Last        int
	Direction   PrefetchDirection
	Visible     ItemRange
	Viewport    Size
	DataVersion uint64
}

// PrefetchAdapter optionally prepares data and resources ahead of scrolling.
// Prefetch must return quickly and should use ctx for cancellation.
type PrefetchAdapter interface {
	Prefetch(ctx context.Context, request PrefetchRequest)
}

// PrefetchStats reports speculative work scheduled by a virtual list.
type PrefetchStats struct {
	Submitted int
	Cancelled int
}

// SpanSizeAdapter optionally controls GridLayoutManager item spans.
type SpanSizeAdapter interface {
	SpanSize(position int) int
}

// AdapterObserver receives holder lifecycle events.
type AdapterObserver interface {
	OnViewRecycled(holder *ViewHolder)
	OnViewAttached(holder *ViewHolder)
	OnViewDetached(holder *ViewHolder)
}

// VirtualListNotifier sends item update notifications to VirtualListView.
type VirtualListNotifier interface {
	NotifyItemInserted(position int)
	NotifyItemRemoved(position int)
	NotifyRangeInserted(start, count int)
	NotifyRangeRemoved(start, count int)
	NotifyItemChanged(position int, payloads ...any)
	NotifyItemMoved(from, to int)
	NotifyRangeChanged(start, count int)
	NotifyDataSetChanged()
}

// AdapterLifecycle attaches and detaches an Adapter from a VirtualListView.
type AdapterLifecycle interface {
	OnAttachedToVirtualList(notifier VirtualListNotifier)
	OnDetachedFromVirtualList()
}

type adapterChangeKind uint8

const (
	adapterChangeInsert adapterChangeKind = iota
	adapterChangeRemove
	adapterChangeMove
	adapterChangeContent
)

type adapterChange struct {
	kind        adapterChangeKind
	position    int
	newPosition int
	count       int
	payloads    []any
}

// ApplyTo maps a keyed diff to the corresponding list notifications.
func (d KeyedDiff[T, K]) ApplyTo(list *VirtualListView) {
	if list == nil {
		return
	}
	d.ApplyToNotifier(list)
}

// ApplyToNotifier emits diff changes through the list notification contract.
func (d KeyedDiff[T, K]) ApplyToNotifier(list VirtualListNotifier) {
	if list == nil {
		return
	}
	removed := append([]AdapterChange(nil), d.Removed...)
	slices.SortFunc(removed, func(a, b AdapterChange) int { return b.Position - a.Position })
	for _, change := range removed {
		list.NotifyItemRemoved(change.Position)
	}
	inserted := append([]AdapterChange(nil), d.Inserted...)
	slices.SortFunc(inserted, func(a, b AdapterChange) int { return a.Position - b.Position })
	for _, change := range inserted {
		list.NotifyRangeInserted(change.Position, max(change.Count, 1))
	}
	for _, change := range d.Moved {
		list.NotifyItemMoved(change.Position, change.NewPosition)
	}
	changed := append([]AdapterChange(nil), d.Changed...)
	slices.SortFunc(changed, func(a, b AdapterChange) int { return a.Position - b.Position })
	for _, change := range changed {
		if change.Payload != nil {
			list.NotifyItemChanged(change.Position, change.Payload)
		} else {
			list.NotifyItemChanged(change.Position)
		}
	}
}
