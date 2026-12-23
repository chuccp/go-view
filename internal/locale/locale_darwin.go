//go:build darwin

package locale

import (
	"github.com/ebitengine/purego/cstrings"
	"github.com/ebitengine/purego/objc"
)

// platformLocale reads NSLocale.currentLocale.localeIdentifier. The cstrings
// package loads Foundation during init, so NSLocale is available here.
func platformLocale() string {
	class := objc.GetClass("NSLocale")
	if class == 0 {
		return ""
	}
	current := objc.ID(class).Send(objc.RegisterName("currentLocale"))
	if current == 0 {
		return ""
	}
	identifier := current.Send(objc.RegisterName("localeIdentifier"))
	return cstrings.NSStringToString(identifier)
}
