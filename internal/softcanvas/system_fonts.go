package softcanvas

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

type systemFontEntry struct {
	regular    *opentype.Font
	bold       *opentype.Font
	italic     *opentype.Font
	boldItalic *opentype.Font
}

var systemFontRegistry struct {
	sync.Once
	families map[string]systemFontEntry
}

func lookupSystemFont(family string, bold, italic bool) *opentype.Font {
	family = normalizeFontFamilyName(family)
	if family == "" {
		return nil
	}
	systemFontRegistry.Do(scanSystemFonts)
	entry, ok := systemFontRegistry.families[family]
	if !ok {
		return nil
	}
	switch {
	case bold && italic:
		if entry.boldItalic != nil {
			return entry.boldItalic
		}
	case bold:
		if entry.bold != nil {
			return entry.bold
		}
	case italic:
		if entry.italic != nil {
			return entry.italic
		}
	}
	if entry.regular != nil {
		return entry.regular
	}
	if entry.bold != nil {
		return entry.bold
	}
	if entry.italic != nil {
		return entry.italic
	}
	return entry.boldItalic
}

func normalizeFontFamilyName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	replacer := strings.NewReplacer(" ", "", "-", "", "_", "")
	return replacer.Replace(name)
}

func scanSystemFonts() {
	systemFontRegistry.families = make(map[string]systemFontEntry)
	for _, directory := range systemFontDirectories() {
		_ = filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				if entry != nil && entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if entry.IsDir() {
				return nil
			}
			extension := strings.ToLower(filepath.Ext(entry.Name()))
			if extension != ".ttf" && extension != ".otf" && extension != ".ttc" {
				return nil
			}
			info, infoErr := entry.Info()
			if infoErr != nil || info.Size() > 64<<20 {
				return nil
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil
			}
			if extension == ".ttc" {
				collection, parseErr := opentype.ParseCollection(data)
				if parseErr != nil {
					return nil
				}
				for index := 0; index < collection.NumFonts(); index++ {
					parsed, fontErr := collection.Font(index)
					if fontErr == nil {
						registerSystemFont(parsed)
					}
				}
				return nil
			}
			parsed, parseErr := opentype.Parse(data)
			if parseErr == nil {
				registerSystemFont(parsed)
			}
			return nil
		})
	}
}

func registerSystemFont(parsed *opentype.Font) {
	var buffer sfnt.Buffer
	family, err := parsed.Name(&buffer, sfnt.NameIDFamily)
	if err != nil || strings.TrimSpace(family) == "" {
		return
	}
	subfamily, _ := parsed.Name(&buffer, sfnt.NameIDSubfamily)
	style := strings.ToLower(subfamily)
	bold := strings.Contains(style, "bold") || strings.Contains(style, "black") ||
		strings.Contains(style, "heavy") || strings.Contains(style, "semibold")
	italic := strings.Contains(style, "italic") || strings.Contains(style, "oblique")
	key := normalizeFontFamilyName(family)
	entry := systemFontRegistry.families[key]
	switch {
	case bold && italic:
		if entry.boldItalic == nil {
			entry.boldItalic = parsed
		}
	case bold:
		if entry.bold == nil {
			entry.bold = parsed
		}
	case italic:
		if entry.italic == nil {
			entry.italic = parsed
		}
	default:
		if entry.regular == nil {
			entry.regular = parsed
		}
	}
	systemFontRegistry.families[key] = entry
}

func systemFontDirectories() []string {
	var directories []string
	switch runtime.GOOS {
	case "windows":
		if root := os.Getenv("WINDIR"); root != "" {
			directories = append(directories, filepath.Join(root, "Fonts"))
		}
		if root := os.Getenv("LOCALAPPDATA"); root != "" {
			directories = append(directories, filepath.Join(root, "Microsoft", "Windows", "Fonts"))
		}
	default:
		directories = append(directories, "/usr/share/fonts", "/usr/local/share/fonts")
		if home, err := os.UserHomeDir(); err == nil {
			directories = append(
				directories,
				filepath.Join(home, ".local", "share", "fonts"),
				filepath.Join(home, ".fonts"),
			)
		}
	}
	seen := make(map[string]bool, len(directories))
	result := make([]string, 0, len(directories))
	for _, directory := range directories {
		directory = filepath.Clean(directory)
		if directory != "." && !seen[directory] {
			seen[directory] = true
			result = append(result, directory)
		}
	}
	return result
}
