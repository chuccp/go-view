package view

import (
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
)

// SVG is a parsed SVG document. It supports the subset used by interface
// icons: paths, rect, circle, ellipse, line, polyline, polygon, groups,
// linear gradients, currentColor, fill/stroke opacity and line caps/joins.
type SVG struct {
	Width   float32
	Height  float32
	ViewBox Rect
	shapes  []svgShape
}

type svgNode struct {
	name     xml.Name
	attrs    []xml.Attr
	children []svgNode
	text     string
}

func (n svgNode) attr(name string) (string, bool) {
	for _, a := range n.attrs {
		if a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

// ParseSVG parses an SVG document.
func ParseSVG(data []byte) (*SVG, error) {
	decoder := xml.NewDecoder(strings.NewReader(string(data)))
	var root *svgNode
	for {
		token, err := decoder.Token()
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return nil, fmt.Errorf("svg: %w", err)
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		node, err := decodeSVGNode(decoder, start)
		if err != nil {
			return nil, err
		}
		root = &node
		break
	}
	if root == nil || root.name.Local != "svg" {
		return nil, errors.New("svg: missing <svg> root")
	}
	return buildSVG(root)
}

// MustParseSVG is ParseSVG for constant assets; it panics on invalid input.
func MustParseSVG(data []byte) *SVG {
	svg, err := ParseSVG(data)
	if err != nil {
		panic(err)
	}
	return svg
}

func decodeSVGNode(decoder *xml.Decoder, start xml.StartElement) (svgNode, error) {
	node := svgNode{name: start.Name, attrs: start.Attr}
	var text strings.Builder
	for {
		token, err := decoder.Token()
		if err != nil {
			return node, fmt.Errorf("svg: %w", err)
		}
		switch value := token.(type) {
		case xml.StartElement:
			child, err := decodeSVGNode(decoder, value)
			if err != nil {
				return node, err
			}
			node.children = append(node.children, child)
		case xml.EndElement:
			node.text = text.String()
			return node, nil
		case xml.CharData:
			text.Write(value)
		}
	}
}

// the device pixel ratio for the software rasterizer.
// currentColor unless SetColor overrides it.
