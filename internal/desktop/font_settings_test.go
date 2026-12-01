package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
	docmd "github.com/Ericwyn/goto/internal/markdown"
)

func installedTestFont(t *testing.T, mono bool) string {
	t.Helper()
	for _, family := range installedFontCatalog().families {
		if family.Monospaced == mono {
			return family.Name
		}
	}
	t.Skipf("no installed font (monospaced=%v) available", mono)
	return ""
}

func TestFontCatalogNormalizesAndPrioritizesMono(t *testing.T) {
	f := newFontCatalog([]ui.FontFamily{{Name: " Zeta "}, {Name: "Beta Mono", Monospaced: true}, {Name: "alpha"}, {Name: "ALPHA"}, {Name: ""}})
	if len(f.families) != 3 || f.resolve(" ALPHA ", "") != "alpha" || f.resolve("missing", "fallback") != "fallback" {
		t.Fatalf("bad catalog: %+v", f)
	}
	if got := f.choices(true, "Default"); !slices.Equal(got, []string{"Default", "Beta Mono", "alpha", "Zeta"}) {
		t.Fatalf("code choices: %v", got)
	}
	if got := f.choices(false, "Default"); !slices.Equal(got, []string{"Default", "alpha", "Beta Mono", "Zeta"}) {
		t.Fatalf("UI choices: %v", got)
	}
}

func TestFontConfigPersistenceFallbackAndSaveFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := newConfigStore(path)
	if cfg.interfaceFont() != "" || cfg.codeFont() != "monospace" {
		t.Fatal("old config defaults changed")
	}
	uiFont, codeFont := installedTestFont(t, false), installedTestFont(t, true)
	if err := cfg.setFontFamily(false, uiFont); err != nil {
		t.Fatal(err)
	}
	if err := cfg.setFontFamily(true, codeFont); err != nil {
		t.Fatal(err)
	}
	loaded := newConfigStore(path)
	if loaded.interfaceFont() != uiFont || loaded.codeFont() != codeFont {
		t.Fatal("fonts did not persist independently")
	}
	if err := cfg.setFontFamily(true, "missing-test-font-do-not-install"); err == nil || cfg.codeFont() != codeFont {
		t.Fatal("invalid family accepted or clobbered choice")
	}
	cfg.cfg.InterfaceFont = "uninstalled UI family"
	cfg.cfg.CodeFont = "uninstalled code family"
	if err := cfg.save(); err != nil {
		t.Fatal(err)
	}
	loaded = newConfigStore(path)
	if loaded.interfaceFont() != "" || loaded.codeFont() != "monospace" || loaded.cfg.CodeFont != "uninstalled code family" {
		t.Fatal("unavailable family fallback failed")
	}
	if err := loaded.setFontFamily(true, ""); err != nil {
		t.Fatal(err)
	}
	if newConfigStore(path).cfg.CodeFont != "" {
		t.Fatal("system default was not persisted")
	}
	// Invalid destination must not silently become a memory-only font choice.
	cfg.path = t.TempDir()
	before := cfg.cfg
	if err := cfg.setFontFamily(true, codeFont); err == nil || cfg.cfg.CodeFont != before.CodeFont {
		t.Fatal("font save failure was not rolled back")
	}
}

