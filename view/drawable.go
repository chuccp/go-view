package view

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io/fs"
	"path"
	"slices"
	"strings"
)

func (n *xmlNode) attrValue(name string) string {
	if n == nil {
		return ""
	}
	value, _ := n.attr(name)
	return value
}

func (n *xmlNode) attrValueOr(name, fallback string) string {
	if value := n.attrValue(name); value != "" {
		return value
	}
	return fallback
}

func (r *Resources) loadDrawables() error {
	entries, err := fs.ReadDir(r.fsys, "drawable")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("view: resources: drawable: %w", err)
	}
	imageNames := make([]string, 0, len(entries))
	backgroundNames := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		switch strings.ToLower(path.Ext(entry.Name())) {
		case ".png", ".jpg", ".jpeg", ".gif":
			imageNames = append(imageNames, entry.Name())
		case ".xml":
			backgroundNames = append(backgroundNames, entry.Name())
		}
	}
	slices.Sort(imageNames)
	slices.Sort(backgroundNames)
	for _, file := range imageNames {
		name := strings.TrimSuffix(file, path.Ext(file))
		if !validResourceName(name) {
			return fmt.Errorf("view: resources: invalid drawable name %q", name)
		}
		if _, exists := r.drawables[name]; exists {
			return fmt.Errorf("view: resources: duplicate drawable %q", name)
		}
		data, err := fs.ReadFile(r.fsys, "drawable/"+file)
		if err != nil {
			return fmt.Errorf("view: resources: drawable/%s: %w", file, err)
		}
		img, err := decodeDrawable(data, strings.ToLower(path.Ext(file)))
		if err != nil {
			return fmt.Errorf("view: resources: drawable/%s: %w", file, err)
		}
		r.drawables[name] = img
	}
	for _, file := range backgroundNames {
		name := strings.TrimSuffix(file, path.Ext(file))
		if !validResourceName(name) {
			return fmt.Errorf("view: resources: invalid background name %q", name)
		}
		if _, exists := r.drawables[name]; exists {
			return fmt.Errorf("view: resources: duplicate drawable %q", name)
		}
		if _, exists := r.backgrounds[name]; exists {
			return fmt.Errorf("view: resources: duplicate background %q", name)
		}
		if _, exists := r.surfaces[name]; exists {
			return fmt.Errorf("view: resources: duplicate surface %q", name)
		}
		data, err := fs.ReadFile(r.fsys, "drawable/"+file)
		if err != nil {
			return fmt.Errorf("view: resources: drawable/%s: %w", file, err)
		}
		root, err := parseXMLTree(data, "drawable/"+file)
		if err != nil {
			return err
		}
		switch root.tag {
		case "background":
			layers, err := r.parseBackgroundResource(root, "drawable/"+file)
			if err != nil {
				return err
			}
			r.backgrounds[name] = layers
		case "surface":
			surface, err := r.parseSurfaceResource(root, "drawable/"+file)
			if err != nil {
				return err
			}
			r.surfaces[name] = surface
		default:
			return fmt.Errorf(
				"view: resources: drawable/%s: root must be <background> or <surface>",
				file,
			)
		}
	}
	return nil
}

func (r *Resources) parseBackgroundResource(root *xmlNode, source string) ([]BackgroundLayer, error) {
	if root == nil || root.tag != "background" {
		return nil, fmt.Errorf("view: resources: %s: root must be <background>", source)
	}
	layers := make([]BackgroundLayer, 0, len(root.children))
	for _, node := range root.children {
		layer, err := r.parseBackgroundLayer(node, source)
		if err != nil {
			return nil, fmt.Errorf(
				"view: resources: %s:%d:%d: %w",
				source, node.line, node.column, err,
			)
		}
		layers = append(layers, layer)
	}
	return layers, nil
}

