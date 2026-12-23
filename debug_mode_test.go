package goview

import "testing"

func TestNewFreezesDebugModeOption(t *testing.T) {
	if ui := New(WithDebugMode(true)); ui == nil || !ui.debugMode {
		t.Fatal("WithDebugMode(true) was not applied by New")
	}
	if ui := New(); ui == nil || ui.debugMode {
		t.Fatal("debug mode must be disabled by default")
	}
}