func TestFontSettingsActualComboboxSearchAndReset(t *testing.T) {
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		cfg := newConfigStore(filepath.Join(t.TempDir(), "config.json"))
		cfg.cfg.Language = string(lang)
		uiFont, codeFont := installedTestFont(t, false), installedTestFont(t, true)
		tt := ui.NewTester(func(c *ui.Context) {
			applyAppearance(c, cfg)
			ui.Column(c).Padding(16).Fill().Children(func() { fontSettingsGroup(c, uikit.PaletteFor(c.Theme()), cfg, func(s string) { t.Log(s) }) })
		}, 600, 700)
		choose := func(key, font string) {
			t.Helper()
			if err := tt.Click(key); err != nil {
				t.Fatal(err)
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type(font)
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
		}
		choose("interface-font-select", uiFont)
		if cfg.interfaceFont() != uiFont {
			t.Fatalf("UI font not selected: %q want %q texts=%v", cfg.interfaceFont(), uiFont, tt.Texts())
		}
		choose("code-font-select", codeFont)
		if cfg.codeFont() != codeFont {
			t.Fatalf("code font not selected: %q want %q", cfg.codeFont(), codeFont)
		}
		loaded := newConfigStore(cfg.path)
		if loaded.interfaceFont() != uiFont || loaded.codeFont() != codeFont {
			t.Fatal("combobox choices not saved")
		}
		choose("interface-font-select", fontMessagesFor(lang).Default)
		if cfg.interfaceFont() != "" || cfg.codeFont() != codeFont {
			t.Fatal("UI reset clobbered code preference")
		}
		// Typing a non-font and blurring is not a commit.
		if err := tt.Click("code-font-select"); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("no-such-font-test")
		tt.ClickAt(580, 680)
		tt.Frame()
		if cfg.codeFont() != codeFont {
			t.Fatal("unconfirmed query overwrote chosen font")
		}
		cfg.cfg.CodeFont = "uninstalled family test"
		tt.Frame()
		if !tt.HasText(fontMessagesFor(lang).Missing[:strings.Index(fontMessagesFor(lang).Missing, "%s")]) {
			t.Fatal("missing font warning not shown")
		}
		choose("code-font-select", fontMessagesFor(lang).Default)
		if cfg.cfg.CodeFont != "" || cfg.codeFont() != "monospace" {
			t.Fatal("unavailable font could not be reset through UI")
		}
	}
}

func TestFontSwitchPreservesEditorsAndTypography(t *testing.T) {
	a, tab := compactBodyFixture(t)
	codeFont := installedTestFont(t, true)
	uiFont := installedTestFont(t, false)
	tab.Resp = &core.ExecResult{Status: 200, Body: []byte(previewBody), Pretty: previewBody, BodySize: int64(len(previewBody))}
	tt := ui.NewTester(a.View, 1280, 900)
	tt.Advance(time.Second)
	body, response := tab.bodyEditor, tab.respEditor
	if body == nil || response == nil {
		t.Fatal("cached editors missing")
	}
	original := body.Buffer.String()
	body.Buffer.Edit(editor.Edit{Start: len(original), End: len(original), Text: "\n"})
	body.Select(2, 2)
	response.Select(3, 3)
	tab.Dirty = true
	if err := a.mgr.cfg.setFontFamily(false, uiFont); err != nil {
		t.Fatal(err)
	}
	if err := a.mgr.cfg.setFontFamily(true, codeFont); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tab.bodyEditor != body || tab.respEditor != response || body.Buffer.String() != original+"\n" || body.Cursor() != 2 || response.Cursor() != 3 || !tab.Dirty {
		t.Fatal("font switch rebuilt editor or lost edits/selection")
	}
	if body.Font.Family != codeFont || response.Font.Family != codeFont {
		t.Fatalf("code family not applied: body=%+v response=%+v", body.Font, response.Font)
	}
	th := a.docMarkdownTheme(&ui.Theme{Font: uiFont, FontSize: 14})
	if th.Font != uiFont || th.CodeFont != codeFont || a.docBlockFont(&ui.Theme{Font: uiFont, FontSize: 14}, docmd.CodeBlock, 0).Family != codeFont {
		t.Fatal("markdown code/prose families diverged")
	}
	ed := &editor.State{Buffer: editor.NewBuffer("keep"), Font: ui.Font{Weight: 600, Features: "liga"}}
	gen := a.themeGeneration()
	a.syncEditorTheme(ed, &gen, ui.LightTheme())
	d := &editor.DiffState{}
	a.syncDiffTheme(d, &gen, ui.LightTheme())
	ctrl := &fileSyncController{baseEditor: ed, diskEditor: &editor.State{}, mergeEditor: &editor.State{}, baseDiskDiff: d, diskMergeDiff: &editor.DiffState{}, modalThemeGen: gen}
	a.syncFileSyncModalTheme(ctrl, ui.LightTheme())
	for _, state := range []*editor.State{ctrl.baseEditor, ctrl.diskEditor, ctrl.mergeEditor} {
		if state.Font.Family != codeFont {
			t.Fatal("conflict pane code font not applied")
		}
	}
	if d.Font.Family != codeFont || ctrl.diskMergeDiff.Font.Family != codeFont || ed.Font.Weight != 600 || ed.Font.Features != "liga" {
		t.Fatal("diff font or existing font features lost")
	}
	if err := a.mgr.cfg.setFontFamily(true, ""); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if body.Font.Family != "monospace" || body.Buffer.String() != original+"\n" {
		t.Fatal("reset lost editor buffer")
	}
	if !body.Buffer.Undo() || body.Buffer.String() != original {
		t.Fatal("font changes lost the editor undo history")
	}
}