func (r *Resources) parseSurfaceResource(root *xmlNode, source string) (SurfaceResource, error) {
	var surface SurfaceResource
	for _, node := range root.children {
		switch node.tag {
		case "border":
			border, err := r.parseBoxBorder(node)
			if err != nil {
				return SurfaceResource{}, fmt.Errorf(
					"view: resources: %s:%d:%d: %w",
					source, node.line, node.column, err,
				)
			}
			surface.Border = border
		case "corners":
			radii, err := r.parseCornerRadii(node)
			if err != nil {
				return SurfaceResource{}, fmt.Errorf(
					"view: resources: %s:%d:%d: %w",
					source, node.line, node.column, err,
				)
			}
			surface.CornerRadii = radii
			surface.CornerRadiiSet = true
		case "shadow":
			shadow, err := r.parseShadowResource(node)
			if err != nil {
				return SurfaceResource{}, fmt.Errorf(
					"view: resources: %s:%d:%d: %w",
					source, node.line, node.column, err,
				)
			}
			surface.Shadows = append(surface.Shadows, shadow)
		case "contentFilter", "backdropFilter":
			operations, err := r.parseSurfaceFilter(node)
			if err != nil {
				return SurfaceResource{}, fmt.Errorf(
					"view: resources: %s:%d:%d: %w",
					source, node.line, node.column, err,
				)
			}
			if node.tag == "contentFilter" {
				surface.ContentFilters = append(surface.ContentFilters, operations...)
			} else {
				surface.BackdropFilters = append(surface.BackdropFilters, operations...)
			}
		default:
			layer, err := r.parseBackgroundLayer(node, source)
			if err != nil {
				return SurfaceResource{}, fmt.Errorf(
					"view: resources: %s:%d:%d: %w",
					source, node.line, node.column, err,
				)
			}
			surface.Background = append(surface.Background, layer)
		}
	}
	if surface.Border != nil && surface.CornerRadiiSet {
		surface.Border.Radii = surface.CornerRadii
	}
	return surface, nil
}

func (r *Resources) parseBoxBorder(node *xmlNode) (*BoxBorder, error) {
	border := &BoxBorder{}
	uniformColor, err := r.optionalDrawableColor(node.attrValue("color"))
	if err != nil {
		return nil, err
	}
	border.Edges.Colors = BorderColors{
		Left: uniformColor, Top: uniformColor,
		Right: uniformColor, Bottom: uniformColor,
	}
	if widthValue := node.attrValue("width"); widthValue != "" {
		width, relative, widthErr := r.drawableLength(widthValue)
		if widthErr != nil || relative {
			return nil, errors.New("border width must be a fixed length")
		}
		border.Edges.Widths = Insets{
			Left: width, Top: width, Right: width, Bottom: width,
		}
	}
	sides := []struct {
		name  string
		width *float32
		color *Color
	}{
		{name: "left", width: &border.Edges.Widths.Left, color: &border.Edges.Colors.Left},
		{name: "top", width: &border.Edges.Widths.Top, color: &border.Edges.Colors.Top},
		{name: "right", width: &border.Edges.Widths.Right, color: &border.Edges.Colors.Right},
		{name: "bottom", width: &border.Edges.Widths.Bottom, color: &border.Edges.Colors.Bottom},
	}
	for _, side := range sides {
		name := side.name
		widthValue := node.attrValue("width" + upperFirst(name))
		if widthValue == "" {
			widthValue = node.attrValue(name + "Width")
		}
		if widthValue != "" {
			width, relative, widthErr := r.drawableLength(widthValue)
			if widthErr != nil || relative {
				return nil, fmt.Errorf("%s border width must be a fixed length", name)
			}
			*side.width = width
		}
		colorValue := node.attrValue("color" + upperFirst(name))
		if colorValue == "" {
			colorValue = node.attrValue(name + "Color")
		}
		if colorValue != "" {
			color, colorErr := r.drawableColor(colorValue)
			if colorErr != nil {
				return nil, fmt.Errorf("%s border color: %w", name, colorErr)
			}
			*side.color = color
		}
	}
	border.Dashed, err = parseOptionalBool(node.attrValue("dashed"))
	if err != nil {
		return nil, err
	}
	if value := strings.ToLower(strings.TrimSpace(node.attrValue("position"))); value != "" {
		switch value {
		case "inside", "inner":
			border.Outside = false
		case "outside", "outer":
			border.Outside = true
		default:
			return nil, fmt.Errorf("unknown border position %q", value)
		}
	}
	if value := strings.TrimSpace(node.attrValue("outside")); value != "" {
		outside, err := parseBool(value)
		if err != nil {
			return nil, fmt.Errorf("outside: %w", err)
		}
		border.Outside = outside
	}
	if value := strings.ToLower(strings.TrimSpace(node.attrValue("lineStyle"))); value != "" {
		switch value {
		case "solid":
			border.LineStyle = BorderSolid
		case "dashed":
			border.LineStyle = BorderDashed
		case "dotted", "dot":
			border.LineStyle = BorderDotted
		default:
			return nil, fmt.Errorf("unknown border lineStyle %q", value)
		}
	}
	if value := node.attrValue("dash"); value != "" {
		border.Dash, _, err = r.drawableLength(value)
		if err != nil {
			return nil, err
		}
	}
	if value := node.attrValue("gap"); value != "" {
		border.Gap, _, err = r.drawableLength(value)
		if err != nil {
			return nil, err
		}
	}
	return border, nil
}

