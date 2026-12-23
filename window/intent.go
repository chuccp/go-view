package window

// Intent describes which Window to open and carries Extras. A Factory is the
// primary target; Target selects a Window registered by name and is used as a
// fallback when Factory is nil.
type Intent struct {
	Factory func() Window
	Target  string
	Extras  *Bundle
}

// NewIntent creates an Intent with a Window factory.
func NewIntent(factory func() Window) *Intent {
	return &Intent{Factory: factory}
}

// NewTargetIntent creates an Intent that targets a registered Window name.
func NewTargetIntent(target string) *Intent {
	return &Intent{Target: target}
}

// NewIntentFor is an alias for NewTargetIntent.
func NewIntentFor(target string) *Intent {
	return NewTargetIntent(target)
}

func (i *Intent) bundle() *Bundle {
	if i == nil {
		return nil
	}
	if i.Extras == nil {
		i.Extras = NewBundle()
	}
	return i.Extras
}

// PutString stores a string extra.
func (i *Intent) PutString(key, value string) *Intent {
	i.bundle().PutString(key, value)
	return i
}

// GetString returns a string extra.
func (i *Intent) GetString(key string) (string, bool) {
	if i == nil || i.Extras == nil {
		return "", false
	}
	return i.Extras.GetString(key)
}

// String is an alias for GetString.
func (i *Intent) String(key string) (string, bool) { return i.GetString(key) }

// PutInt stores an int extra.
func (i *Intent) PutInt(key string, value int) *Intent {
	i.bundle().PutInt(key, value)
	return i
}

// GetInt returns an int extra.
func (i *Intent) GetInt(key string) (int, bool) {
	if i == nil || i.Extras == nil {
		return 0, false
	}
	return i.Extras.GetInt(key)
}

// PutBool stores a bool extra.
func (i *Intent) PutBool(key string, value bool) *Intent {
	i.bundle().PutBool(key, value)
	return i
}

// GetBool returns a bool extra.
func (i *Intent) GetBool(key string) (bool, bool) {
	if i == nil || i.Extras == nil {
		return false, false
	}
	return i.Extras.GetBool(key)
}

// PutFloat stores a float32 extra.
func (i *Intent) PutFloat(key string, value float32) *Intent {
	i.bundle().PutFloat(key, value)
	return i
}

// GetFloat returns a float32 extra.
func (i *Intent) GetFloat(key string) (float32, bool) {
	if i == nil || i.Extras == nil {
		return 0, false
	}
	return i.Extras.GetFloat(key)
}

// PutBytes stores a byte slice extra.
func (i *Intent) PutBytes(key string, value []byte) *Intent {
	i.bundle().PutBytes(key, value)
	return i
}

// GetBytes returns a byte slice extra.
func (i *Intent) GetBytes(key string) ([]byte, bool) {
	if i == nil || i.Extras == nil {
		return nil, false
	}
	return i.Extras.GetBytes(key)
}

// PutBundle stores a nested Bundle extra.
func (i *Intent) PutBundle(key string, value *Bundle) *Intent {
	i.bundle().PutBundle(key, value)
	return i
}

// GetBundle returns a nested Bundle extra.
func (i *Intent) GetBundle(key string) (*Bundle, bool) {
	if i == nil || i.Extras == nil {
		return nil, false
	}
	return i.Extras.GetBundle(key)
}