func TestFontSettingsPreviews(t *testing.T) {
	if os.Getenv("PREVIEW_OUT") == "" {
		t.Skip("set PREVIEW_OUT to export native settings renders")
	}
	for _, dark := range []bool{false, true} {
		a, tab := compactBodyFixture(t)
		a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
		if dark {
			a.mgr.cfg.setAppearance("Dark")
		} else {
			a.mgr.cfg.setAppearance("Light")
		}
		previewUI := installedTestFont(t, false)
		if name := installedFontCatalog().resolve("Noto Sans CJK SC", ""); name != "" {
			previewUI = name
		}
		if err := a.mgr.cfg.setFontFamily(false, previewUI); err != nil {
			t.Fatal(err)
		}
		if err := a.mgr.cfg.setFontFamily(true, installedTestFont(t, true)); err != nil {
			t.Fatal(err)
		}
		a.showSettings = true
		tt := ui.NewTester(a.View, 1280, 900)
		tt.Advance(time.Second)
		revealFontControl(t, tt, "code-font-select")
		viewport, _ := tt.Find("settings-content-scroll")
		tt.Scroll(viewport.X+viewport.W/2, viewport.Y+viewport.H/2, 0, 10000)
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("font-settings-dark%v.png", dark))
		if err := tt.Click(a.msg().Done); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if tab.bodyEditor == nil || strings.TrimSpace(tab.bodyEditor.Font.Family) == "" {
			t.Fatal("code family missing after closing settings")
		}
		writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("font-workspace-dark%v.png", dark))
	}
}

func revealFontControl(t *testing.T, tt *ui.Tester, key string) ui.Rect {
	t.Helper()
	for i := 0; i < 90; i++ {
		r, ok := tt.Find(key)
		viewport, _ := tt.Find("settings-content-scroll")
		if ok && r.H >= 20 && r.Y >= viewport.Y && r.Y+r.H <= viewport.Y+viewport.H {
			return r
		}
		tt.Scroll(viewport.X+viewport.W/2, viewport.Y+viewport.H/2, 0, 16)
	}
	t.Fatalf("font control %s unreachable", key)
	return ui.Rect{}
}

func TestFontSettingsSmallWindowZoomReachability(t *testing.T) {
	font := installedTestFont(t, true)
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		for _, zoom := range []float32{1, 1.3, 2} {
			t.Run(fmt.Sprintf("%s/%g", lang, zoom), func(t *testing.T) {
				m, _ := newTestManager(t)
				m.cfg.cfg.Language = string(lang)
				m.cfg.cfg.InterfaceScale = zoom
				m.showWelcome("")
				w := m.welcome
				w.showSettings = true
				tt := ui.NewTester(w.view, 560, 360)
				tt.Advance(time.Second)
				revealFontControl(t, tt, "code-font-select")
				if err := tt.Click("code-font-select"); err != nil {
					t.Fatal(err)
				}
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type(font)
				tt.Key(0, ui.KeyDown)
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				if m.cfg.codeFont() != font {
					t.Fatalf("small-window code font did not commit: %q", m.cfg.codeFont())
				}
				if err := tt.Click(w.msg().Done); err != nil {
					t.Fatal(err)
				}
				if w.showSettings {
					t.Fatal("Done unreachable after font search")
				}
			})
		}
	}
}

