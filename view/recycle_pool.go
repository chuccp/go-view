package view

// RecyclePoolStats reports holder reuse counters.
type RecyclePoolStats struct {
	Attached int
	Pooled   int
	Created  uint64
	Reused   uint64
}

type recyclePool struct {
	maxPerType int
	byType     map[ItemViewType][]*ViewHolder
	stats      RecyclePoolStats
}

func newRecyclePool(maxPerType int) *recyclePool {
	if maxPerType <= 0 {
		maxPerType = 8
	}
	return &recyclePool{
		maxPerType: maxPerType,
		byType:     make(map[ItemViewType][]*ViewHolder),
	}
}

func (p *recyclePool) Acquire(viewType ItemViewType) *ViewHolder {
	if p == nil {
		return nil
	}
	items := p.byType[viewType]
	if len(items) == 0 {
		return nil
	}
	holder := items[len(items)-1]
	p.byType[viewType] = items[:len(items)-1]
	p.stats.Pooled--
	p.stats.Reused++
	return holder
}

func (p *recyclePool) Release(holder *ViewHolder) {
	if p == nil || holder == nil || holder.View == nil {
		return
	}
	items := p.byType[holder.ViewType]
	if len(items) >= p.maxPerType {
		holder.View = nil
		return
	}
	p.byType[holder.ViewType] = append(items, holder)
	p.stats.Pooled++
}

func (p *recyclePool) Clear() {
	if p == nil {
		return
	}
	clear(p.byType)
	p.stats.Pooled = 0
}

func (p *recyclePool) Stats() RecyclePoolStats {
	if p == nil {
		return RecyclePoolStats{}
	}
	return p.stats
}
