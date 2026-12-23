package view

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// ResourceLocaleProvider reports the current BCP 47 language tag for locale
// qualified resource selection.
type ResourceLocaleProvider interface {
	ResourceLocale() string
}

func (r *Resources) loadResponsiveValues() error {
	entries, err := fs.ReadDir(r.fsys, ".")
	if err != nil {
		return fmt.Errorf("view: resources: read root: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "values-") ||
			entry.Name() == "values-night" {
			continue
		}
		qualifier, qualified, err := parseResourceQualifier(entry.Name(), "values")
		if err != nil {
			return err
		}
		if !qualified {
			continue
		}
		directory := entry.Name()
		variant, err := r.loadValueVariant(directory)
		if err != nil {
			return err
		}
		if len(variant.filters) != 0 {
			return fmt.Errorf(
				"view: resources: %s cannot define filter resources",
				directory,
			)
		}
		r.valueVariants = append(r.valueVariants, qualifiedValueVariant{
			qualifier: qualifier,
			resources: variant,
			source:    directory,
		})
	}
	sort.SliceStable(r.valueVariants, func(i, j int) bool {
		return resourceQualifierLess(
			r.valueVariants[i].qualifier,
			r.valueVariants[j].qualifier,
		)
	})
	return nil
}

func (r *Resources) loadResponsiveLayouts() error {
	entries, err := fs.ReadDir(r.fsys, ".")
	if err != nil {
		return fmt.Errorf("view: resources: read root: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "layout-") {
			continue
		}
		qualifier, qualified, err := parseResourceQualifier(entry.Name(), "layout")
		if err != nil {
			return err
		}
		if !qualified {
			continue
		}
		directory := entry.Name()
		files, err := xmlFiles(r.fsys, directory)
		if err != nil {
			return err
		}
		for _, path := range files {
			name := strings.TrimSuffix(pathBase(path), ".xml")
			if !validLayoutName(name) {
				return fmt.Errorf("view: resources: invalid layout name %q", name)
			}
			data, err := fs.ReadFile(r.fsys, path)
			if err != nil {
				return fmt.Errorf("view: resources: %s: %w", path, err)
			}
			node, err := parseXMLTree(data, path)
			if err != nil {
				return err
			}
			r.layoutVariants = append(r.layoutVariants, qualifiedLayoutVariant{
				qualifier: qualifier,
				name:      name,
				node:      node,
				source:    path,
			})
		}
	}
	sort.SliceStable(r.layoutVariants, func(i, j int) bool {
		left, right := r.layoutVariants[i], r.layoutVariants[j]
		if left.qualifier != right.qualifier {
			return resourceQualifierLess(left.qualifier, right.qualifier)
		}
		return left.source < right.source
	})
	return nil
}

func parseResourceQualifier(
	directory string,
	prefix string,
) (resourceQualifier, bool, error) {
	if directory == prefix {
		return resourceQualifier{}, false, nil
	}
	marker := prefix + "-"
	if !strings.HasPrefix(directory, marker) {
		return resourceQualifier{}, false, nil
	}
	tokens := strings.Split(strings.TrimPrefix(directory, marker), "-")
	var qualifier resourceQualifier
	qualified := false
	var localeParts []string
	for index := 0; index < len(tokens); index++ {
		token := tokens[index]
		lower := strings.ToLower(token)
		switch {
		case lower == "night":
			qualifier.dark = true
			qualified = true
		case strings.HasPrefix(lower, "w") && strings.HasSuffix(lower, "dp"):
			value, err := parseQualifierDimension(token[1 : len(token)-2])
			if err != nil || qualifier.minWidth != 0 {
				return resourceQualifier{}, false, fmt.Errorf(
					"view: resources: invalid width qualifier in %q",
					directory,
				)
			}
			qualifier.minWidth = value
			qualified = true
		case strings.HasPrefix(lower, "h") && strings.HasSuffix(lower, "dp"):
			value, err := parseQualifierDimension(token[1 : len(token)-2])
			if err != nil || qualifier.minHeight != 0 {
				return resourceQualifier{}, false, fmt.Errorf(
					"view: resources: invalid height qualifier in %q",
					directory,
				)
			}
			qualifier.minHeight = value
			qualified = true
		default:
			localeParts = append(localeParts, token)
			// Android region tokens are written as rCN and return to a locale
			// subtag in BCP 47 form.
			if len(token) == 3 && (token[0] == 'r' || token[0] == 'R') {
				if len(localeParts) > 1 {
					localeParts = localeParts[:len(localeParts)-1]
				}
				localeParts = append(localeParts, token[1:])
			}
		}
	}
	if len(localeParts) > 0 {
		locale := strings.Join(localeParts, "-")
		if validLocaleQualifier(locale) {
			qualifier.locale = locale
			qualified = true
		} else if qualified {
			return resourceQualifier{}, false, fmt.Errorf(
				"view: resources: unsupported qualifier %q",
				directory,
			)
		}
	}
	return qualifier, qualified, nil
}

func parseQualifierDimension(value string) (int, error) {
	number, err := strconv.Atoi(value)
	if err != nil || number <= 0 {
		return 0, errors.New("dimension must be positive")
	}
	return number, nil
}

func validLocaleQualifier(value string) bool {
	parts := strings.Split(value, "-")
	if len(parts) == 0 || len(parts) > 2 {
		return false
	}
	language := parts[0]
	if len(language) < 2 || len(language) > 3 {
		return false
	}
	for _, r := range language {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	if len(parts) == 2 {
		region := parts[1]
		if len(region) < 2 || len(region) > 3 {
			return false
		}
		for _, r := range region {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				return false
			}
		}
	}
	return true
}

func resourceQualifierLess(left, right resourceQualifier) bool {
	leftScore, rightScore := qualifierSpecificity(left), qualifierSpecificity(right)
	if leftScore != rightScore {
		return leftScore < rightScore
	}
	leftExtent := left.minWidth + left.minHeight
	rightExtent := right.minWidth + right.minHeight
	if leftExtent != rightExtent {
		return leftExtent < rightExtent
	}
	if left.minWidth != right.minWidth {
		return left.minWidth < right.minWidth
	}
	if left.locale != right.locale {
		return left.locale < right.locale
	}
	return !left.dark && right.dark
}

func qualifierSpecificity(qualifier resourceQualifier) int {
	score := 0
	if qualifier.minWidth > 0 {
		score++
	}
	if qualifier.minHeight > 0 {
		score++
	}
	if qualifier.dark {
		score++
	}
	if qualifier.locale != "" {
		score++
	}
	return score
}

func (q resourceQualifier) matches(
	width, height float32,
	locale string,
	dark bool,
) bool {
	if q.dark && !dark {
		return false
	}
	if q.minWidth > 0 && width < float32(q.minWidth) {
		return false
	}
	if q.minHeight > 0 && height < float32(q.minHeight) {
		return false
	}
	return q.locale == "" || localeMatches(locale, q.locale)
}

func localeMatches(actual, requested string) bool {
	actual = normalizeLocale(actual)
	requested = normalizeLocale(requested)
	return actual == requested ||
		strings.HasPrefix(actual, requested+"-")
}

func normalizeLocale(locale string) string {
	locale = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(locale), "_", "-"))
	parts := strings.Split(locale, "-")
	if len(parts) > 1 && len(parts[1]) == 3 && parts[1][0] == 'r' {
		parts[1] = parts[1][1:]
	}
	return strings.Join(parts, "-")
}

