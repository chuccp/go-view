package view

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

type xmlAttr struct {
	name  string
	value string
}

type xmlNode struct {
	tag      string
	attrs    []xmlAttr
	children []*xmlNode
	text     string
	source   string
	line     int
	column   int
}

func (n *xmlNode) attr(name string) (string, bool) {
	if n == nil {
		return "", false
	}
	for _, a := range n.attrs {
		if a.name == name {
			return a.value, true
		}
	}
	return "", false
}

func (n *xmlNode) hasAttr(name string) bool {
	_, ok := n.attr(name)
	return ok
}

func (n *xmlNode) where() string {
	if n == nil {
		return ""
	}
	return fmt.Sprintf("%s:%d:%d", n.source, n.line, n.column)
}

func (n *xmlNode) errorf(format string, args ...any) error {
	return fmt.Errorf("view: %s: %s", n.where(), fmt.Sprintf(format, args...))
}

// parseXMLTree parses one XML document into a strict node tree. Text is kept
// on the node so values files can read element contents; layout inflation
// rejects non-whitespace text.
func parseXMLTree(data []byte, source string) (*xmlNode, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true

	var root *xmlNode
	var stack []*xmlNode

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("view: %s: %w", source, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			line, col := dec.InputPos()
			n := &xmlNode{
				tag:    t.Name.Local,
				source: source,
				line:   line,
				column: col,
			}
			if t.Name.Space != "" {
				return nil, n.errorf("namespaces are not supported: <%s>", t.Name.Local)
			}
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" {
					continue
				}
				if a.Name.Space != "" && a.Name.Space != "urn:go-view" {
					return nil, n.errorf("namespaced attribute %q is not supported", a.Name.Local)
				}
				if n.hasAttr(a.Name.Local) {
					return nil, n.errorf("duplicate attribute %q on <%s>", a.Name.Local, n.tag)
				}
				n.attrs = append(n.attrs, xmlAttr{name: a.Name.Local, value: a.Value})
			}
			if len(stack) == 0 {
				if root != nil {
					return nil, n.errorf("multiple root elements")
				}
				root = n
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, fmt.Errorf("view: %s: unexpected </%s>", source, t.Name.Local)
			}
			top := stack[len(stack)-1]
			if top.tag != t.Name.Local {
				return nil, top.errorf("mismatched closing tag </%s>", t.Name.Local)
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			text := string(t)
			if len(stack) == 0 {
				if strings.TrimSpace(text) != "" {
					return nil, fmt.Errorf("view: %s: text outside the root element", source)
				}
				continue
			}
			stack[len(stack)-1].text += text
		case xml.Comment, xml.ProcInst, xml.Directive:
			// Ignore comments, declarations and directives.
		}
	}

	if root == nil {
		return nil, fmt.Errorf("view: %s: empty XML document", source)
	}
	if len(stack) != 0 {
		return nil, stack[len(stack)-1].errorf("unclosed element <%s>", stack[len(stack)-1].tag)
	}
	return root, nil
}