func (r *Resources) parseCornerRadii(node *xmlNode) (CornerRadii, error) {
	var radii CornerRadii
	values := []struct {
		name   string
		target *float32
	}{
		{"topLeftX", &radii.TopLeftX}, {"topLeftY", &radii.TopLeftY},
		{"topRightX", &radii.TopRightX}, {"topRightY", &radii.TopRightY},
		{"bottomRightX", &radii.BottomRightX}, {"bottomRightY", &radii.BottomRightY},
		{"bottomLeftX", &radii.BottomLeftX}, {"bottomLeftY", &radii.BottomLeftY},
	}
	for _, value := range values {
		text := node.attrValue(value.name)
		if text == "" {
			continue
		}
		length, relative, err := r.drawableLength(text)
		if err != nil || relative {
			return CornerRadii{}, fmt.Errorf("%s corner radius must be a fixed length", value.name)
		}
		*value.target = length
	}
	return radii, nil
}

func (r *Resources) parseShadowResource(node *xmlNode) (Shadow, error) {
	shadow := Shadow{}
	parseSigned := func(name string) (float32, error) {
		value := strings.TrimSpace(node.attrValue(name))
		if value == "" {
			return 0, nil
		}
		value = strings.TrimSuffix(strings.ToLower(value), "dp")
		return parseFloat(value)
	}
	var err error
	if shadow.OffsetX, err = parseSigned("offsetX"); err != nil {
		return Shadow{}, err
	}
	if shadow.OffsetY, err = parseSigned("offsetY"); err != nil {
		return Shadow{}, err
	}
	if shadow.Blur, err = parseSigned("blur"); err != nil || shadow.Blur < 0 {
		return Shadow{}, errors.New("shadow blur must be non-negative")
	}
	if shadow.Spread, err = parseSigned("spread"); err != nil || shadow.Spread < 0 {
		return Shadow{}, errors.New("shadow spread must be non-negative")
	}
	shadow.Inset, err = parseOptionalBool(node.attrValue("inset"))
	if err != nil {
		return Shadow{}, err
	}
	shadow.Color, err = r.drawableColor(node.attrValueOr("color", "#40000000"))
	if err != nil {
		return Shadow{}, err
	}
	return shadow, nil
}

func (r *Resources) optionalDrawableColor(value string) (Color, error) {
	if strings.TrimSpace(value) == "" {
		return Transparent, nil
	}
	return r.drawableColor(value)
}

