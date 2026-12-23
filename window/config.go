package window

// Configuration describes the environment of one Window. Density depends on
// the monitor the window is on, so two windows can have different values.
type Configuration struct {
	Dark    bool
	Density float32 // 1.0 = 96 DPI
	Width   int     // client width in DIPs
	Height  int     // client height in DIPs
	Locale  string
}
