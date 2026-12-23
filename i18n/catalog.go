// Package i18n loads JSON message catalogs, chooses the best language for the
// host, and formats messages with {name} placeholders and ICU plural choices.
//
// Catalogs are flat JSON objects whose keys are message IDs. Keys starting
// with @ carry metadata (for example @key.placeholders) and are ignored. A
// file may declare its language with "@@locale"; otherwise the file name
// without .json is the tag. Every source and catalog tag must be well-formed
// BCP 47 using ASCII letters, digits and hyphens.
package i18n

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/chuccp/go-view/internal/locale"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

func effectiveLocale(chosen string) string {
	if strings.TrimSpace(chosen) != "" {
		return chosen
	}
	return locale.System()
}

// Catalog holds messages by language tag. It is read-only after loading.
type Catalog struct {
	fsys    fs.FS
	source  string
	order   []string
	byKey   map[string]map[string]string
	matcher language.Matcher
}

// NewCatalog loads every *.json file from the root of fsys. source is the
// language the application is written in and the final fallback. Both source
// and catalog tags must be well-formed BCP 47; tags are stored canonically.
func NewCatalog(fsys fs.FS, source string) (*Catalog, error) {
	if fsys == nil {
		return nil, errors.New("i18n: nil fs.FS")
	}
	rawSource := strings.TrimSpace(source)
	if rawSource == "" {
		return nil, errors.New("i18n: source language is required")
	}
	source, err := canonicalLanguageTag(rawSource)
	if err != nil {
		return nil, fmt.Errorf("i18n: invalid source language %q: %w", rawSource, err)
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("i18n: read catalog: %w", err)
	}
	catalog := &Catalog{
		fsys:   fsys,
		source: source,
		byKey:  make(map[string]map[string]string),
	}
	seen := make(map[string]bool)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		data, err := fs.ReadFile(fsys, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("i18n: %s: %w", entry.Name(), err)
		}
		messages, tag, err := decodeCatalog(data)
		if err != nil {
			return nil, fmt.Errorf("i18n: %s: %w", entry.Name(), err)
		}
		if tag == "" {
			tag = strings.TrimSuffix(path.Base(entry.Name()), path.Ext(entry.Name()))
		}
		canonical, err := canonicalLanguageTag(tag)
		if err != nil {
			return nil, fmt.Errorf("i18n: %s: invalid language tag %q: %w", entry.Name(), tag, err)
		}
		tag = canonical
		if seen[tag] {
			return nil, fmt.Errorf("i18n: duplicate language %q", tag)
		}
		seen[tag] = true
		catalog.order = append(catalog.order, tag)
		catalog.byKey[tag] = messages
	}
	if len(catalog.byKey) == 0 {
		return nil, errors.New("i18n: no catalog files")
	}
	if _, ok := catalog.byKey[source]; !ok {
		return nil, fmt.Errorf("i18n: source language %q not found", source)
	}
	slices.SortStableFunc(catalog.order, func(a, b string) int {
		switch {
		case a == source:
			return -1
		case b == source:
			return 1
		default:
			return strings.Compare(a, b)
		}
	})
	catalog.buildMatcher()
	return catalog, nil
}

func (c *Catalog) buildMatcher() {
	if c == nil {
		return
	}
	tags := make([]language.Tag, 0, len(c.order))
	for _, value := range c.order {
		tag, err := language.Parse(value)
		if err != nil {
			continue
		}
		tags = append(tags, tag)
	}
	if len(tags) == 0 {
		c.matcher = nil
		return
	}
	c.matcher = language.NewMatcher(tags)
}

func canonicalLanguageTag(value string) (string, error) {
	return locale.Canonical(value)
}

func decodeCatalog(data []byte) (map[string]string, string, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, "", err
	}
	messages := make(map[string]string, len(raw))
	tag := ""
	for key, value := range raw {
		if key == "@@locale" {
			if err := json.Unmarshal(value, &tag); err != nil {
				return nil, "", fmt.Errorf("@@locale: %w", err)
			}
			continue
		}
		if strings.HasPrefix(key, "@") {
			continue
		}
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return nil, "", fmt.Errorf("%s: expected a string message", key)
		}
		messages[key] = text
	}
	return messages, tag, nil
}

// Source returns the source language tag.
func (c *Catalog) Source() string {
	if c == nil {
		return ""
	}
	return c.source
}

// Languages returns the loaded tags with the source language first.
func (c *Catalog) Languages() []string {
	if c == nil {
		return nil
	}
	return append([]string(nil), c.order...)
}