func upperFirst(value string) string {
	if value == "" {
		return value
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

func (r *Resources) parseBackgroundLayer(node *xmlNode, source string) (BackgroundLayer, error) {
	switch node.tag {
	case "color":
		value := node.attrValue("value")
		color, err := r.drawableColor(value)
		if err != nil {
			return nil, err
		}
		return ColorBackground{Color: color}, nil
	case "linearGradient":
		from, fromRelative, err := r.gradientPoint(node.attrValue("from"), Point{})
		if err != nil {
			return nil, err
		}
		to, toRelative, err := r.gradientPoint(node.attrValue("to"), Point{X: 1, Y: 1})
		if err != nil {
			return nil, err
		}
		if fromRelative != toRelative {
			return nil, errors.New("linearGradient endpoints must use the same coordinate unit")
		}
		stops, err := r.gradientStops(node)
		if err != nil {
			return nil, err
		}
		return LinearGradientBackground{
			Gradient: &LinearGradient{From: from, To: to, Stops: stops},
			Relative: fromRelative,
		}, nil
	case "radialGradient":
		center, relative, err := r.gradientPoint(node.attrValue("center"), Point{X: 0.5, Y: 0.5})
		if err != nil {
			return nil, err
		}
		radius, radiusRelative, err := r.drawableLength(node.attrValue("radius"))
		if err != nil {
			return nil, err
		}
		if node.attrValue("radius") == "" {
			radius, radiusRelative = 0.5, true
		}
		if relative != radiusRelative {
			return nil, errors.New("radialGradient center and radius must use matching units")
		}
		stops, err := r.gradientStops(node)
		if err != nil {
			return nil, err
		}
		return RadialGradientBackground{
			Center: center, Radius: radius, Stops: stops, Relative: relative,
		}, nil
	case "angularGradient":
		center, relative, err := r.gradientPoint(node.attrValue("center"), Point{X: 0.5, Y: 0.5})
		if err != nil {
			return nil, err
		}
		angle, err := parseFloat(node.attrValueOr("startAngle", "0"))
		if err != nil {
			return nil, err
		}
		stops, err := r.gradientStops(node)
		if err != nil {
			return nil, err
		}
		return AngularGradientBackground{
			Center: center, StartAngle: angle, Stops: stops, Relative: relative,
		}, nil
	case "image":
		src := strings.TrimSpace(node.attrValue("src"))
		typ, name, ok := parseRef(src)
		if !ok || typ != "drawable" {
			return nil, fmt.Errorf("image src must be @drawable/name, got %q", src)
		}
		image, exists := r.Image(name)
		if !exists {
			return nil, fmt.Errorf("image drawable %q not found", name)
		}
		scale := ImageScaleFit
		if value := node.attrValue("scaleType"); value != "" {
			parsedScale, scaleErr := parseImageScaleType(value)
			if scaleErr != nil {
				return nil, scaleErr
			}
			scale = parsedScale
		}
		repeat, err := parseOptionalBool(node.attrValue("repeat"))
		if err != nil {
			return nil, err
		}
		alpha := float32(1)
		if value := node.attrValue("alpha"); value != "" {
			alpha, err = parseFloat(value)
			if err != nil || alpha < 0 || alpha > 1 {
				return nil, fmt.Errorf("image alpha must be between 0 and 1")
			}
		}
		position, positionSet := Point{X: 0.5, Y: 0.5}, false
		if value := node.attrValue("position"); value != "" {
			parsed, relative, positionErr := r.gradientPoint(
				value,
				Point{X: 0.5, Y: 0.5},
			)
			if positionErr != nil || !relative {
				return nil, errors.New("image position must use percentages")
			}
			position, positionSet = parsed, true
		}
		var crop ImageCrop
		if value := node.attrValue("crop"); value != "" {
			crop, err = parseDrawableImageCrop(value)
			if err != nil {
				return nil, err
			}
		}
		return ImageBackground{
			Image: image, ScaleType: scale, Repeat: repeat, Alpha: alpha,
			Position: position, PositionSet: positionSet, Crop: crop,
		}, nil
	default:
		return nil, fmt.Errorf("unknown background layer <%s> in %s", node.tag, source)
	}
}

func parseDrawableImageCrop(value string) (ImageCrop, error) {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t'
	})
	if len(fields) != 4 {
		return ImageCrop{}, fmt.Errorf("crop must contain left, top, right, bottom percentages")
	}
	values := [4]float32{}
	for index, field := range fields {
		field = strings.TrimSpace(field)
		if !strings.HasSuffix(field, "%") {
			return ImageCrop{}, fmt.Errorf("crop value %q must be a percentage", field)
		}
		number, err := parseFloat(strings.TrimSuffix(field, "%"))
		if err != nil {
			return ImageCrop{}, fmt.Errorf("crop value %q: %w", field, err)
		}
		values[index] = number / 100
	}
	crop := ImageCrop{
		Left: values[0], Top: values[1],
		Right: values[2], Bottom: values[3],
	}
	if !crop.Valid() {
		return ImageCrop{}, errors.New("crop must be an ordered rectangle within 0%..100%")
	}
	return crop, nil
}

