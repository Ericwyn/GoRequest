package desktop

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/egoist/mygo/ui"
)

func TestAutomaticContentTypePreviewAndToggle(t *testing.T) {
	for _, kind := range []string{core.BodyJSON, core.BodyXML, core.BodyText, core.BodyURLEncoded} {
		a, tab := compactBodyFixture(t)
		tab.HeaderRows = []*KVRow{newBlankRow()}
		bs := ensureBodyState(tab, a)
		bs.modeIdx = uiBodyModeIndex(kind)
		bs.inlineXML = "<root/>"
		bs.inlineText = "hello"
		bs.markMutated(tab)
		tab.Section = 2
		tt := ui.NewTester(a.View, 1300, 1000)
		tt.Advance(time.Second)
		if err := tt.Click("auto-headers-summary"); err != nil {
			t.Fatal(err)
		}
		expected := map[string]string{core.BodyJSON: "application/json", core.BodyXML: "application/xml", core.BodyText: "text/plain; charset=utf-8", core.BodyURLEncoded: "application/x-www-form-urlencoded"}[kind]
		if !tt.HasText(expected) {
			t.Fatalf("%s content type missing: %v", kind, tt.Texts())
		}
		if err := tt.Click("auto-header:Content-Type"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("auto-headers-done"); err != nil {
			t.Fatal(err)
		}
		_, plan, err := a.buildTabPlan(context.Background(), tab)
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range plan.Headers {
			if strings.EqualFold(h[0], "Content-Type") {
				t.Fatal("disabled automatic Content-Type still planned")
			}
		}
		if err := a.ps.saveTab(tab); err != nil {
			t.Fatal(err)
		}
		disk, err := core.OpenProject(a.ps.root)
		if err != nil {
			t.Fatal(err)
		}
		if !core.AutoHeaderDisabled(disk.Requests[tab.Entry.Request.ID].Request.HTTP.DisabledAutoHeaders, "Content-Type") {
			t.Fatal("policy not persisted")
		}
	}
}

func TestCompactResponseControlsMatchBodySource(t *testing.T) {
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		for _, zoom := range []float32{1, 1.3, 2} {
			a, tab := compactBodyFixture(t)
			a.mgr.cfg.cfg.Language = string(lang)
			a.mgr.cfg.cfg.InterfaceScale = zoom
			tab.Resp = &core.ExecResult{Status: 200, Proto: "HTTP/2.0", Body: []byte(`{"ok":true}`), Pretty: `{"ok":true}`, BodySize: 11}
			tt := ui.NewTester(a.View, 1800, 1200)
			tt.Advance(time.Second)
			source, _ := tt.Find("body-source-select")
			body, _ := tt.Find("response-section-select")
			if body.H > source.H+.5 {
				t.Fatalf("response segment not compact: body=%+v source=%+v", body, source)
			}
			if err := tt.Click(a.networkMsg().NetworkSection); err != nil {
				t.Fatal(err)
			}
			network, ok := tt.Find(a.networkMsg().NetworkBtn)
			if !ok || network.H > source.H+.5 {
				t.Fatalf("network action oversized: %+v", network)
			}
		}
	}
}

func TestResponseBodyRefinementPreviews(t *testing.T) {
	out := os.Getenv("PREVIEW_OUT")
	if out == "" {
		t.Skip("set PREVIEW_OUT for native renders")
	}
	for _, dark := range []bool{false, true} {
		a, tab := headerLayoutFixture(t)
		a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
		a.mgr.cfg.cfg.Appearance = "Light"
		if dark {
			a.mgr.cfg.cfg.Appearance = "Dark"
		}
		a.mgr.cfg.cfg.InterfaceScale = 1.3
		tab.Resp = &core.ExecResult{Status: 200, Proto: "HTTP/2.0", Body: []byte(`{"ok":true}`), Pretty: "{\n  \"ok\": true\n}", BodySize: 11}
		tt := ui.NewTester(a.View, 1500, 1050)
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("headers-response-dark%v.png", dark))
		if err := tt.Click("auto-headers-summary"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("content-type-dark%v.png", dark))
		tt.Click("auto-headers-done")
		tab.Section = 3
		tt.Frame()
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("body-tools-dark%v.png", dark))
		tt.Click(a.networkMsg().NetworkSection)
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("network-dark%v.png", dark))
	}
}

func TestContentTypePreviewAvailableForIncompleteBody(t *testing.T) {
	a, tab := compactBodyFixture(t)
	bs := ensureBodyState(tab, a)
	bs.inlineJSON = `{"unfinished":`
	bs.markMutated(tab)
	found := false
	for _, h := range a.autoHeaderValues(tab) {
		if h[0] == "Content-Type" {
			found = h[1] == "application/json"
		}
	}
	if !found {
		t.Fatal("body type should be known before JSON validates")
	}
}
