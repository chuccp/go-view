//go:build windows

package win32

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func touchWebView2File(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func webView2RuntimeDir(t *testing.T, version string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), version)
	touchWebView2File(t, filepath.Join(dir, webView2BrowserExe))
	touchWebView2File(t, filepath.Join(dir, webView2ClientDir, webView2ArchDir(), webView2ClientDLL))
	return dir
}

func TestWebView2ClientDLLPath(t *testing.T) {
	runtime := webView2RuntimeDir(t, "158.0.4370.33")
	want := filepath.Join(runtime, webView2ClientDir, webView2ArchDir(), webView2ClientDLL)
	if got := webView2ClientDLLPath(runtime); got != want {
		t.Fatalf("client dll = %q, want %q", got, want)
	}

	libraryOnly := t.TempDir()
	touchWebView2File(t, filepath.Join(libraryOnly, webView2ClientDir, webView2ArchDir(), webView2ClientDLL))
	if got := webView2ClientDLLPath(libraryOnly); got != "" {
		t.Fatalf("library-only client dll = %q, want none", got)
	}

	browserOnly := t.TempDir()
	touchWebView2File(t, filepath.Join(browserOnly, webView2BrowserExe))
	if got := webView2ClientDLLPath(browserOnly); got != "" {
		t.Fatalf("browser-only client dll = %q, want none", got)
	}

	otherArch := t.TempDir()
	touchWebView2File(t, filepath.Join(otherArch, webView2BrowserExe))
	touchWebView2File(t, filepath.Join(otherArch, webView2ClientDir, "other", webView2ClientDLL))
	if got := webView2ClientDLLPath(otherArch); got != "" {
		t.Fatalf("other-arch client dll = %q, want none", got)
	}
}

func TestWebView2RuntimeFromRegistry(t *testing.T) {
	oldStable := webView2RuntimeDir(t, "157.0.1.1")
	newStable := webView2RuntimeDir(t, "158.0.4370.33")
	beta := webView2RuntimeDir(t, "159.0.1.1")
	gone := filepath.Join(t.TempDir(), "158.0.4370.33")

	stableKey := `SOFTWARE\Microsoft\EdgeUpdate\ClientState\` + webView2Channels[0]
	betaKey := `SOFTWARE\Microsoft\EdgeUpdate\ClientState\` + webView2Channels[1]
	registry := func(values map[bool]map[string]string) func(bool, string, string) string {
		return func(machine bool, path, name string) string {
			if name != webView2ClientDir {
				return ""
			}
			return values[machine][path]
		}
	}

	for _, tc := range []struct {
		name   string
		values map[bool]map[string]string
		dir    string
		err    string
	}{
		{name: "missing", err: "not installed"},
		{
			name:   "machine stable",
			values: map[bool]map[string]string{true: {stableKey: newStable}},
			dir:    newStable,
		},
		{
			name: "newest of a channel",
			values: map[bool]map[string]string{
				true:  {stableKey: oldStable},
				false: {stableKey: newStable},
			},
			dir: newStable,
		},
		{
			name:   "stable before beta",
			values: map[bool]map[string]string{true: {stableKey: oldStable, betaKey: beta}},
			dir:    oldStable,
		},
		{
			name:   "stale",
			values: map[bool]map[string]string{true: {stableKey: gone}},
			err:    gone,
		},
		{
			name: "stale stable, beta installed",
			values: map[bool]map[string]string{
				true: {stableKey: gone, betaKey: beta},
			},
			dir: beta,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, fixed, err := webView2RuntimeFromRegistry(registry(tc.values))
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("runtime = %q, %v; want error containing %q", dir, err, tc.err)
				}
				return
			}
			if err != nil || dir != tc.dir || fixed {
				t.Fatalf("runtime = %q, fixed=%v, err=%v; want %q", dir, fixed, err, tc.dir)
			}
		})
	}
}
