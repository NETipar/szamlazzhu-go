package szamlazzhu

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
)

const xmlHeader = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// xmlWriter writes an XML document element by element, in the order of the
// calls. The szamlazz.hu XSDs fix the order of the elements, so the order of
// the calls is part of the wire format.
type xmlWriter struct {
	out   bytes.Buffer
	depth int
	// invalid is the first element whose value held something that XML 1.0
	// forbids.
	invalid string
}

// document returns the document of a schema whose XSD szamlazz.hu publishes
// under directory.
func document(schema, directory string, children func(x *xmlWriter)) ([]byte, error) {
	const base = "http://www.szamlazz.hu/"

	x := &xmlWriter{}
	x.out.WriteString(xmlHeader)
	// The namespace and the schema location differ by the szamla/ segment, as
	// in the SDK.
	x.out.WriteString(`<` + schema + ` xmlns="` + base + schema + `"` +
		` xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"` +
		` xsi:schemaLocation="` + base + `szamla/` + schema + ` ` + base + `szamla/docs/xsds/` + directory + `/` + schema + `.xsd">`)
	x.root(schema, children)

	if x.invalid != "" {
		return nil, &InvalidXMLError{Element: x.invalid}
	}

	return x.out.Bytes(), nil
}

// plainDocument returns a document that follows no schema. Its values must be
// [printable].
func plainDocument(root string, children func(x *xmlWriter)) []byte {
	x := &xmlWriter{}
	x.out.WriteString(xmlHeader + `<` + root + `>`)
	x.root(root, children)

	return x.out.Bytes()
}

// root writes the children of the opened root element, and closes the root.
func (x *xmlWriter) root(name string, children func(x *xmlWriter)) {
	x.depth = 1
	children(x)
	x.out.WriteString("\n</" + name + ">\n")
}

// element writes an element that holds the elements children writes. Without
// any, it collapses to <name/>.
func (x *xmlWriter) element(name string, children func()) {
	x.line()
	start := x.out.Len()
	x.out.WriteString("<" + name + ">")
	opened := x.out.Len()

	x.depth++
	children()
	x.depth--

	if x.out.Len() == opened {
		x.out.Truncate(start)
		x.out.WriteString("<" + name + "/>")

		return
	}
	x.line()
	x.out.WriteString("</" + name + ">")
}

// text writes an element that holds value. An empty one collapses to <name/>.
func (x *xmlWriter) text(name, value string) {
	if x.invalid == "" && (!utf8.ValidString(value) || strings.ContainsFunc(value, isForbidden)) {
		x.invalid = name
	}

	x.line()
	if value == "" {
		x.out.WriteString("<" + name + "/>")

		return
	}
	x.out.WriteString("<" + name + ">" + escaper.Replace(value) + "</" + name + ">")
}

// optional writes the element only when it has a value.
func (x *xmlWriter) optional(name, value string) {
	if value != "" {
		x.text(name, value)
	}
}

// boolean writes the element as true or false.
func (x *xmlWriter) boolean(name string, value bool) {
	x.text(name, strconv.FormatBool(value))
}

// flag writes the element as true only when it is set.
func (x *xmlWriter) flag(name string, set bool) {
	if set {
		x.boolean(name, true)
	}
}

// optionalBoolean writes the element only when it has a value.
func (x *xmlWriter) optionalBoolean(name string, value *bool) {
	if value != nil {
		x.boolean(name, *value)
	}
}

// optionalInt writes the element only when it has a value.
func (x *xmlWriter) optionalInt(name string, value *int) {
	if value != nil {
		x.text(name, strconv.Itoa(*value))
	}
}

// date writes the element only when it has a value.
func (x *xmlWriter) date(name string, value date.Date) {
	if !value.IsZero() {
		x.text(name, value.String())
	}
}

// amount writes the element with the amount as plain digits, empty when the
// amount is unset.
func (x *xmlWriter) amount(name string, value numeric.Decimal) {
	x.text(name, plain(value))
}

// money writes a paid amount with two decimals. A zero amount is not sent.
func (x *xmlWriter) money(name string, value numeric.Decimal) {
	if !value.IsZero() {
		x.text(name, value.Round(2).String())
	}
}

// line starts a new line at the current depth.
func (x *xmlWriter) line() {
	x.out.WriteString("\n" + strings.Repeat("  ", x.depth))
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// isUnset reports whether nothing was assigned to an amount. A zero amount
// that was assigned, such as numeric.FromInt(0), is not unset.
func isUnset(value numeric.Decimal) bool {
	return value == numeric.Decimal{}
}

// plain formats an amount as digits without trailing zeros, the way the PHP
// package sends its floats. An unset amount is empty text.
func plain(value numeric.Decimal) string {
	if isUnset(value) {
		return ""
	}
	text := value.String()
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}

	return text
}

// isForbidden reports whether XML 1.0 forbids the character in a document.
func isForbidden(char rune) bool {
	switch char {
	case '\t', '\n', '\r':
		return false
	case '\uFFFE', '\uFFFF':
		return true
	}

	return char < ' '
}

// printable returns text without what XML 1.0 forbids.
func printable(text string) string {
	return strings.Map(func(char rune) rune {
		if isForbidden(char) {
			return -1
		}

		return char
	}, strings.ToValidUTF8(text, "\uFFFD"))
}

// xmlNode is an element of an answer, by its local name: szamlazz.hu and the
// tax authority use their own namespaces and prefixes.
type xmlNode struct {
	name     string
	value    []byte
	children []*xmlNode
}

// parseXML reads a well-formed document.
func parseXML(body []byte) (*xmlNode, error) {
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(body, []byte("\uFEFF"))))

	var root *xmlNode
	var open []*xmlNode
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, &ResponseXMLError{Err: err}
		}

		switch token := token.(type) {
		case xml.StartElement:
			node := &xmlNode{name: token.Name.Local}
			switch {
			case len(open) > 0:
				parent := open[len(open)-1]
				parent.children = append(parent.children, node)
			case root != nil:
				return nil, &ResponseXMLError{Err: errors.New("the document has more than one root element")}
			default:
				root = node
			}
			open = append(open, node)
		case xml.EndElement:
			open = open[:len(open)-1]
		case xml.CharData:
			if len(open) > 0 {
				node := open[len(open)-1]
				node.value = append(node.value, token...)
			} else if len(bytes.TrimSpace(token)) > 0 {
				// encoding/xml takes text outside the root element.
				return nil, &ResponseXMLError{Err: errors.New("the document has text outside its root element")}
			}
		}
	}
	if root == nil {
		return nil, &ResponseXMLError{Err: errors.New("the document has no root element")}
	}

	return root, nil
}

// child returns the first child element with the given name, or nil. It may be
// called on a nil node.
func (n *xmlNode) child(name string) *xmlNode {
	if n == nil {
		return nil
	}
	for _, child := range n.children {
		if child.name == name {
			return child
		}
	}

	return nil
}

// text returns the trimmed text of the child element with the given name, or
// empty text when there is none. It may be called on a nil node.
func (n *xmlNode) text(name string) string {
	child := n.child(name)
	if child == nil {
		return ""
	}

	return string(bytes.TrimSpace(child.value))
}

// find returns the first element with the given name, n itself included, or
// nil.
func (n *xmlNode) find(name string) *xmlNode {
	if n.name == name {
		return n
	}
	for _, child := range n.children {
		if found := child.find(name); found != nil {
			return found
		}
	}

	return nil
}
