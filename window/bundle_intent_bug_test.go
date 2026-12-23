package window

import "testing"

func TestBundleBytesAreDefensivelyCopied(t *testing.T) {
	bundle := NewBundle()
	source := []byte{1, 2, 3}
	bundle.PutBytes("data", source)
	source[0] = 9
	if got, ok := bundle.GetBytes("data"); !ok || got[0] != 1 {
		t.Fatalf("stored bytes = %v, %v", got, ok)
	}
	got, _ := bundle.GetBytes("data")
	got[1] = 9
	stored, _ := bundle.GetBytes("data")
	if stored[1] != 2 {
		t.Fatalf("GetBytes exposed internal storage: %v", stored)
	}
}

func TestBundleTypeMismatchDoesNotPanic(t *testing.T) {
	bundle := NewBundle()
	bundle.PutString("value", "text")
	if got, ok := bundle.GetInt("value"); ok || got != 0 {
		t.Fatalf("mismatched int = %d, %v", got, ok)
	}
	if got, ok := bundle.GetBundle("value"); ok || got != nil {
		t.Fatalf("mismatched bundle = %v, %v", got, ok)
	}
	bundle.Remove("value")
	if bundle.Contains("value") || bundle.Len() != 0 {
		t.Fatalf("bundle after remove = len %d", bundle.Len())
	}
}

func TestNilIntentSettersAreSafe(t *testing.T) {
	var intent *Intent
	intent.PutString("key", "value")
	intent.PutInt("key", 1)
	intent.PutBytes("key", []byte{1})
}
