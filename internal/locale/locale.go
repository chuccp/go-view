// Package locale centralizes BCP 47 parsing at framework boundaries.
package locale

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/text/language"
)

// Canonical validates a strict BCP 47 tag and returns its canonical form.
// Underscores and POSIX modifiers are rejected; NormalizeSystem should be used
// only at an operating-system boundary.
func Canonical(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("empty language tag")
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '-' {
			continue
		}
		return "", fmt.Errorf("language tag %q must contain only ASCII letters, digits and hyphens", value)
	}
	tag, err := language.Parse(value)
	if err != nil {
		return "", err
	}
	return tag.String(), nil
}

// NormalizeSystem converts POSIX and legacy operating-system locale values to
// canonical BCP 47. It is intentionally separate from Canonical so user-facing
// APIs do not accept underscore-form tags.
func NormalizeSystem(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if index := strings.IndexByte(value, '.'); index >= 0 {
		value = value[:index]
	}
	if index := strings.IndexByte(value, '@'); index >= 0 {
		value = value[:index]
	}
	value = strings.ReplaceAll(value, "_", "-")
	tag, err := language.Parse(value)
	if err != nil {
		return ""
	}
	return tag.String()
}

// Base returns the canonical primary language subtag.
func Base(value string) (string, bool) {
	canonical, err := Canonical(value)
	if err != nil {
		return "", false
	}
	base, _ := language.MustParse(canonical).Base()
	return base.String(), true
}

// Script returns the likely or explicit script subtag.
func Script(value string) (string, bool) {
	canonical, err := Canonical(value)
	if err != nil {
		return "", false
	}
	script, confidence := language.MustParse(canonical).Script()
	if confidence == language.No {
		return "", false
	}
	return script.String(), true
}