func TestFontChangesInvalidateAllWindowsWithoutReopening(t *testing.T) {
	m, _ := newTestManager(t)
	m.cfg.onFontsChanged = m.invalidateWindows
	m.showWelcome("")
	for _, name := range []string{"Font One", "Font Two"} {
		if err := m.openProject(writeProject(t, name)); err != nil {
			t.Fatal(err)
		}
	}
	codeFont, uiFont := installedTestFont(t, true), installedTestFont(t, false)
	updates := map[*fakeWindow]int{}
	for _, a := range m.workspaces {
		updates[a.win.(*fakeWindow)] = a.win.(*fakeWindow).updates
	}
	updates[m.welcome.win.(*fakeWindow)] = m.welcome.win.(*fakeWindow).updates
	if err := m.cfg.setFontFamily(false, uiFont); err != nil {
		t.Fatal(err)
	}
	if err := m.cfg.setFontFamily(true, codeFont); err != nil {
		t.Fatal(err)
	}
	for win, before := range updates {
		if win.updates <= before {
			t.Fatal("font change left a live/hidden window stale")
		}
	}
	for _, a := range m.workspaces {
		var family string
		tt := ui.NewTester(func(c *ui.Context) { a.View(c); family = c.Theme().Font }, 1000, 800)
		tt.Frame()
		if family != uiFont {
			t.Fatalf("project UI theme did not adopt family: %q", family)
		}
	}
	var family string
	tt := ui.NewTester(func(c *ui.Context) { m.welcome.view(c); family = c.Theme().Font }, 720, 640)
	tt.Frame()
	if family != uiFont {
		t.Fatal("welcome UI did not adopt family")
	}
}

func TestFontFamiliesApplyGraphQLWebSocketAndDocEditors(t *testing.T) {
	a, tab := compactBodyFixture(t)
	font := installedTestFont(t, true)
	if err := a.mgr.cfg.setFontFamily(true, font); err != nil {
		t.Fatal(err)
	}
	st := &gqlTabState{document: "query { __typename }", variables: "{}"}
	ws := &wsTabState{textDraft: "{\"hello\":\"世界\"}"}
	tt := ui.NewTester(func(c *ui.Context) {
		a.applyTheme(c)
		p := uikit.PaletteFor(c.Theme())
		ui.Column(c).Fill().Children(func() {
			a.gqlDocumentSection(c, c.Theme(), tab, st, a.gqlMsg(), p)
			a.gqlVariablesSection(c, c.Theme(), tab, st, a.gqlMsg(), p)
			a.wsSendEditor(c, c.Theme(), ws, p)
		})
	}, 1000, 900)
	tt.Frame()
	for _, ed := range []*editor.State{st.docEditor, st.varEditor, ws.sendEditor} {
		if ed == nil || ed.Font.Family != font {
			t.Fatalf("protocol editor missing code font: %+v", ed)
		}
	}
}

func TestFontSwitchRestylesMarkdownSourceAndCanvas(t *testing.T) {
	a, ps := openTestProject(t, "Font Docs")
	tab := openDocForTest(t, ps, "docs/fonts.md", "# Heading 字体\n\nParagraph 正文 `code`\n\n```go\nfmt.Println(\"hello\")\n```\n")
	tab.Section = 1
	tt := ui.NewTester(a.View, 1280, 900)
	tt.Advance(time.Second)
	ed := tab.DocEditor
	buffer := ed.Buffer
	original := buffer.String()
	buffer.Edit(editor.Edit{Start: len(original), End: len(original), Text: "\nextra"})
	ed.Select(4, 4)
	tab.Dirty = true
	font, uiFont := installedTestFont(t, true), installedTestFont(t, false)
	if err := a.mgr.cfg.setFontFamily(true, font); err != nil {
		t.Fatal(err)
	}
	if err := a.mgr.cfg.setFontFamily(false, uiFont); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tab.DocEditor != ed || ed.Buffer != buffer || ed.Font.Family != font || ed.Cursor() != 4 || !tab.Dirty {
		t.Fatal("document source font change lost editor state")
	}
	tab.Section = 0
	tt.Frame()
	tt.Advance(time.Second)
	if buffer.String() != original+"\nextra" || !buffer.CanUndo() {
		t.Fatal("font selection changed document source/undo")
	}
	var optsFont, optsCode string
	check := ui.NewTester(func(c *ui.Context) {
		a.applyTheme(c)
		root := ui.Box(c).Fill()
		opts := a.docMarkdownOptions(c, root, tab, docStateFor(root, tab))
		optsFont, optsCode = opts.Theme.Font, opts.Theme.CodeFont
	}, 1000, 800)
	check.Frame()
	if optsFont != uiFont || optsCode != font {
		t.Fatalf("preview families do not match editor: %q %q", optsFont, optsCode)
	}
}
