package view

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// dimensionValue parses a legacy DIP size or a retained Length. Percentage
// values never depend on a Theme or Window and can be resolved before inflate.
func (inf *inflater) dimensionValue(value string) (float32, Length, error) {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	units := []struct {
		suffix string
		unit   LengthUnit
	}{
		{suffix: "%ww", unit: LengthWindowWidth},
		{suffix: "%wh", unit: LengthWindowHeight},
		{suffix: "%", unit: LengthPercent},
	}
	for _, candidate := range units {
		if !strings.HasSuffix(lower, candidate.suffix) {
			continue
		}
		number := strings.TrimSpace(value[:len(value)-len(candidate.suffix)])
		parsed, err := strconv.ParseFloat(number, 32)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 {
			return 0, Length{}, fmt.Errorf("invalid percentage length %q", value)
		}
		return WrapContent, Length{Value: float32(parsed), Unit: candidate.unit}, nil
	}
	size, err := inf.dimen(value)
	return size, Length{}, err
}

func (inf *inflater) layoutLength(value string) (float32, Length, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "match_parent", "match-parent", "matchparent":
		return MatchParent, Length{}, nil
	case "wrap_content", "wrap-content", "wrapcontent":
		return WrapContent, Length{}, nil
	}
	return inf.dimensionValue(value)
}

func (inf *inflater) layoutName(value string) (string, error) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "@") {
		typ, name, ok := parseRef(value)
		if !ok || typ != "layout" {
			return "", fmt.Errorf("invalid layout reference %q", value)
		}
		if !validLayoutName(name) {
			return "", fmt.Errorf("invalid layout name %q", name)
		}
		return name, nil
	}
	if !validLayoutName(value) {
		return "", fmt.Errorf("invalid layout name %q", value)
	}
	return value, nil
}

func (inf *inflater) stringValue(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "@null" {
		return "", nil
	}
	if strings.HasPrefix(value, "@") {
		typ, name, ok := parseRef(value)
		if !ok || typ != "string" {
			return "", fmt.Errorf("invalid string reference %q", value)
		}
		s, exists := inf.res.stringFor(name, inf.ctx.Theme().Dark)
		if !exists {
			return "", fmt.Errorf("string resource %q not found", name)
		}
		return s, nil
	}
	return value, nil
}

func (inf *inflater) image(value string) (*Image, error) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "@") {
		return nil, fmt.Errorf("expected @drawable/name, got %q", value)
	}
	typ, name, ok := parseRef(value)
	if !ok || typ != "drawable" {
		return nil, fmt.Errorf("invalid drawable reference %q", value)
	}
	img, exists := inf.res.Image(name)
	if !exists {
		return nil, fmt.Errorf("drawable resource %q not found", name)
	}
	return img, nil
}

func (inf *inflater) filterOperations(value string) ([]Filter, error) {
	value = strings.TrimSpace(value)
	if value == "@null" {
		return nil, nil
	}
	if !strings.HasPrefix(value, "@") {
		return parseFilterList(value)
	}
	typ, name, ok := parseRef(value)
	if !ok || typ != "filter" {
		return nil, fmt.Errorf("expected @filter/name or @null, got %q", value)
	}
	if inf == nil || inf.res == nil {
		return nil, fmt.Errorf("filter resource %q requires configured Resources", name)
	}
	operations, exists := inf.res.Filter(name)
	if !exists {
		return nil, fmt.Errorf("filter resource %q not found", name)
	}
	return operations, nil
}

func (inf *inflater) dimensionList(value string) ([]float32, error) {
	value = strings.TrimSpace(value)
	if value == "@null" {
		return nil, nil
	}
	if value == "" {
		return nil, errors.New("expected semicolon-separated dimensions")
	}
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ';' || r == ','
	})
	values := make([]float32, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		dimension, err := inf.dimen(part)
		if err != nil {
			return nil, err
		}
		values = append(values, dimension)
	}
	if len(values) == 0 {
		return nil, errors.New("expected semicolon-separated dimensions")
	}
	return values, nil
}

