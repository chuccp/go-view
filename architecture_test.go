package goview

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInternalDeviceDoesNotImportPublicDevice(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "internal", "device")
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), `"github.com/chuccp/go-view/device"`) {
			t.Errorf("%s imports public device; probes must return raw readings", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPlatformCodeStaysInInternal(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "internal", "platform")); err == nil {
		t.Fatal("internal/platform must not exist; use internal/system and direct internal backends")
	}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "vendor") {
				return filepath.SkipDir
			}
			if path != root && name == "internal" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		base := filepath.Base(relative)
		for _, suffix := range []string{"_darwin.go", "_windows.go", "_linux.go", "_unix.go"} {
			if strings.HasSuffix(base, suffix) {
				t.Errorf("%s uses a platform-specific suffix outside internal", relative)
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		if strings.Contains(text, "//go:build") {
			t.Errorf("%s contains a build constraint outside internal", relative)
		}
		if strings.Contains(text, "github.com/ebitengine/purego") {
			t.Errorf("%s directly imports purego outside internal", relative)
		}
		if strings.Contains(text, "github.com/chuccp/go-view/internal/platform") {
			t.Errorf("%s imports the removed internal/platform package", relative)
		}
		if strings.Contains(text, "runtime.GOOS ==") ||
			strings.Contains(text, "runtime.GOOS !=") ||
			strings.Contains(text, "runtime.GOARCH ==") ||
			strings.Contains(text, "runtime.GOARCH !=") {
			t.Errorf("%s branches on runtime.GOOS/GOARCH outside internal", relative)
		}
		for _, backend := range []string{"internal/cocoa", "internal/win32", "internal/x11"} {
			if strings.Contains(text, "github.com/chuccp/go-view/"+backend) {
				t.Errorf("%s imports platform backend %s outside internal", relative, backend)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
