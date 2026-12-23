package view

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// TreeXML returns an indented XML representation of v and its attached
// descendants. The output describes the current runtime view tree, including
// live text, state, layout parameters and bounds; it is not a copy of the
// layout resource used to create the views.
func TreeXML(v ViewRef) string {
	if v == nil || v.BaseView() == nil {
		return ""
	}

	var out bytes.Buffer
	encoder := xml.NewEncoder(&out)
	encoder.Indent("", "  ")
	_ = encoder.EncodeToken(xml.ProcInst{
		Target: "xml",
		Inst:   []byte(`version="1.0" encoding="UTF-8"`),
	})
	out.WriteByte('\n')
	writeXMLView(encoder, v.BaseView())
	_ = encoder.Flush()
	out.WriteByte('\n')
	return out.String()
}

func writeXMLView(encoder *xml.Encoder, v *View) {
	if encoder == nil || v == nil {
		return
	}

	tag := v.GetTag()
	element := xmlElementName(tag)
	attrs := xmlViewAttributes(v)
	if element != tag && tag != "" {
		attrs = append(attrs, xmlAttrValue("runtime_tag", tag))
	}
	start := xml.StartElement{Name: xml.Name{Local: element}, Attr: attrs}
	_ = encoder.EncodeToken(start)
	for _, child := range v.children {
		writeXMLView(encoder, child)
	}
	_ = encoder.EncodeToken(start.End())
}

