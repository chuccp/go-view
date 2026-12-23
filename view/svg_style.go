package view

import (
	"encoding/xml"
	"strings"
)

type svgBrush struct {
	none     bool
	current  bool
	color    Color
	gradient *svgGradient
}

type svgStyle struct {
	fill          svgBrush
	stroke        svgBrush
	strokeWidth   float32
	fillOpacity   float32
	strokeOpacity float32
	opacity       float32
	lineCap       LineCap
	lineJoin      LineJoin
}

type svgShape struct {
	path   *Path
	style  svgStyle
	matrix Matrix
}

type svgGradient struct {
	units string
	x1    float32
	y1    float32
	x2    float32
	y2    float32
	pctX1 bool
	pctY1 bool
	pctX2 bool
	pctY2 bool
	stops []GradientStop
}

func buildSVG(root *svgNode) (*SVG, error) {
	svg := &SVG{
		Width:  parseSVGNumber(attrOr(root, "width", "")),
		Height: parseSVGNumber(attrOr(root, "height", "")),
	}
	if box, ok := root.attr("viewBox"); ok {
		if rect, ok := parseViewBox(box); ok {
			svg.ViewBox = rect
		}
	}
	if svg.ViewBox.Width() <= 0 || svg.ViewBox.Height() <= 0 {
		width, height := svg.Width, svg.Height
		if width <= 0 {
			width = 24
		}
		if height <= 0 {
			height = 24
		}
		svg.ViewBox = Rect{Right: width, Bottom: height}
	}
	applySVGStyles(root)
	gradients := make(map[string]*svgGradient)
	collectSVGGradients(root, gradients)

	style := defaultSVGStyle()
	buildSVGShapes(root, style, identitySVGMatrix(), gradients, svg)
	return svg, nil
}

func defaultSVGStyle() svgStyle {
	return svgStyle{
		fill:          svgBrush{color: Hex("#000000")},
		fillOpacity:   1,
		strokeOpacity: 1,
		opacity:       1,
		strokeWidth:   1,
		lineCap:       LineCapButt,
		lineJoin:      LineJoinMiter,
	}
}

type svgCSSRules struct {
	elements map[string][]string
	classes  map[string][]string
	ids      map[string][]string
}

// applySVGStyles folds simple <style> rules into inline style attributes so
// the normal cascade (presentation attributes, then CSS, then inline style)
// applies. Selectors with combinators are intentionally ignored.
func applySVGStyles(root *svgNode) {
	rules := collectSVGStyleRules(root)
	if len(rules.classes) == 0 && len(rules.ids) == 0 && len(rules.elements) == 0 {
		return
	}
	var walk func(node *svgNode)
	walk = func(node *svgNode) {
		if node.name.Local != "style" {
			var declarations []string
			declarations = append(declarations, rules.elements[node.name.Local]...)
			if classes, ok := node.attr("class"); ok {
				for _, class := range strings.Fields(classes) {
					declarations = append(declarations, rules.classes[class]...)
				}
			}
			if id, ok := node.attr("id"); ok {
				declarations = append(declarations, rules.ids[id]...)
			}
			if len(declarations) > 0 {
				existing, _ := node.attr("style")
				combined := strings.Join(declarations, ";")
				if existing != "" {
					combined += ";" + existing
				}
				setSVGAttr(node, "style", combined)
			}
		}
		for i := range node.children {
			walk(&node.children[i])
		}
	}
	walk(root)
}

func collectSVGStyleRules(root *svgNode) svgCSSRules {
	rules := svgCSSRules{
		elements: make(map[string][]string),
		classes:  make(map[string][]string),
		ids:      make(map[string][]string),
	}
	var walk func(node *svgNode)
	walk = func(node *svgNode) {
		if node.name.Local == "style" {
			parseSVGStyleSheet(node.text, &rules)
		}
		for i := range node.children {
			walk(&node.children[i])
		}
	}
	walk(root)
	return rules
}

func parseSVGStyleSheet(text string, rules *svgCSSRules) {
	text = strings.ReplaceAll(text, "\r", "")
	for {
		start := strings.Index(text, "/*")
		if start < 0 {
			break
		}
		end := strings.Index(text[start+2:], "*/")
		if end < 0 {
			text = text[:start]
			break
		}
		text = text[:start] + text[start+2+end+2:]
	}
	for {
		open := strings.IndexByte(text, '{')
		if open < 0 {
			break
		}
		close := strings.IndexByte(text[open:], '}')
		if close < 0 {
			break
		}
		selector := strings.TrimSpace(text[:open])
		declarations := parseSVGDeclarations(text[open+1 : open+close])
		text = text[open+close+1:]
		if len(declarations) == 0 {
			continue
		}
		for _, part := range strings.Split(selector, ",") {
			applySVGSelector(rules, strings.TrimSpace(part), declarations)
		}
	}
}

