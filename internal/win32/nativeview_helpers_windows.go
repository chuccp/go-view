//go:build windows && (amd64 || arm64)

package win32

import (
	"html"
	"maps"
	"net/url"
	"path/filepath"
	"strings"
)

func cloneWebView2Props(props map[string]any) map[string]any {
	clone := maps.Clone(props)
	if clone == nil {
		clone = make(map[string]any)
	}
	return clone
}

func webView2HTMLWithBase(markup, base string) string {
	if base == "" {
		return markup
	}
	href := base
	if !strings.Contains(href, "://") {
		if absolute, err := filepath.Abs(href); err == nil {
			href = webView2FileURL(absolute)
		}
	}
	if !strings.HasSuffix(href, "/") {
		href += "/"
	}
	tag := `<base href="` + html.EscapeString(href) + `">`
	lower := strings.ToLower(markup)
	if head := strings.Index(lower, "<head"); head >= 0 {
		if end := strings.Index(lower[head:], ">"); end >= 0 {
			at := head + end + 1
			return markup[:at] + tag + markup[at:]
		}
	}
	return tag + markup
}

func webView2FileURL(path string) string {
	path = filepath.ToSlash(path)
	if volume := filepath.VolumeName(path); volume != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}
