//go:build !windows && !darwin

package locale

func platformLocale() string { return "" }
