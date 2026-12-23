package view

type textMeasureKey struct {
	text  string
	paint Paint
}

// TextMeasureCacheStats reports retained text measurement entries.
type TextMeasureCacheStats struct {
	Entries int
	Hits    uint64
	Misses  uint64
}

type textMeasureCache struct {
	entries map[textMeasureKey]Size
	max     int
	hits    uint64
	misses  uint64
}

func newTextMeasureCache(maxEntries int) *textMeasureCache {
	if maxEntries <= 0 {
		maxEntries = 4096
	}
	return &textMeasureCache{
		entries: make(map[textMeasureKey]Size),
		max:     maxEntries,
	}
}

func (c *textMeasureCache) measure(canvas Canvas, text string, paint Paint) Size {
	if canvas == nil {
		return Size{}
	}
	key := textMeasureKey{text: text, paint: paint}
	if cached, ok := c.entries[key]; ok {
		c.hits++
		return cached
	}
	c.misses++
	if len(c.entries) >= c.max {
		clear(c.entries)
	}
	size := canvas.MeasureText(text, paint)
	c.entries[key] = size
	return size
}

func (c *textMeasureCache) stats() TextMeasureCacheStats {
	if c == nil {
		return TextMeasureCacheStats{}
	}
	return TextMeasureCacheStats{
		Entries: len(c.entries),
		Hits:    c.hits,
		Misses:  c.misses,
	}
}

type cachedMeasureCanvas struct {
	Canvas
	cache *textMeasureCache
}

func (c *cachedMeasureCanvas) MeasureText(text string, paint Paint) Size {
	if c == nil || c.Canvas == nil {
		return Size{}
	}
	if c.cache == nil {
		return c.Canvas.MeasureText(text, paint)
	}
	return c.cache.measure(c.Canvas, text, paint)
}