func parseScrollAxes(value string) (ScrollAxes, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, errors.New("empty scroll axis list")
	}
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == '|' || r == ',' || r == ';'
	})
	var axes ScrollAxes
	for _, part := range parts {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "vertical", "v":
			axes |= ScrollAxisVertical
		case "horizontal", "h":
			axes |= ScrollAxisHorizontal
		case "both", "all", "two-axis", "2d":
			axes |= ScrollAxisBoth
		case "none", "off":
		default:
			return 0, fmt.Errorf("unknown direction %q", part)
		}
	}
	return axes, nil
}

func parseImageScaleType(value string) (ImageScaleType, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "fit", "contain":
		return ImageScaleFit, nil
	case "stretch", "fit_xy", "fitxy":
		return ImageScaleStretch, nil
	case "fill", "center_crop", "centercrop", "crop":
		return ImageScaleFill, nil
	case "center", "none":
		return ImageScaleCenter, nil
	default:
		return ImageScaleFit, fmt.Errorf("unknown scale type %q", value)
	}
}

func parsePositiveRatio(value string) (float32, error) {
	value = strings.TrimSpace(value)
	parts := strings.Split(value, "/")
	if len(parts) > 2 {
		return 0, fmt.Errorf("invalid ratio %q", value)
	}
	numerator, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 32)
	if err != nil || math.IsNaN(numerator) || math.IsInf(numerator, 0) || numerator <= 0 {
		return 0, fmt.Errorf("ratio must be positive, got %q", value)
	}
	denominator := 1.0
	if len(parts) == 2 {
		denominator, err = strconv.ParseFloat(strings.TrimSpace(parts[1]), 32)
		if err != nil || math.IsNaN(denominator) || math.IsInf(denominator, 0) || denominator <= 0 {
			return 0, fmt.Errorf("ratio denominator must be positive, got %q", value)
		}
	}
	ratio := numerator / denominator
	if ratio <= 0 || math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		return 0, fmt.Errorf("invalid ratio %q", value)
	}
	return float32(ratio), nil
}

func parseFontWeight(value string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "thin":
		return 100, nil
	case "extralight", "extra-light":
		return 200, nil
	case "light":
		return 300, nil
	case "normal", "regular":
		return 400, nil
	case "medium":
		return 500, nil
	case "semibold", "semi-bold":
		return 600, nil
	case "bold":
		return 700, nil
	case "extrabold", "extra-bold":
		return 800, nil
	case "black", "heavy":
		return 900, nil
	}
	weight, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || weight < 100 || weight > 900 {
		return 0, fmt.Errorf("expected 100..900 or a weight name, got %q", value)
	}
	return weight, nil
}

func parseTextWrapMode(value string) (TextWrapMode, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "none", "nowrap", "no_wrap":
		return TextWrapNone, nil
	case "words", "word", "wrap":
		return TextWrapWords, nil
	case "anywhere", "any":
		return TextWrapAnywhere, nil
	case "whole", "whole-words", "whole_words", "keep-words", "keep_words":
		return TextWrapWholeWords, nil
	default:
		return TextWrapNone, fmt.Errorf("unknown wrap mode %q", value)
	}
}

func (inf *inflater) textShadow(value string) (TextShadow, error) {
	fields := strings.Fields(value)
	if len(fields) != 4 {
		return TextShadow{}, fmt.Errorf("expected offsetX offsetY blur color")
	}
	parseOffset := func(text string) (float32, error) {
		text = strings.TrimSpace(text)
		if strings.HasPrefix(text, "@") {
			return inf.dimen(text)
		}
		text = strings.TrimSuffix(strings.ToLower(text), "dp")
		return parseFloat(text)
	}
	x, err := parseOffset(fields[0])
	if err != nil {
		return TextShadow{}, err
	}
	y, err := parseOffset(fields[1])
	if err != nil {
		return TextShadow{}, err
	}
	blur, err := parseOffset(fields[2])
	if err != nil || blur < 0 {
		return TextShadow{}, fmt.Errorf("blur must be non-negative")
	}
	color, err := inf.color(fields[3])
	if err != nil {
		return TextShadow{}, err
	}
	return TextShadow{OffsetX: x, OffsetY: y, Blur: blur, Color: color}, nil
}

