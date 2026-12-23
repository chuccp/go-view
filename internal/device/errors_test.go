package device

import (
	"errors"
	"testing"

	internalsystem "github.com/chuccp/go-view/internal/system"
)

func TestUnsupportedErrorMatchesAdapterSentinel(t *testing.T) {
	err := unsupportedError("device: media device enumeration is not implemented")
	if !errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatal("unsupportedError does not match ErrAdapterUnsupported")
	}
	if errors.Is(err, errors.New("other")) {
		t.Fatal("unsupportedError matched an unrelated error")
	}
	if err.Error() != "device: media device enumeration is not implemented" {
		t.Fatalf("message = %q", err.Error())
	}
}