func (r *Resources) forConfiguration(ctx Context) (*Resources, error) {
	if r == nil || len(r.valueVariants) == 0 && len(r.layoutVariants) == 0 {
		return r, nil
	}
	width, height, locale, dark := configurationValues(ctx)

	configured := r.cloneForConfiguration(dark)
	for _, variant := range r.valueVariants {
		if !variant.qualifier.matches(width, height, locale, dark) {
			continue
		}
		configured.overlayValues(variant.resources)
	}
	for _, variant := range r.layoutVariants {
		if !variant.qualifier.matches(width, height, locale, dark) {
			continue
		}
		configured.layouts[variant.name] = variant.node
	}
	if err := configured.validateStyles(); err != nil {
		return nil, err
	}
	if err := configured.validateStyleReferences(false); err != nil {
		return nil, err
	}
	return configured, nil
}

// LayoutConfigurationKey returns a stable identity for the resource variants
// selected for one layout under ctx. Windows use it to rebuild content only
// when a resize, theme, or locale actually crosses a qualified-resource
// boundary.
func (r *Resources) LayoutConfigurationKey(
	ctx Context,
	name string,
) (string, error) {
	if r == nil {
		return "", errors.New("view: resources: nil Resources")
	}
	if !validLayoutName(name) {
		return "", fmt.Errorf("view: resources: invalid layout name %q", name)
	}
	if len(r.valueVariants) == 0 && len(r.layoutVariants) == 0 {
		root := r.layouts[name]
		if root == nil {
			return "", fmt.Errorf("view: resources: layout %q not found", name)
		}
		return root.source, nil
	}
	width, height, locale, dark := configurationValues(ctx)
	sources := make([]string, 0, len(r.valueVariants)+1)
	for _, variant := range r.valueVariants {
		if variant.qualifier.matches(width, height, locale, dark) {
			sources = append(sources, "values="+variant.source)
		}
	}
	root := r.layouts[name]
	layoutSource := ""
	if root != nil {
		layoutSource = root.source
	}
	for _, variant := range r.layoutVariants {
		if variant.name == name &&
			variant.qualifier.matches(width, height, locale, dark) {
			layoutSource = variant.source
		}
	}
	if layoutSource == "" {
		return "", fmt.Errorf("view: resources: layout %q not found", name)
	}
	sources = append(sources, "layout="+layoutSource)
	return strings.Join(sources, "\x00"), nil
}