func (inf *inflater) color(value string) (Color, error) {
	value = strings.TrimSpace(value)
	if value == "@null" {
		return Transparent, nil
	}
	if name, ok := parseThemeRef(value); ok {
		if color, found := themeColor(inf.ctx, name); found {
			return color, nil
		}
		return Color{}, fmt.Errorf("theme attr %q not found", name)
	}
	if strings.HasPrefix(value, "@") {
		typ, name, ok := parseRef(value)
		if !ok || typ != "color" {
			return Color{}, fmt.Errorf("invalid color reference %q", value)
		}
		c, exists := inf.res.colorFor(name, inf.ctx.Theme().Dark)
		if exists {
			return c, nil
		}
		if list := inf.res.colorLists[name]; list != nil {
			return list.resolve(inf.ctx, inf.res, map[string]bool{"enabled": true})
		}
		return Color{}, fmt.Errorf("color resource %q not found", name)
	}
	return parseHex(value)
}

func (inf *inflater) dimen(value string) (float32, error) {
	value = strings.TrimSpace(value)
	if value == "@null" {
		return 0, nil
	}
	if name, ok := parseThemeRef(value); ok {
		if dimension, found := themeDimension(inf.ctx, name); found {
			return dimension, nil
		}
		return 0, fmt.Errorf("theme attr %q not found", name)
	}
	if strings.HasPrefix(value, "@") {
		typ, name, ok := parseRef(value)
		if !ok || typ != "dimen" {
			return 0, fmt.Errorf("invalid dimen reference %q", value)
		}
		d, exists := inf.res.dimenFor(name, inf.ctx.Theme().Dark)
		if !exists {
			return 0, fmt.Errorf("dimen resource %q not found", name)
		}
		return d, nil
	}
	return parseLayoutDimen(value)
}

func (inf *inflater) signedDimen(value string) (float32, error) {
	value = strings.TrimSpace(value)
	if _, ok := parseThemeRef(value); ok {
		return inf.dimen(value)
	}
	if strings.HasPrefix(value, "@") {
		return inf.dimen(value)
	}
	number := value
	lower := strings.ToLower(value)
	if strings.HasSuffix(lower, "dip") {
		number = strings.TrimSpace(value[:len(value)-3])
	} else if strings.HasSuffix(lower, "dp") {
		number = strings.TrimSpace(value[:len(value)-2])
	}
	n, err := strconv.ParseFloat(number, 32)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, fmt.Errorf("invalid length %q", value)
	}
	return float32(n), nil
}

func (inf *inflater) insets(value string) (Insets, error) {
	fields := strings.Fields(value)
	if len(fields) == 0 || len(fields) > 4 {
		return Insets{}, fmt.Errorf("expected 1 to 4 lengths")
	}
	values := make([]float32, len(fields))
	for i, field := range fields {
		d, err := inf.dimen(field)
		if err != nil {
			return Insets{}, err
		}
		values[i] = d
	}
	switch len(values) {
	case 1:
		return Insets{values[0], values[0], values[0], values[0]}, nil
	case 2:
		return Insets{values[1], values[0], values[1], values[0]}, nil
	case 3:
		return Insets{values[1], values[0], values[1], values[2]}, nil
	default:
		return Insets{Left: values[3], Top: values[0], Right: values[1], Bottom: values[2]}, nil
	}
}

func parseRef(value string) (typ, name string, ok bool) {
	if !strings.HasPrefix(value, "@") {
		return "", "", false
	}
	rest := strings.TrimPrefix(value, "@")
	i := strings.IndexByte(rest, '/')
	if i <= 0 || i == len(rest)-1 {
		return "", "", false
	}
	typ, name = rest[:i], rest[i+1:]
	if !validResourceName(name) {
		return "", "", false
	}
	return typ, name, true
}