func xmlViewAttributes(v *View) []xml.Attr {
	attrs := make([]xml.Attr, 0, 16)
	add := func(name, value string) {
		if value != "" {
			attrs = append(attrs, xmlAttrValue(name, value))
		}
	}
	if v.id != NoID {
		add("id", strconv.Itoa(v.id))
	}
	if value := xmlLayoutDimension(v.lp.Width, v.lp.WidthLength); value != "" {
		add("layout_width", value)
	}
	if value := xmlLayoutDimension(v.lp.Height, v.lp.HeightLength); value != "" {
		add("layout_height", value)
	}
	if value := xmlDimensionValue(v.minWidthLength, v.minWidth); value != "" {
		add("minWidth", value)
	}
	if value := xmlDimensionValue(v.minHeightLength, v.minHeight); value != "" {
		add("minHeight", value)
	}
	if value := xmlDimensionValue(v.maxWidthLength, v.maxWidth); value != "" {
		add("maxWidth", value)
	}
	if value := xmlDimensionValue(v.maxHeightLength, v.maxHeight); value != "" {
		add("maxHeight", value)
	}
	if v.aspectRatio > 0 {
		add("aspectRatio", formatXMLFloat(v.aspectRatio))
	}
	if gravity := xmlGravity(v.lp.Gravity); gravity != "" {
		add("layout_gravity", gravity)
	}
	if v.lp.Weight != 0 {
		add("layout_weight", formatXMLFloat(v.lp.Weight))
	}
	if margins := v.lp.Margins; margins != (Insets{}) {
		add("layout_margin", fmt.Sprintf(
			"%s %s %s %s",
			formatXMLFloat(margins.Left),
			formatXMLFloat(margins.Top),
			formatXMLFloat(margins.Right),
			formatXMLFloat(margins.Bottom),
		))
	}
	if v.lp.Position != PositionFlow {
		add("layout_position", xmlPositionMode(v.lp.Position))
	}
	if length := v.lp.PositionOffsets.Left; length.isSet() {
		add("layout_left", xmlLength(length))
	}
	if length := v.lp.PositionOffsets.Top; length.isSet() {
		add("layout_top", xmlLength(length))
	}
	if length := v.lp.PositionOffsets.Right; length.isSet() {
		add("layout_right", xmlLength(length))
	}
	if length := v.lp.PositionOffsets.Bottom; length.isSet() {
		add("layout_bottom", xmlLength(length))
	}
	if v.lp.LayerOrder != 0 {
		add("layout_layer", strconv.Itoa(v.lp.LayerOrder))
	}
	if v.lp.ArrangementOrder != 0 {
		add("layout_order", strconv.Itoa(v.lp.ArrangementOrder))
	}
	if v.lp.PositionArea {
		add("layout_positionArea", "true")
	}
	if v.bounds != (Rect{}) || v.measured {
		add("runtime_bounds", fmt.Sprintf(
			"%s,%s %sx%s",
			formatXMLFloat(v.bounds.Left),
			formatXMLFloat(v.bounds.Top),
			formatXMLFloat(v.bounds.Width()),
			formatXMLFloat(v.bounds.Height()),
		))
	}
	if v.visibility != Visible {
		add("visibility", xmlVisibility(v.visibility))
	}
	if !v.enabled {
		add("enabled", "false")
	}
	if v.clickable {
		add("clickable", "true")
	}
	if v.focusable {
		add("focusable", "true")
	}
	if v.pointerTransparent {
		add("pointer_transparent", "true")
	}
	if v.selected {
		add("selected", "true")
	}
	if v.pressed {
		add("pressed", "true")
	}
	if v.hovered {
		add("hovered", "true")
	}
	if v.root != nil && v.root.focus == v {
		add("focused", "true")
	}
	if v.invalid {
		add("invalid", "true")
	}
	if v.readOnly {
		add("read_only", "true")
	}
	if v.loading {
		add("loading", "true")
	}
	if v.bgSet {
		add("background", xmlColor(v.bg))
	}
	if len(v.contentFilters) > 0 {
		add("filter", formatFilterList(v.contentFilters))
	}
	if len(v.backdropFilters) > 0 {
		add("backdropFilter", formatFilterList(v.backdropFilters))
	}
	if v.textColor.A != 0 {
		add("text_color", xmlColor(v.textColor))
	}
	if v.fontWeight != 0 && v.fontWeight != 400 {
		add("fontWeight", strconv.Itoa(v.fontWeight))
	}
	if families := v.localFontFamilyList(); len(families) > 0 {
		add("fontFamily", strings.Join(families, ", "))
	}
	if v.italic {
		add("italic", "true")
	}
	if v.underline {
		add("underline", "true")
	}
	if v.strikeThrough {
		add("strikeThrough", "true")
	}
	if v.lineHeight > 0 {
		add("lineHeight", formatXMLFloat(v.lineHeight)+"dp")
	}
	if v.lineHeightMultiplier > 0 {
		add("lineHeightMultiplier", formatXMLFloat(v.lineHeightMultiplier))
	}
	if v.letterSpacing != 0 {
		add("letterSpacing", formatXMLFloat(v.letterSpacing)+"dp")
	}
	if widget := inflatedTextView(v); widget != nil {
		switch widget.wrapMode {
		case TextWrapWords:
			add("textWrap", "words")
		case TextWrapAnywhere:
			add("textWrap", "anywhere")
		case TextWrapWholeWords:
			add("textWrap", "whole-words")
		}
		if widget.whitespaceMode == TextWhitespaceNormal {
			add("whitespaceMode", "normal")
		}
		if widget.maxLines > 0 {
			add("maxLines", strconv.Itoa(widget.maxLines))
		}
		if widget.overflowMode != TextOverflowClip {
			add("textOverflow", "ellipsis")
		}
		switch widget.textTransform {
		case TextTransformUppercase:
			add("textTransform", "uppercase")
		case TextTransformLowercase:
			add("textTransform", "lowercase")
		case TextTransformTitle:
			add("textTransform", "title")
		}
		switch widget.verticalAlign {
		case TextVerticalTop:
			add("textVerticalAlign", "top")
		case TextVerticalBottom:
			add("textVerticalAlign", "bottom")
		}
		if len(widget.shadows) > 0 {
			shadow := widget.shadows[0]
			add("textShadow", fmt.Sprintf(
				"%sdp %sdp %sdp %s",
				formatXMLFloat(shadow.OffsetX),
				formatXMLFloat(shadow.OffsetY),
				formatXMLFloat(shadow.Blur),
				xmlColor(shadow.Color),
			))
		}
	}
	if v.contentDescription != "" {
		add("content_description", v.contentDescription)
	}
	if v.tooltip != "" {
		add("tooltip", v.tooltip)
	}
	if scroll, ok := v.content.(*ScrollView); ok && scroll != nil {
		add("scrollAxes", xmlScrollAxes(scroll.region.Axes()))
		add("scrollStep", formatXMLFloat(scroll.region.step)+"dp")
		add("scrollPan", strconv.FormatBool(scroll.panEnabled))
		physics := scroll.region.Physics()
		add("scrollInertia", strconv.FormatBool(physics.Inertia))
		add("scrollDeceleration", formatXMLFloat(physics.Deceleration))
		add("scrollFlingMin", formatXMLFloat(physics.MinFlingVelocity)+"dp")
		add("scrollFlingMax", formatXMLFloat(physics.MaxFlingVelocity)+"dp")
		add("scrollSettle", physics.SettleDuration.String())
		add("scrollSnapInterval", formatXMLFloat(physics.SnapInterval)+"dp")
		add("scrollSnapX", formatXMLDimensions(physics.SnapPointsX))
		add("scrollSnapY", formatXMLDimensions(physics.SnapPointsY))
	}
	attrs = append(attrs, xmlWidgetAttributes(v.content)...)
	return attrs
}

