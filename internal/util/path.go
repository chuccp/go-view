package util

import (
	"errors"
	"path/filepath"
	"strings"
)

// CleanAbsolutePath validates a user-supplied path and returns its cleaned
// absolute form.
func CleanAbsolutePath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if IsBlank(path) || HasControl(path) {
		return "", errors.New("goview: invalid path")
	}
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		return "", errors.New("goview: path must be absolute")
	}
	return path, nil
}