func parseLayoutDimen(value string) (float32, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, errors.New("empty length")
	}
	number := value
	lower := strings.ToLower(value)
	if strings.HasSuffix(lower, "dip") {
		number = strings.TrimSpace(value[:len(value)-3])
	} else if strings.HasSuffix(lower, "dp") {
		number = strings.TrimSpace(value[:len(value)-2])
	} else if strings.HasSuffix(lower, "sp") {
		number = strings.TrimSpace(value[:len(value)-2])
	}
	n, err := strconv.ParseFloat(number, 32)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, fmt.Errorf("invalid length %q", value)
	}
	if n < 0 {
		return 0, fmt.Errorf("negative length %q", value)
	}
	return float32(n), nil
}

func parseNonNegativeFloat(value string) (float32, error) {
	n, err := strconv.ParseFloat(strings.TrimSpace(value), 32)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, fmt.Errorf("invalid number %q", value)
	}
	if n < 0 {
		return 0, fmt.Errorf("negative number %q", value)
	}
	return float32(n), nil
}

func parseFloat(value string) (float32, error) {
	n, err := strconv.ParseFloat(strings.TrimSpace(value), 32)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, fmt.Errorf("invalid number %q", value)
	}
	return float32(n), nil
}

func parseTransformOrigin(value string) (float32, float32, error) {
	value = strings.TrimSpace(value)
	switch strings.ToLower(value) {
	case "center", "center_center":
		return 0.5, 0.5, nil
	}
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})
	if len(fields) != 2 {
		return 0, 0, fmt.Errorf("expected center or two normalized coordinates")
	}
	parse := func(text string) (float32, error) {
		if strings.HasSuffix(text, "%") {
			n, err := parseFloat(strings.TrimSuffix(text, "%"))
			return n / 100, err
		}
		return parseFloat(text)
	}
	x, err := parse(fields[0])
	if err != nil || x < 0 || x > 1 {
		return 0, 0, fmt.Errorf("x must be from 0 to 1")
	}
	y, err := parse(fields[1])
	if err != nil || y < 0 || y > 1 {
		return 0, 0, fmt.Errorf("y must be from 0 to 1")
	}
	return x, y, nil
}

func parseGravity(value string) (Gravity, error) {
	var g Gravity
	tokens := strings.FieldsFunc(value, func(r rune) bool {
		return r == '|' || r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
	if len(tokens) == 0 {
		return 0, errors.New("empty gravity")
	}
	for _, token := range tokens {
		switch strings.ToLower(token) {
		case "top":
			g |= GravityTop
		case "bottom":
			g |= GravityBottom
		case "left", "start":
			g |= GravityLeft
		case "right", "end":
			g |= GravityRight
		case "center":
			g |= GravityCenter
		case "center_horizontal", "centerhorizontal":
			g |= GravityCenterHorizontal
		case "center_vertical", "centervertical":
			g |= GravityCenterVertical
		default:
			return 0, fmt.Errorf("unknown gravity %q", token)
		}
	}
	return g, nil
}

func parseVisibility(value string) (Visibility, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "visible":
		return Visible, nil
	case "invisible":
		return Invisible, nil
	case "gone":
		return Gone, nil
	}
	return Visible, fmt.Errorf("unknown visibility %q", value)
}

func parseBool(value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	}
	return false, fmt.Errorf("expected true or false, got %q", value)
}

func parseOrientation(value string) (Orientation, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "vertical":
		return Vertical, nil
	case "horizontal":
		return Horizontal, nil
	}
	return Vertical, fmt.Errorf("expected vertical or horizontal, got %q", value)
}

func parseFlexDirection(value string) (FlexDirection, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "row":
		return FlexRow, nil
	case "row-reverse", "row_reverse", "rowreverse":
		return FlexRowReverse, nil
	case "column":
		return FlexColumn, nil
	case "column-reverse", "column_reverse", "columnreverse":
		return FlexColumnReverse, nil
	}
	return FlexRow, fmt.Errorf("unknown flex direction %q", value)
}

func parseFlexWrap(value string) (FlexWrapMode, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "nowrap", "no-wrap", "none":
		return FlexNoWrap, nil
	case "wrap":
		return FlexWrapOn, nil
	case "wrap-reverse", "wrap_reverse", "wrapreverse":
		return FlexWrapReverse, nil
	}
	return FlexNoWrap, fmt.Errorf("unknown flex wrap %q", value)
}