func applySVGSelector(rules *svgCSSRules, selector string, declarations []string) {
	if selector == "" {
		return
	}
	switch {
	case strings.HasPrefix(selector, ".") && isSVGIdentifier(selector[1:]):
		rules.classes[selector[1:]] = append(rules.classes[selector[1:]], declarations...)
	case strings.HasPrefix(selector, "#") && isSVGIdentifier(selector[1:]):
		rules.ids[selector[1:]] = append(rules.ids[selector[1:]], declarations...)
	case isSVGIdentifier(selector):
		rules.elements[selector] = append(rules.elements[selector], declarations...)
	}
}

func parseSVGDeclarations(text string) []string {
	var declarations []string
	for _, part := range strings.Split(text, ";") {
		name, value, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		if name == "" || value == "" {
			continue
		}
		if bang := strings.IndexByte(value, '!'); bang >= 0 {
			value = strings.TrimSpace(value[:bang])
		}
		if name == "" || value == "" {
			continue
		}
		declarations = append(declarations, name+":"+value)
	}
	return declarations
}

func isSVGIdentifier(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			continue
		}
		return false
	}
	return true
}

func setSVGAttr(node *svgNode, name, value string) {
	for i := range node.attrs {
		if node.attrs[i].Name.Local == name {
			node.attrs[i].Value = value
			return
		}
	}
	node.attrs = append(node.attrs, xml.Attr{Name: xml.Name{Local: name}, Value: value})
}

func svgStyleProperty(node *svgNode, name string) (string, bool) {
	raw, ok := node.attr("style")
	if !ok {
		return "", false
	}
	value, found := "", false
	for _, declaration := range strings.Split(raw, ";") {
		key, item, ok := strings.Cut(declaration, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), name) {
			continue
		}
		if bang := strings.IndexByte(item, '!'); bang >= 0 {
			item = item[:bang]
		}
		value = strings.TrimSpace(item)
		found = true
	}
	return value, found
}

func collectSVGGradients(node *svgNode, gradients map[string]*svgGradient) {
	if node.name.Local == "linearGradient" {
		if id, ok := node.attr("id"); ok && id != "" {
			gradients[id] = parseSVGLinearGradient(node)
		}
	}
	for i := range node.children {
		collectSVGGradients(&node.children[i], gradients)
	}
}

func parseSVGLinearGradient(node *svgNode) *svgGradient {
	gradient := &svgGradient{units: attrOr(node, "gradientUnits", "objectBoundingBox")}
	gradient.x1, gradient.pctX1 = parseSVGCoord(attrOr(node, "x1", "0%"))
	gradient.y1, gradient.pctY1 = parseSVGCoord(attrOr(node, "y1", "0%"))
	gradient.x2, gradient.pctX2 = parseSVGCoord(attrOr(node, "x2", "100%"))
	gradient.y2, gradient.pctY2 = parseSVGCoord(attrOr(node, "y2", "0%"))
	for i := range node.children {
		child := &node.children[i]
		if child.name.Local != "stop" {
			continue
		}
		offset, _ := parseSVGCoord(attrOr(child, "offset", "0"))
		stopColor := attrOr(child, "stop-color", "#000000")
		stopOpacity := attrOr(child, "stop-opacity", "1")
		if value, ok := svgStyleProperty(child, "stop-color"); ok {
			stopColor = value
		}
		if value, ok := svgStyleProperty(child, "stop-opacity"); ok {
			stopOpacity = value
		}
		color := parseSVGColorValue(stopColor, Color{})
		color = color.Alpha(parseSVGOpacity(stopOpacity))
		gradient.stops = append(gradient.stops, GradientStop{Offset: offset, Color: color})
	}
	return gradient
}

func buildSVGShapes(node *svgNode, inherited svgStyle, parentMatrix Matrix, gradients map[string]*svgGradient, svg *SVG) {
	style := inherited
	applySVGPresentation(node, gradients, &style)
	matrix := parentMatrix
	if value, ok := node.attr("transform"); ok {
		matrix = composeSVGMatrices(matrix, parseSVGTransform(value))
	}
	for i := range node.children {
		child := &node.children[i]
		switch child.name.Local {
		case "svg", "g":
			buildSVGShapes(child, style, matrix, gradients, svg)
		case "path", "rect", "circle", "ellipse", "line", "polyline", "polygon":
			shapeStyle := style
			applySVGPresentation(child, gradients, &shapeStyle)
			shapeMatrix := matrix
			if value, ok := child.attr("transform"); ok {
				shapeMatrix = composeSVGMatrices(matrix, parseSVGTransform(value))
			}
			if path := parseSVGShape(child); path != nil && !path.IsEmpty() {
				svg.shapes = append(svg.shapes, svgShape{path: path, style: shapeStyle, matrix: shapeMatrix})
			}
		}
	}
}