// LocaleFor resolves a well-formed BCP 47 tag to the closest loaded language.
// Invalid tags and unmatched valid tags fall back to the source language.
func (c *Catalog) LocaleFor(tag string) string {
	if c == nil {
		return ""
	}
	if matched, ok := c.match(tag); ok {
		return matched
	}
	return c.source
}

func (c *Catalog) match(tag string) (string, bool) {
	canonical, err := canonicalLanguageTag(tag)
	if err != nil || c.matcher == nil {
		return "", false
	}
	parsed, err := language.Parse(canonical)
	if err != nil {
		return "", false
	}
	_, index, confidence := c.matcher.Match(parsed)
	if confidence == language.No || index < 0 || index >= len(c.order) {
		return "", false
	}
	return c.order[index], true
}

// Format says key in locale, filling {name} placeholders and plural choices
// from args. Missing messages fall back to the source language, then to key.
func (c *Catalog) Format(locale, key string, args map[string]any) string {
	if c == nil {
		return key
	}
	resolved := c.LocaleFor(locale)
	message, ok := c.byKey[resolved][key]
	if !ok {
		message, ok = c.byKey[c.source][key]
	}
	if !ok {
		return key
	}
	return formatMessage(message, args)
}

// --- global current language ---------------------------------------------

var global struct {
	mu        sync.Mutex
	catalog   *Catalog
	chosen    string
	listeners []func(string)
}

// Register installs the default catalog used by Locale, T and Format.
func Register(c *Catalog) {
	global.mu.Lock()
	global.catalog = c
	global.mu.Unlock()
}

// Catalog returns the registered catalog.
func DefaultCatalog() *Catalog {
	global.mu.Lock()
	defer global.mu.Unlock()
	return global.catalog
}

// SetLocale chooses the application language. An empty tag follows the
// system language. Listeners run synchronously on the caller's goroutine.
func SetLocale(tag string) {
	tag = strings.TrimSpace(tag)
	if tag != "" {
		canonical, err := canonicalLanguageTag(tag)
		if err != nil {
			return
		}
		tag = canonical
	}
	global.mu.Lock()
	previous := global.chosen
	global.chosen = tag
	catalog := global.catalog
	listeners := append([]func(string){}, global.listeners...)
	global.mu.Unlock()
	if previous == tag {
		return
	}
	effective := ""
	if catalog != nil {
		effective = catalog.LocaleFor(effectiveLocale(tag))
	}
	for _, listener := range listeners {
		if listener != nil {
			listener(effective)
		}
	}
}

// ChosenLocale returns the explicit choice, or "" when following the system.
func ChosenLocale() string {
	global.mu.Lock()
	defer global.mu.Unlock()
	return global.chosen
}

// Locale returns the effective language tag. With no explicit choice it uses
// the host language when the catalog knows it.
func Locale() string {
	global.mu.Lock()
	catalog := global.catalog
	chosen := global.chosen
	global.mu.Unlock()
	if catalog == nil {
		return chosen
	}
	return catalog.LocaleFor(effectiveLocale(chosen))
}

// Languages returns the registered catalog's languages.
func Languages() []string {
	if catalog := DefaultCatalog(); catalog != nil {
		return catalog.Languages()
	}
	return nil
}

// OnLocaleChanged installs a listener for SetLocale changes.
func OnLocaleChanged(fn func(string)) (cancel func()) {
	if fn == nil {
		return func() {}
	}
	global.mu.Lock()
	global.listeners = append(global.listeners, fn)
	index := len(global.listeners) - 1
	global.mu.Unlock()
	return func() {
		global.mu.Lock()
		defer global.mu.Unlock()
		if index < len(global.listeners) {
			global.listeners[index] = nil
		}
	}
}

// T formats key in the current language.
func T(key string, args ...any) string {
	return Format(Locale(), key, Args(args...))
}

// Format formats key in locale using the registered catalog.
func Format(locale, key string, args ...any) string {
	catalog := DefaultCatalog()
	if catalog == nil {
		return key
	}
	return catalog.Format(locale, key, Args(args...))
}

// Args builds a placeholder map from alternating key/value pairs. A single
// map argument is returned as-is.
func Args(values ...any) map[string]any {
	if len(values) == 0 {
		return nil
	}
	if len(values) == 1 {
		if args, ok := values[0].(map[string]any); ok {
			return args
		}
	}
	args := make(map[string]any, len(values)/2)
	for i := 0; i+1 < len(values); i += 2 {
		key, ok := values[i].(string)
		if !ok {
			continue
		}
		args[key] = values[i+1]
	}
	return args
}