func parseJustifyContent(value string) (JustifyContent, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "start":
		return JustifyStart, nil
	case "center":
		return JustifyCenter, nil
	case "end":
		return JustifyEnd, nil
	case "space-between", "space_between", "spacebetween":
		return JustifySpaceBetween, nil
	case "space-around", "space_around", "spacearound":
		return JustifySpaceAround, nil
	case "space-evenly", "space_evenly", "spaceevenly":
		return JustifySpaceEvenly, nil
	}
	return JustifyStart, fmt.Errorf("unknown justify content %q", value)
}

func parseAlignContent(value string) (AlignContent, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "start":
		return AlignContentStart, nil
	case "center":
		return AlignContentCenter, nil
	case "end":
		return AlignContentEnd, nil
	case "stretch":
		return AlignContentStretch, nil
	}
	return AlignContentStart, fmt.Errorf("unknown align content %q", value)
}

func parseFlexAlign(value string) (Align, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "start":
		return Start, nil
	case "center":
		return Center, nil
	case "end":
		return End, nil
	case "stretch":
		return Stretch, nil
	}
	return Start, fmt.Errorf("unknown flex alignment %q", value)
}

func parseAlignSelf(value string) (AlignSelf, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "auto":
		return AlignSelfAuto, nil
	case "start":
		return AlignSelfStart, nil
	case "center":
		return AlignSelfCenter, nil
	case "end":
		return AlignSelfEnd, nil
	case "stretch":
		return AlignSelfStretch, nil
	}
	return AlignSelfAuto, fmt.Errorf("unknown align self %q", value)
}

func (inf *inflater) flexShorthand(value string) (FlexItem, error) {
	fields := strings.Fields(value)
	item := FlexItem{Shrink: 1, Basis: 0}
	if len(fields) == 1 {
		switch strings.ToLower(fields[0]) {
		case "none":
			item.Shrink = 0
			item.Basis = FlexBasisAuto
			return item, nil
		case "auto":
			item.Grow, item.Shrink = 1, 1
			item.Basis = FlexBasisAuto
			return item, nil
		}
	}
	if len(fields) < 1 || len(fields) > 3 {
		return FlexItem{}, errors.New("expected one to three flex values")
	}
	grow, err := parseNonNegativeFloat(fields[0])
	if err != nil {
		return FlexItem{}, err
	}
	item.Grow = grow
	if len(fields) >= 2 {
		shrink, err := parseNonNegativeFloat(fields[1])
		if err != nil {
			return FlexItem{}, err
		}
		item.Shrink = shrink
	}
	if len(fields) == 3 {
		switch strings.ToLower(fields[2]) {
		case "auto", "wrap_content", "wrap-content":
			item.Basis = FlexBasisAuto
		default:
			basis, err := inf.dimen(fields[2])
			if err != nil {
				return FlexItem{}, err
			}
			item.Basis = basis
		}
	}
	return item, nil
}

func parseGridAreas(value string) (map[string]GridArea, error) {
	areas := make(map[string]GridArea)
	for _, entry := range strings.Split(value, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		pair := strings.SplitN(entry, ":", 2)
		if len(pair) != 2 || strings.TrimSpace(pair[0]) == "" {
			return nil, fmt.Errorf("invalid area declaration %q", entry)
		}
		name := strings.TrimSpace(pair[0])
		fields := strings.Split(pair[1], ",")
		if len(fields) != 4 {
			return nil, fmt.Errorf("area %q needs row,column,rowSpan,columnSpan", name)
		}
		values := [4]int{}
		for index, field := range fields {
			number, err := strconv.Atoi(strings.TrimSpace(field))
			if err != nil || number < 0 {
				return nil, fmt.Errorf("area %q has an invalid placement", name)
			}
			values[index] = number
		}
		if values[0] < 1 || values[1] < 1 {
			return nil, fmt.Errorf("area %q row and column are 1-based", name)
		}
		if _, exists := areas[name]; exists {
			return nil, fmt.Errorf("duplicate grid area %q", name)
		}
		areas[name] = GridArea{
			Row: values[0], Column: values[1],
			RowSpan: gridSpan(values[2]), ColumnSpan: gridSpan(values[3]),
		}
	}
	if len(areas) == 0 {
		return nil, errors.New("expected at least one area")
	}
	return areas, nil
}