func applySVGPresentation(node *svgNode, gradients map[string]*svgGradient, style *svgStyle) {
	for _, a := range node.attrs {
		applySVGProperty(gradients, style, a.Name.Local, a.Value)
	}
	// CSS declarations override presentation attributes.
	if raw, ok := node.attr("style"); ok {
		for _, declaration := range strings.Split(raw, ";") {
			name, value, ok := strings.Cut(declaration, ":")
			if !ok {
				continue
			}
			applySVGProperty(gradients, style, strings.TrimSpace(name), strings.TrimSpace(value))
		}
	}
}

func applySVGProperty(gradients map[string]*svgGradient, style *svgStyle, name, value string) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "fill":
		style.fill = parseSVGBrush(value, gradients, style.fill)
	case "stroke":
		style.stroke = parseSVGBrush(value, gradients, style.stroke)
	case "stroke-width":
		style.strokeWidth = parseSVGNumber(value)
	case "fill-opacity":
		style.fillOpacity = parseSVGOpacity(value)
	case "stroke-opacity":
		style.strokeOpacity = parseSVGOpacity(value)
	case "opacity":
		style.opacity *= parseSVGOpacity(value)
	case "stroke-linecap":
		style.lineCap = parseSVGLineCap(value)
	case "stroke-linejoin":
		style.lineJoin = parseSVGLineJoin(value)
	}
}

func parseSVGBrush(value string, gradients map[string]*svgGradient, previous svgBrush) svgBrush {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	if lower == "none" {
		return svgBrush{none: true}
	}
	if lower == "currentcolor" {
		return svgBrush{current: true}
	}
	if strings.HasPrefix(lower, "url(") && strings.HasSuffix(lower, ")") {
		id := strings.TrimSpace(value[4 : len(value)-1])
		id = strings.TrimPrefix(id, "#")
		if gradient, ok := gradients[id]; ok {
			return svgBrush{gradient: gradient}
		}
		return svgBrush{none: true}
	}
	return svgBrush{color: parseSVGColorValue(value, previous.color)}
}

func parseSVGShape(node *svgNode) *Path {
	switch node.name.Local {
	case "path":
		return parseSVGPathData(attrOr(node, "d", ""))
	case "rect":
		x := parseSVGNumber(attrOr(node, "x", "0"))
		y := parseSVGNumber(attrOr(node, "y", "0"))
		width := parseSVGNumber(attrOr(node, "width", "0"))
		height := parseSVGNumber(attrOr(node, "height", "0"))
		if width <= 0 || height <= 0 {
			return nil
		}
		radius := parseSVGNumber(attrOr(node, "rx", "0"))
		if ry, ok := node.attr("ry"); ok && radius <= 0 {
			radius = parseSVGNumber(ry)
		}
		if radius > 0 {
			return NewPath().AddRoundRect(Rect{Left: x, Top: y, Right: x + width, Bottom: y + height}, radius)
		}
		return NewPath().AddRect(Rect{Left: x, Top: y, Right: x + width, Bottom: y + height})
	case "circle":
		cx := parseSVGNumber(attrOr(node, "cx", "0"))
		cy := parseSVGNumber(attrOr(node, "cy", "0"))
		r := parseSVGNumber(attrOr(node, "r", "0"))
		if r <= 0 {
			return nil
		}
		return NewPath().AddCircle(cx, cy, r)
	case "ellipse":
		cx := parseSVGNumber(attrOr(node, "cx", "0"))
		cy := parseSVGNumber(attrOr(node, "cy", "0"))
		rx := parseSVGNumber(attrOr(node, "rx", "0"))
		ry := parseSVGNumber(attrOr(node, "ry", "0"))
		if rx <= 0 || ry <= 0 {
			return nil
		}
		return NewPath().AddEllipse(cx, cy, rx, ry)
	case "line":
		x1 := parseSVGNumber(attrOr(node, "x1", "0"))
		y1 := parseSVGNumber(attrOr(node, "y1", "0"))
		x2 := parseSVGNumber(attrOr(node, "x2", "0"))
		y2 := parseSVGNumber(attrOr(node, "y2", "0"))
		return NewPath().MoveTo(x1, y1).LineTo(x2, y2)
	case "polyline", "polygon":
		points := parseSVGPoints(attrOr(node, "points", ""))
		if len(points) < 2 {
			return nil
		}
		path := NewPath().MoveTo(points[0].X, points[0].Y)
		for _, point := range points[1:] {
			path.LineTo(point.X, point.Y)
		}
		if node.name.Local == "polygon" {
			path.Close()
		}
		return path
	}
	return nil
}

// Draw renders the SVG into rect. current is used for currentColor. scale is
