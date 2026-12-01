package desktop

import (
	"github.com/Ericwyn/goto/internal/core"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
)

func TestBodyFormatPreservesPayload(t *testing.T) {
	for _, tc := range []struct{ kind, input, pretty, compact string }{
		{core.BodyJSON, `{"large":9007199254740993,"name":"中文 {{name}}"}`, "{\n  \"large\": 9007199254740993,\n  \"name\": \"中文 {{name}}\"\n}", `{"large":9007199254740993,"name":"中文 {{name}}"}`},
		{core.BodyXML, `<p:root xmlns:p="urn:demo"><p:a x='&amp;'>中文</p:a><b/></p:root>`, "<p:root xmlns:p=\"urn:demo\">\n  <p:a x='&amp;'>中文</p:a>\n  <b/>\n</p:root>", `<p:root xmlns:p="urn:demo"><p:a x='&amp;'>中文</p:a><b/></p:root>`},
		{core.BodyXML, `<p>Hello <b>world</b> !</p>`, `<p>Hello <b>world</b> !</p>`, `<p>Hello <b>world</b> !</p>`},
		{core.BodyXML, "<p xml:space=\"preserve\"> \n <b/> </p>", "<p xml:space=\"preserve\"> \n <b/> </p>", "<p xml:space=\"preserve\"> \n <b/> </p>"},
		{core.BodyXML, `<p><![CDATA[ a < b ]]></p>`, `<p><![CDATA[ a < b ]]></p>`, `<p><![CDATA[ a < b ]]></p>`},
		{core.BodyXML, `<p> </p>`, `<p> </p>`, `<p> </p>`},
	} {
		pretty, err := formatBodyText(tc.input, tc.kind, false)
		if err != nil || pretty != tc.pretty {
			t.Fatalf("format %s: %q err=%v want %q", tc.kind, pretty, err, tc.pretty)
		}
		compact, err := formatBodyText(pretty, tc.kind, true)
		if err != nil || compact != tc.compact {
			t.Fatalf("minify: %q err=%v want %q", compact, err, tc.compact)
		}
	}
	for _, tc := range []struct{ kind, input string }{{core.BodyJSON, `{"x":`}, {core.BodyXML, `<p>`}, {core.BodyXML, `<a/><b/>`}, {core.BodyText, `text`}} {
		if _, err := formatBodyText(tc.input, tc.kind, false); err == nil {
			t.Fatalf("invalid input accepted: %s", tc.input)
		}
	}
}

func TestBodyFormatActualButtonsAndUndo(t *testing.T) {
	for _, kind := range []string{core.BodyJSON, core.BodyXML} {
		a, tab := compactBodyFixture(t)
		bs := ensureBodyState(tab, a)
		bs.modeIdx = uiBodyModeIndex(kind)
		original := `{"value":123,"name":"中文"}`
		if kind == core.BodyXML {
			original = `<root><item>中文</item></root>`
		}
		*bs.activeInlineBufferPtr() = original
		bs.markMutated(tab)
		tt := ui.NewTester(a.View, 1400, 1000)
		tt.Advance(time.Second)
		ed := tab.bodyEditor
		if err := tt.Click("body-format"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tab.bodyEditor != ed || !strings.Contains(ed.Buffer.String(), "\n") || !tab.Dirty {
			t.Fatal("format failed or rebuilt editor")
		}
		if err := tt.Click("body-minify"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if ed.Buffer.String() != original {
			t.Fatalf("minified=%q", ed.Buffer.String())
		}
		if !ed.Buffer.Undo() {
			t.Fatal("no undo for minify")
		}
		tt.Frame()
		if !strings.Contains(ed.Buffer.String(), "\n") {
			t.Fatal("undo failed")
		}
		if !ed.Buffer.Undo() {
			t.Fatal("no undo for format")
		}
		tt.Frame()
		if ed.Buffer.String() != original {
			t.Fatal("undo did not restore payload")
		}
		bs.textSource = bodySourceProjectFile
		tt.Frame()
		before := *bs.activeInlineBufferPtr()
		if err := tt.Click("body-format"); err != nil {
			t.Fatal(err)
		}
		if *bs.activeInlineBufferPtr() != before {
			t.Fatal("file source modified")
		}
	}
}

func TestBodyFormatInvalidInputLeavesDraftUntouched(t *testing.T) {
	a, tab := compactBodyFixture(t)
	bs := ensureBodyState(tab, a)
	bs.inlineJSON = `{"invalid":`
	bs.markMutated(tab)
	tt := ui.NewTester(a.View, 1200, 900)
	tt.Advance(time.Second)
	before := tab.bodyEditor.Buffer.String()
	tt.Click("body-format")
	tt.Frame()
	if tab.bodyEditor.Buffer.String() != before || bs.inlineJSON != before || a.status == "" {
		t.Fatal("invalid format lost draft or error")
	}
}

func TestXMLFormattingStableWithWhitespaceLeafAndComments(t *testing.T) {
	for _, input := range []string{`<root><leaf> </leaf><a/></root>`, `<?xml version="1.0"?><root><!-- keep --><a/></root>`, `<root><![CDATA[  ]]><a/></root>`} {
		once, err := formatXMLBody(input, false)
		if err != nil {
			t.Fatal(err)
		}
		twice, err := formatXMLBody(once, false)
		if err != nil || once != twice {
			t.Fatalf("unstable XML format: %q -> %q err=%v", once, twice, err)
		}
		compact, err := formatXMLBody(once, true)
		if err != nil || compact != input {
			t.Fatalf("XML tokens changed: %q -> %q err=%v", input, compact, err)
		}
	}
}