func (inf *inflater) gridTracks(value string) ([]GridTrack, error) {
	parts, err := splitGridTrackList(value)
	if err != nil {
		return nil, err
	}
	tracks := make([]GridTrack, 0, len(parts))
	for _, part := range parts {
		track, err := inf.gridTrack(part, true)
		if err != nil {
			return nil, err
		}
		tracks = append(tracks, track)
	}
	if len(tracks) == 0 {
		return nil, errors.New("expected at least one grid track")
	}
	return tracks, nil
}

func (inf *inflater) gridTrack(value string, allowRepeat bool) (GridTrack, error) {
	part := strings.TrimSpace(value)
	lower := strings.ToLower(part)
	switch {
	case lower == "auto":
		return GridAutoTrack(), nil
	case strings.HasPrefix(lower, "repeat(") && strings.HasSuffix(lower, ")"):
		if !allowRepeat {
			return GridTrack{}, fmt.Errorf("nested grid repeat is not supported")
		}
		inside := strings.TrimSpace(part[len("repeat(") : len(part)-1])
		comma := topLevelComma(inside)
		if comma < 0 {
			return GridTrack{}, fmt.Errorf("invalid repeat track %q", part)
		}
		selector := strings.ToLower(strings.TrimSpace(inside[:comma]))
		track, err := inf.gridTrack(inside[comma+1:], false)
		if err != nil {
			return GridTrack{}, err
		}
		switch selector {
		case "auto-fill", "autofill", "fill":
			return GridAutoFillTrack(track), nil
		case "auto-fit", "autofit", "fit":
			return GridAutoFitTrack(track), nil
		default:
			count, err := strconv.Atoi(selector)
			if err != nil || count <= 0 {
				return GridTrack{}, fmt.Errorf("invalid repeat count %q", selector)
			}
			return GridRepeatTrack(count, track), nil
		}
	case strings.HasPrefix(lower, "minmax(") && strings.HasSuffix(lower, ")"):
		inside := strings.TrimSpace(part[len("minmax(") : len(part)-1])
		pair := strings.Split(inside, ",")
		if len(pair) != 2 {
			return GridTrack{}, fmt.Errorf("invalid minmax track %q", part)
		}
		minimum, err := inf.dimen(pair[0])
		if err != nil {
			return GridTrack{}, err
		}
		maximum := strings.TrimSpace(pair[1])
		if strings.HasSuffix(strings.ToLower(maximum), "fr") {
			weight, err := parseNonNegativeFloat(maximum[:len(maximum)-2])
			if err != nil {
				return GridTrack{}, err
			}
			return GridMinMaxTrack(minimum, 0, weight), nil
		}
		if strings.EqualFold(maximum, "auto") {
			return GridMinMaxTrack(minimum, 0, 0), nil
		}
		fixed, err := inf.dimen(maximum)
		if err != nil {
			return GridTrack{}, err
		}
		return GridMinMaxTrack(minimum, fixed, 0), nil
	case strings.HasSuffix(lower, "fr"):
		weight, err := parseNonNegativeFloat(part[:len(part)-2])
		if err != nil {
			return GridTrack{}, err
		}
		return GridFractionTrack(weight), nil
	default:
		size, err := inf.dimen(part)
		if err != nil {
			return GridTrack{}, err
		}
		return GridFixedTrack(size), nil
	}
}

func topLevelComma(value string) int {
	depth := 0
	for index, r := range value {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				return index
			}
		}
	}
	return -1
}

func splitGridTrackList(value string) ([]string, error) {
	var parts []string
	start, depth := 0, 0
	for i, r := range value {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, errors.New("unbalanced grid track parentheses")
			}
		case ',':
			if depth == 0 {
				parts = append(parts, value[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, errors.New("unbalanced grid track parentheses")
	}
	parts = append(parts, value[start:])
	return parts, nil
}