func configurationValues(ctx Context) (
	width, height float32,
	locale string,
	dark bool,
) {
	if metrics, ok := ctx.(WindowSizeProvider); ok {
		width, height = metrics.WindowSize()
	}
	if provider, ok := ctx.(ResourceLocaleProvider); ok {
		locale = provider.ResourceLocale()
	}
	if ctx != nil && ctx.Theme() != nil {
		dark = ctx.Theme().Dark
	}
	return width, height, locale, dark
}

func (r *Resources) cloneForConfiguration(dark bool) *Resources {
	configured := *r
	configured.strings = cloneStringMap(r.strings)
	configured.colors = cloneColorMap(r.colors)
	configured.dimens = cloneFloatMap(r.dimens)
	configured.layouts = cloneLayoutMap(r.layouts)
	configured.styles = cloneStyleMap(r.styles)
	configured.attributes = cloneAttributeMap(r.attributes)
	configured.colorLists = cloneColorListMap(r.colorLists)
	if dark {
		overlayStringMap(configured.strings, r.nightStrings)
		overlayColorMap(configured.colors, r.nightColors)
		overlayFloatMap(configured.dimens, r.nightDimens)
		overlayStyleMap(configured.styles, r.nightStyles)
	}
	configured.nightStrings = nil
	configured.nightColors = nil
	configured.nightDimens = nil
	configured.nightStyles = nil
	configured.valueVariants = nil
	configured.layoutVariants = nil
	return &configured
}

func (r *Resources) overlayValues(variant *Resources) {
	if r == nil || variant == nil {
		return
	}
	overlayStringMap(r.strings, variant.strings)
	overlayColorMap(r.colors, variant.colors)
	overlayFloatMap(r.dimens, variant.dimens)
	overlayStyleMap(r.styles, variant.styles)
	overlayAttributeMap(r.attributes, variant.attributes)
	overlayColorListMap(r.colorLists, variant.colorLists)
}

func cloneStringMap(source map[string]string) map[string]string {
	result := make(map[string]string, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func cloneColorMap(source map[string]Color) map[string]Color {
	result := make(map[string]Color, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func cloneFloatMap(source map[string]float32) map[string]float32 {
	result := make(map[string]float32, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func cloneLayoutMap(source map[string]*xmlNode) map[string]*xmlNode {
	result := make(map[string]*xmlNode, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func cloneStyleMap(source map[string]*styleResource) map[string]*styleResource {
	result := make(map[string]*styleResource, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func cloneAttributeMap(
	source map[string]attributeResource,
) map[string]attributeResource {
	result := make(map[string]attributeResource, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func cloneColorListMap(
	source map[string]*colorStateList,
) map[string]*colorStateList {
	result := make(map[string]*colorStateList, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func overlayStringMap(target, source map[string]string) {
	for key, value := range source {
		target[key] = value
	}
}

func overlayColorMap(target, source map[string]Color) {
	for key, value := range source {
		target[key] = value
	}
}

func overlayFloatMap(target, source map[string]float32) {
	for key, value := range source {
		target[key] = value
	}
}

func overlayStyleMap(target, source map[string]*styleResource) {
	for key, value := range source {
		target[key] = value
	}
}

func overlayAttributeMap(
	target, source map[string]attributeResource,
) {
	for key, value := range source {
		target[key] = value
	}
}

func overlayColorListMap(
	target, source map[string]*colorStateList,
) {
	for key, value := range source {
		target[key] = value
	}
}