func (r *Resources) drawableColor(value string) (Color, error) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "@") {
		typ, name, ok := parseRef(value)
		if !ok || typ != "color" {
			return Color{}, fmt.Errorf("invalid color reference %q", value)
		}
		if color, exists := r.colorFor(name, false); exists {
			return color, nil
		}
		return Color{}, fmt.Errorf("color resource %q not found", name)
	}
	if strings.HasPrefix(value, "?") {
		return Color{}, errors.New("theme references are not valid in static drawable resources")
	}
	return parseHex(value)
}

func (r *Resources) drawableLength(value string) (float32, bool, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false, nil
	}
	if strings.HasSuffix(value, "%") {
		number, err := parseFloat(strings.TrimSpace(strings.TrimSuffix(value, "%")))
		if err != nil || number < 0 || number > 100 {
			return 0, false, fmt.Errorf("invalid percentage length %q", value)
		}
		return number / 100, true, nil
	}
	if strings.HasPrefix(value, "@") {
		typ, name, ok := parseRef(value)
		if !ok || typ != "dimen" {
			return 0, false, fmt.Errorf("invalid dimension reference %q", value)
		}
		if length, exists := r.dimens[name]; exists {
			return length, false, nil
		}
		return 0, false, fmt.Errorf("dimension resource %q not found", name)
	}
	value = strings.TrimSuffix(strings.ToLower(value), "dp")
	length, err := parseNonNegativeFloat(value)
	return length, false, err
}

func (r *Resources) gradientPoint(value string, fallback Point) (Point, bool, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, true, nil
	}
	parts := strings.Split(value, ",")
	if len(parts) != 2 {
		return Point{}, false, fmt.Errorf("gradient point must be x,y, got %q", value)
	}
	x, xRelative, err := r.drawableLength(parts[0])
	if err != nil {
		return Point{}, false, err
	}
	y, yRelative, err := r.drawableLength(parts[1])
	if err != nil {
		return Point{}, false, err
	}
	if xRelative != yRelative {
		return Point{}, false, errors.New("gradient point axes must use matching units")
	}
	return Point{X: x, Y: y}, xRelative, nil
}

