package util

import "slices"

import "strings"

// IsBlank reports whether value is empty or contains only whitespace.
func IsBlank(value string) bool {
	return strings.TrimSpace(value) == ""
}

// IsNotBlank reports whether value has non-whitespace content.
func IsNotBlank(value string) bool {
	return !IsBlank(value)
}

// Contains reports whether values contains target.
func Contains(values []string, target string) bool {
	return slices.Contains(values, target)
}

// HasControl reports whether value contains an ASCII control character.
func HasControl(value string) bool {
	return strings.IndexFunc(value, func(r rune) bool { return r < 0x20 }) >= 0
}