// Autonym returns the language's name in that language.
func Autonym(tag string) string {
	canonical, err := canonicalLanguageTag(tag)
	if err != nil {
		return tag
	}
	parsed := language.MustParse(canonical)
	base, _ := parsed.Base()
	displayTag := language.Make(base.String())
	script, confidence := parsed.Script()
	switch base.String() {
	case "zh":
		if script.String() == "Hant" {
			displayTag = language.TraditionalChinese
		} else {
			displayTag = language.SimplifiedChinese
		}
	default:
		if confidence == language.Exact && script.String() != "" {
			displayTag = language.Make(base.String() + "-" + script.String())
		}
	}
	if name := display.Self.Name(displayTag); name != "" {
		return name
	}
	return canonical
}

// --- message formatting ---------------------------------------------------

func formatMessage(template string, args map[string]any) string {
	var out strings.Builder
	for i := 0; i < len(template); {
		if template[i] != '{' {
			out.WriteByte(template[i])
			i++
			continue
		}
		end, ok := matchBrace(template, i)
		if !ok {
			out.WriteByte(template[i])
			i++
			continue
		}
		out.WriteString(formatExpression(template[i+1:end], args))
		i = end + 1
	}
	return out.String()
}

func matchBrace(text string, start int) (int, bool) {
	depth := 0
	for i := start; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

func formatExpression(expression string, args map[string]any) string {
	parts := splitTopLevel(expression, ',')
	if len(parts) == 0 {
		return "{" + expression + "}"
	}
	name := strings.TrimSpace(parts[0])
	value, hasValue := args[name]
	if len(parts) == 1 {
		if hasValue {
			return fmt.Sprint(value)
		}
		return "{" + expression + "}"
	}
	switch strings.TrimSpace(parts[1]) {
	case "plural", "selectordinal":
		if !hasValue {
			return "{" + expression + "}"
		}
		options := parseOptions(strings.Join(parts[2:], ","))
		number, numeric := numericValue(value)
		if !numeric {
			return fmt.Sprint(value)
		}
		selector := "other"
		if number == float64(int64(number)) {
			if _, ok := options["="+strconv.FormatInt(int64(number), 10)]; ok {
				selector = "=" + strconv.FormatInt(int64(number), 10)
			}
		}
		if selector == "other" {
			if _, ok := options["one"]; number == 1 && ok {
				selector = "one"
			} else if _, ok := options["zero"]; number == 0 && ok {
				selector = "zero"
			}
		}
		choice, ok := options[selector]
		if !ok {
			choice = options["other"]
		}
		choice = strings.ReplaceAll(choice, "#", formatNumber(number))
		return formatMessage(choice, args)
	case "select":
		if !hasValue {
			return "{" + expression + "}"
		}
		options := parseOptions(strings.Join(parts[2:], ","))
		choice, ok := options[fmt.Sprint(value)]
		if !ok {
			choice = options["other"]
		}
		return formatMessage(choice, args)
	default:
		if hasValue {
			return fmt.Sprint(value)
		}
		return "{" + expression + "}"
	}
}

func splitTopLevel(text string, separator byte) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		case separator:
			if depth == 0 {
				parts = append(parts, text[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, text[start:])
	return parts
}

func parseOptions(text string) map[string]string {
	options := make(map[string]string)
	for i := 0; i < len(text); {
		for i < len(text) && (text[i] == ' ' || text[i] == '\t' || text[i] == ',') {
			i++
		}
		start := i
		for i < len(text) && text[i] != ' ' && text[i] != '\t' && text[i] != '{' {
			i++
		}
		selector := strings.TrimSpace(text[start:i])
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		if selector == "" || i >= len(text) || text[i] != '{' {
			break
		}
		end, ok := matchBrace(text, i)
		if !ok {
			break
		}
		options[selector] = text[i+1 : end]
		i = end + 1
	}
	return options
}

func numericValue(value any) (float64, bool) {
	switch v := value.(type) {
	case int:
		return float64(v), true
	case int8:
		return float64(v), true
	case int16:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint8:
		return float64(v), true
	case uint16:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint64:
		return float64(v), true
	case float32:
		return float64(v), true
	case float64:
		return v, true
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return number, err == nil
	default:
		return 0, false
	}
}

func formatNumber(value float64) string {
	if value == float64(int64(value)) {
		return strconv.FormatInt(int64(value), 10)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}