func (r *Resources) gradientStops(node *xmlNode) ([]GradientStop, error) {
	stops := make([]GradientStop, 0, len(node.children))
	for _, child := range node.children {
		if child.tag != "stop" {
			return nil, fmt.Errorf("gradient children must be <stop>, got <%s>", child.tag)
		}
		offset := float32(0)
		if value := child.attrValue("offset"); value != "" {
			if strings.HasSuffix(value, "%") {
				parsed, err := parseFloat(strings.TrimSuffix(value, "%"))
				if err != nil || parsed < 0 || parsed > 100 {
					return nil, fmt.Errorf("invalid stop offset %q", value)
				}
				offset = parsed / 100
			} else {
				parsed, err := parseFloat(value)
				if err != nil || parsed < 0 || parsed > 1 {
					return nil, fmt.Errorf("stop offset must be 0..1, got %q", value)
				}
				offset = parsed
			}
		}
		color, err := r.drawableColor(child.attrValue("color"))
		if err != nil {
			return nil, err
		}
		stops = append(stops, GradientStop{Offset: offset, Color: color})
	}
	if len(stops) == 0 {
		return nil, errors.New("gradient requires at least one <stop>")
	}
	return stops, nil
}

func parseOptionalBool(value string) (bool, error) {
	if strings.TrimSpace(value) == "" {
		return false, nil
	}
	return parseBool(value)
}

func decodeDrawable(data []byte, ext string) (*Image, error) {
	var (
		src image.Image
		err error
	)
	switch ext {
	case ".png":
		src, err = png.Decode(bytes.NewReader(data))
	case ".jpg", ".jpeg":
		src, err = jpeg.Decode(bytes.NewReader(data))
	case ".gif":
		src, err = gif.Decode(bytes.NewReader(data))
	default:
		return nil, fmt.Errorf("unsupported image format %q", ext)
	}
	if err != nil {
		return nil, err
	}
	bounds := src.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return nil, errors.New("empty image")
	}
	dst := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(dst, dst.Bounds(), src, bounds.Min, draw.Src)
	return NewImageFromRGBA(dst.Bounds().Dx(), dst.Bounds().Dy(), dst.Pix), nil
}

// Image returns a drawable by name.
func (r *Resources) Image(name string) (*Image, bool) {
	if r == nil {
		return nil, false
	}
	img, ok := r.drawables[name]
	return img, ok
}

// ImageNames returns loaded drawable names in sorted order.
func (r *Resources) ImageNames() []string {
	if r == nil {
		return nil
	}
	names := make([]string, 0, len(r.drawables))
	for name := range r.drawables {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Background returns a copied background layer list by drawable name.
func (r *Resources) Background(name string) ([]BackgroundLayer, bool) {
	if r == nil {
		return nil, false
	}
	layers, ok := r.backgrounds[name]
	if !ok {
		return nil, false
	}
	result := make([]BackgroundLayer, len(layers))
	for index, layer := range layers {
		result[index] = cloneBackgroundLayer(layer)
	}
	return result, true
}

// BackgroundNames returns declarative background names in sorted order.
func (r *Resources) BackgroundNames() []string {
	if r == nil {
		return nil
	}
	names := make([]string, 0, len(r.backgrounds))
	for name := range r.backgrounds {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Surface returns a copied declarative surface resource.
func (r *Resources) Surface(name string) (SurfaceResource, bool) {
	if r == nil {
		return SurfaceResource{}, false
	}
	surface, ok := r.surfaces[name]
	if !ok {
		return SurfaceResource{}, false
	}
	result := surface
	result.Background = make([]BackgroundLayer, len(surface.Background))
	for index, layer := range surface.Background {
		result.Background[index] = cloneBackgroundLayer(layer)
	}
	if surface.Border != nil {
		border := *surface.Border
		result.Border = &border
	}
	result.Shadows = append([]Shadow(nil), surface.Shadows...)
	result.ContentFilters = append([]Filter(nil), surface.ContentFilters...)
	result.BackdropFilters = append([]Filter(nil), surface.BackdropFilters...)
	return result, true
}

// SurfaceNames returns declarative surface names in sorted order.
func (r *Resources) SurfaceNames() []string {
	if r == nil {
		return nil
	}
	names := make([]string, 0, len(r.surfaces))
	for name := range r.surfaces {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
