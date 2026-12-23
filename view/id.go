package view

import "sync/atomic"

// NoID means a view has no explicit identity.
const NoID = 0

var generatedID atomic.Int64

// ID maps a stable name to a stable, non-zero int. XML id="save" and
// view.ID("save") use the same mapping, so state restoration and FindViewById
// work for XML and Go-created views alike.
func ID(name string) int {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	for i := 0; i < len(name); i++ {
		h ^= uint64(name[i])
		h *= prime64
	}
	h &= 1<<63 - 1
	if h == 0 {
		return 1
	}
	return int(h)
}

// GenerateViewID returns a process-unique non-zero id for views that need an
// identity but do not have a name.
func GenerateViewID() int {
	for {
		id := int(generatedID.Add(1))
		if id != NoID {
			return id
		}
	}
}
