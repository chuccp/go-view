package window

import "github.com/chuccp/go-view/view"

var (
	_ view.StateWriter = (*Bundle)(nil)
	_ view.StateReader = (*Bundle)(nil)
)

// Bundle is a small typed key/value bag for Window creation arguments and
// saved state. It intentionally stores only simple values (strings, numbers,
// booleans, []byte and nested Bundles); do not put View or Window pointers in
// it. Keys beginning with "go-view." are reserved for framework view state.
type Bundle struct {
	values map[string]any
}

// NewBundle returns an empty Bundle.
func NewBundle() *Bundle {
	return &Bundle{values: make(map[string]any)}
}

func (b *Bundle) put(key string, value any) {
	if b == nil {
		return
	}
	if b.values == nil {
		b.values = make(map[string]any)
	}
	b.values[key] = value
}

func (b *Bundle) lookup(key string) (any, bool) {
	if b == nil || b.values == nil {
		return nil, false
	}
	v, ok := b.values[key]
	return v, ok
}

// PutString stores a string.
func (b *Bundle) PutString(key, value string) { b.put(key, value) }

// GetString returns a string and whether it exists.
func (b *Bundle) GetString(key string) (string, bool) {
	v, ok := b.lookup(key)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// PutInt stores an int.
func (b *Bundle) PutInt(key string, value int) { b.put(key, value) }

// GetInt returns an int and whether it exists.
func (b *Bundle) GetInt(key string) (int, bool) {
	v, ok := b.lookup(key)
	if !ok {
		return 0, false
	}
	n, ok := v.(int)
	return n, ok
}

// PutBool stores a bool.
func (b *Bundle) PutBool(key string, value bool) { b.put(key, value) }

// GetBool returns a bool and whether it exists.
func (b *Bundle) GetBool(key string) (bool, bool) {
	v, ok := b.lookup(key)
	if !ok {
		return false, false
	}
	out, ok := v.(bool)
	return out, ok
}

// PutFloat stores a float32.
func (b *Bundle) PutFloat(key string, value float32) { b.put(key, value) }

// GetFloat returns a float32 and whether it exists.
func (b *Bundle) GetFloat(key string) (float32, bool) {
	v, ok := b.lookup(key)
	if !ok {
		return 0, false
	}
	f, ok := v.(float32)
	return f, ok
}

// PutBytes stores a copy of value.
func (b *Bundle) PutBytes(key string, value []byte) {
	if value == nil {
		b.put(key, []byte(nil))
		return
	}
	cp := make([]byte, len(value))
	copy(cp, value)
	b.put(key, cp)
}

// GetBytes returns a copy of the stored bytes.
func (b *Bundle) GetBytes(key string) ([]byte, bool) {
	v, ok := b.lookup(key)
	if !ok {
		return nil, false
	}
	data, ok := v.([]byte)
	if !ok || data == nil {
		return data, ok
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	return cp, true
}

// PutBundle stores a nested Bundle.
func (b *Bundle) PutBundle(key string, value *Bundle) { b.put(key, value) }

// GetBundle returns a nested Bundle and whether it exists.
func (b *Bundle) GetBundle(key string) (*Bundle, bool) {
	v, ok := b.lookup(key)
	if !ok {
		return nil, false
	}
	nested, ok := v.(*Bundle)
	return nested, ok
}

// Contains reports whether key exists.
func (b *Bundle) Contains(key string) bool {
	if b == nil {
		return false
	}
	_, ok := b.values[key]
	return ok
}

// Remove deletes key.
func (b *Bundle) Remove(key string) {
	if b != nil && b.values != nil {
		delete(b.values, key)
	}
}

// Len returns the number of entries.
func (b *Bundle) Len() int {
	if b == nil {
		return 0
	}
	return len(b.values)
}
