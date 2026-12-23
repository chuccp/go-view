package locale

import "os"

// System returns the host's preferred UI locale as canonical BCP 47, or "" when
// unknown. It applies platform detection first, then POSIX environment
// variables.
func System() string {
	if value := NormalizeSystem(platformLocale()); value != "" {
		return value
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := NormalizeSystem(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}