func xmlWidgetAttributes(content any) []xml.Attr {
	attrs := make([]xml.Attr, 0, 6)
	add := func(name, value string) {
		if value != "" {
			attrs = append(attrs, xmlAttrValue(name, value))
		}
	}
	if text, ok := content.(interface{ GetText() string }); ok {
		value := text.GetText()
		if value != "" {
			add("text", value)
		}
	}
	if choice, ok := content.(interface{ IsChecked() bool }); ok {
		add("checked", strconv.FormatBool(choice.IsChecked()))
	}
	if value, ok := content.(interface{ Value() string }); ok {
		add("value", value.Value())
	}
	if value, ok := content.(interface{ Value() float32 }); ok {
		add("value", formatXMLFloat(value.Value()))
	}
	if selected, ok := content.(interface{ SelectedIndex() int }); ok {
		add("selected_index", strconv.Itoa(selected.SelectedIndex()))
	}
	switch content.(type) {
	case *Spinner:
		if selected, ok := content.(interface{ SelectedText() string }); ok {
			add("selected_text", selected.SelectedText())
		}
	case *ComboBox:
		if combo := content.(*ComboBox); combo != nil {
			add("open", strconv.FormatBool(combo.IsOpen()))
		}
	}
	return attrs
}

func xmlLayoutSize(size float32) string {
	switch size {
	case MatchParent:
		return "match_parent"
	case WrapContent:
		return "wrap_content"
	default:
		return formatXMLFloat(size) + "dp"
	}
}

func xmlLayoutDimension(size float32, length Length) string {
	if length.isSet() {
		return xmlLength(length)
	}
	return xmlLayoutSize(size)
}

func xmlDimensionValue(length Length, legacy float32) string {
	if length.isSet() {
		return xmlLength(length)
	}
	if legacy > 0 {
		return formatXMLFloat(legacy) + "dp"
	}
	return ""
}

func xmlLength(length Length) string {
	value := formatXMLFloat(length.Value)
	switch length.Unit {
	case LengthDIP:
		return value + "dp"
	case LengthPercent:
		return value + "%"
	case LengthWindowWidth:
		return value + "%ww"
	case LengthWindowHeight:
		return value + "%wh"
	default:
		return ""
	}
}

func xmlGravity(gravity Gravity) string {
	if gravity == 0 {
		return ""
	}
	parts := make([]string, 0, 4)
	if gravity&GravityTop != 0 {
		parts = append(parts, "top")
	}
	if gravity&GravityBottom != 0 {
		parts = append(parts, "bottom")
	}
	if gravity&GravityLeft != 0 {
		parts = append(parts, "left")
	}
	if gravity&GravityRight != 0 {
		parts = append(parts, "right")
	}
	if len(parts) == 0 {
		return strconv.Itoa(int(gravity))
	}
	return strings.Join(parts, "|")
}

func xmlVisibility(visibility Visibility) string {
	switch visibility {
	case Invisible:
		return "invisible"
	case Gone:
		return "gone"
	default:
		return "visible"
	}
}

func xmlPositionMode(mode PositionMode) string {
	switch mode {
	case PositionIndependent:
		return "independent"
	case PositionWindow:
		return "window"
	case PositionScrollClamped:
		return "scroll_clamped"
	default:
		return "flow"
	}
}

func xmlColor(color Color) string {
	return fmt.Sprintf("#%02X%02X%02X%02X", color.A, color.R, color.G, color.B)
}

func formatXMLFloat(value float32) string {
	return strconv.FormatFloat(float64(value), 'f', -1, 32)
}

func formatXMLDimensions(values []float32) string {
	parts := make([]string, len(values))
	for index, value := range values {
		parts[index] = formatXMLFloat(value) + "dp"
	}
	return strings.Join(parts, ";")
}

func xmlScrollAxes(axes ScrollAxes) string {
	switch axes {
	case 0:
		return "none"
	case ScrollAxisVertical:
		return "vertical"
	case ScrollAxisHorizontal:
		return "horizontal"
	default:
		return "both"
	}
}

func xmlAttrValue(name, value string) xml.Attr {
	return xml.Attr{Name: xml.Name{Local: name}, Value: value}
}

func xmlElementName(tag string) string {
	if tag == "" || strings.HasPrefix(strings.ToLower(tag), "xml") {
		return "View"
	}
	for index, r := range tag {
		if index == 0 {
			if r != '_' && !unicode.IsLetter(r) {
				return "View"
			}
			continue
		}
		if r != '_' && r != '-' && r != '.' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return "View"
		}
	}
	return tag
}
