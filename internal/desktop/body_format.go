package desktop

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/egoist/mygo/ui/editor"

	"github.com/Ericwyn/goto/internal/core"
)

func formatBodyText(value, kind string, compact bool) (string, error) {
	if kind == core.BodyJSON {
		var out bytes.Buffer
		var err error
		if compact {
			err = json.Compact(&out, []byte(value))
		} else {
			err = json.Indent(&out, []byte(value), "", "  ")
		}
		return out.String(), err
	}
	if kind != core.BodyXML {
		return "", fmt.Errorf("formatting supports JSON / XML only")
	}
	return formatXMLBody(value, compact)
}

// Keep original token bytes, including namespace prefixes, entities, CDATA,
// comments and attribute spelling. Re-encoding xml.Token can rewrite namespaces.
// Only element-only whitespace is layout; mixed content and xml:space preserve
// are data and must survive both operations unchanged.
func formatXMLBody(value string, compact bool) (string, error) {
	type element struct{ mixed, preserve, children bool }
	type piece struct {
		raw           string
		parent, depth int
		space, markup bool
	}
	elements := []element{{children: true}}
	stack := []int{0}
	var pieces []piece
	d := xml.NewDecoder(strings.NewReader(value))
	roots := 0
	for {
		before := d.InputOffset()
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		raw := value[before:d.InputOffset()]
		parent := stack[len(stack)-1]
		depth := len(stack) - 1
		switch t := token.(type) {
		case xml.StartElement:
			if len(stack) > 512 {
				return "", fmt.Errorf("XML nesting is too deep")
			}
			elements[parent].children = true
			if len(stack) == 1 {
				roots++
			}
			preserve := elements[parent].preserve
			for _, attr := range t.Attr {
				if attr.Name.Space == "http://www.w3.org/XML/1998/namespace" && attr.Name.Local == "space" {
					preserve = attr.Value == "preserve"
				}
			}
			pieces = append(pieces, piece{raw: raw, parent: parent, depth: depth, markup: true})
			elements = append(elements, element{preserve: preserve})
			stack = append(stack, len(elements)-1)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
			// A self-closing tag produces an empty end token; don't insert a newline.
			if raw != "" {
				pieces = append(pieces, piece{raw: raw, parent: parent, depth: depth - 1, markup: true})
			}
		case xml.CharData:
			whitespace := strings.TrimSpace(string(t)) == "" && !strings.HasPrefix(raw, "<![CDATA[")
			if !whitespace {
				elements[parent].mixed = true
			}
			if len(stack) == 1 && !whitespace {
				return "", fmt.Errorf("text outside XML root")
			}
			pieces = append(pieces, piece{raw: raw, parent: parent, depth: depth, space: whitespace})
		default:
			pieces = append(pieces, piece{raw: raw, parent: parent, depth: depth, markup: true})
		}
	}
	if roots != 1 || len(stack) != 1 {
		return "", fmt.Errorf("XML requires one root element")
	}
	var out strings.Builder
	previousMarkup := false
	previousParent := 0
	for _, part := range pieces {
		node := elements[part.parent]
		if part.space && node.children && !node.mixed && !node.preserve {
			continue
		}
		previous := elements[previousParent]
		if !compact && part.markup && !node.mixed && !node.preserve && out.Len() > 0 && (previousMarkup || previousParent != part.parent && !previous.mixed && !previous.preserve) {
			out.WriteByte('\n')
			out.WriteString(strings.Repeat("  ", part.depth))
		}
		out.WriteString(part.raw)
		previousMarkup = part.markup
		previousParent = part.parent
	}
	return out.String(), nil
}

func (a *App) transformInlineBody(tab *Tab, bs *tabBodyState, compact bool) {
	if bs == nil || bs.textSource != bodySourceInline {
		return
	}
	source := *bs.activeInlineBufferPtr()
	if tab.bodyEditor != nil && bs.builtEditorKey == bs.currentKind() {
		source = tab.bodyEditor.Buffer.String()
	}
	transformed, err := formatBodyText(source, bs.currentKind(), compact)
	if err != nil {
		a.status = err.Error()
		return
	}
	if transformed == source {
		return
	}
	if tab.bodyEditor != nil && bs.builtEditorKey == bs.currentKind() {
		tab.bodyEditor.Buffer.Edit(editor.Edit{Start: 0, End: len(source), Text: transformed})
		tab.bodyEditor.Select(0, 0)
	}
	*bs.activeInlineBufferPtr() = transformed
	bs.markMutated(tab)
	a.status = ""
}
