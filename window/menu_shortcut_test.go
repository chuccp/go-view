package window

import "testing"

func TestParseMenuShortcutNamedKeys(t *testing.T) {
	cases := []struct {
		value     string
		key       string
		ctrl      bool
		shift     bool
		alt       bool
		command   bool
		wantError bool
	}{
		{value: "Ctrl+Enter", key: "enter", ctrl: true},
		{value: "CmdOrCtrl+Shift+Enter", key: "enter", ctrl: true, shift: true},
		{value: "CmdOrCtrl+,", key: ",", ctrl: true},
		{value: "F5", key: "f5"},
		{value: "Alt+Left", key: "left", alt: true},
		{value: "Ctrl+PageDown", key: "pagedown", ctrl: true},
		{value: "Cmd+Q", key: "q", command: true},
		{value: "Hyper+X", wantError: true},
		{value: "Ctrl+NotAKey", wantError: true},
	}
	for _, test := range cases {
		shortcut, err := parseMenuShortcut(test.value)
		if test.wantError {
			if err == nil {
				t.Errorf("%q: expected error", test.value)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", test.value, err)
			continue
		}
		if shortcut.Key != test.key || shortcut.Ctrl != test.ctrl ||
			shortcut.Shift != test.shift || shortcut.Alt != test.alt ||
			shortcut.Command != test.command {
			t.Errorf("%q = %+v", test.value, shortcut)
		}
	}
}
