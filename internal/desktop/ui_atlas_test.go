package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gorequest/internal/desktop/uikit"
	"gorequest/internal/runner"
)

// Repeatable isolated MyGo headless atlas; set ATLAS_OUT to export.
func TestUIAuditAtlas(t *testing.T) {
	out := os.Getenv("ATLAS_OUT")
	if out == "" {
		t.Skip("set ATLAS_OUT to export UI audit atlas")
	}
	for _, dark := range []bool{false, true} {
		tone := "light"
		if dark {
			tone = "dark"
		}
		serial := 0
		shot := func(group, name string, view func(*ui.Context), w, h int) {
			t.Helper()
			serial++
			tt := ui.NewTester(view, w, h)
			tt.SetDark(dark)
			tt.Advance(time.Second)
			writeRGBA(t, tt.Image(), filepath.Join(out, group), fmt.Sprintf("%03d-%s-%s.png", serial, name, tone))
		}
		fresh := func() *App {
			a := setupPreviewProject(t, dark)
			a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
			a.separateTitleBar = true
			return a
		}
		a := fresh()
		a.mgr.showWelcome("")
		shot("01-pages", "welcome", a.mgr.welcome.view, 1100, 800)
		a.mgr.welcome.openNewProject()
		a.mgr.welcome.newProjParent = "/tmp/demo-projects"
		shot("02-dialogs", "new-project", a.mgr.welcome.view, 1100, 800)
		a = fresh()
		a.ps.tabs = nil
		shot("01-pages", "workspace-empty", a.View, 1440, 1000)
		sections := []string{"http-params", "http-auth", "http-headers", "http-body", "http-scripts-placeholder", "http-tests-placeholder", "http-settings"}
		for i, name := range sections {
			a = fresh()
			a.ps.active = 3
			tab := a.ps.activeTab()
			tab.Section = i
			tab.AuthMode = "bearer"
			tab.AuthToken = "{{secret.demoToken}}"
			tab.HeaderRows = []*KVRow{{ID: nextRowID(), Enabled: true, Name: "X-Request-ID", Value: "{{requestId}}"}, newBlankRow()}
			shot("01-pages", name, a.View, 1440, 1000)
		}
		for _, kind := range uiBodyModes {
			a = fresh()
			a.ps.active = 3
			tab := a.ps.activeTab()
			tab.Section = 3
			bs := ensureBodyState(tab, a)
			bs.modeIdx = uiBodyModeIndex(kind)
			bs.inlineXML = "<user>\n  <name>GoRequest</name>\n</user>"
			bs.inlineText = "Hello GoRequest"
			bs.markMutated(tab)
			shot("03-components", "body-"+kind, a.View, 1440, 1000)
		}
		for i, name := range []string{"response-body", "response-headers", "response-cookies", "response-network"} {
			a = fresh()
			a.ps.active = 3
			tab := a.ps.activeTab()
			tab.RespSection = i
			shot("01-pages", name, a.View, 1440, 1000)
		}
		for i, name := range []string{"graphql-document", "graphql-variables", "graphql-schema", "graphql-headers", "graphql-auth"} {
			a = fresh()
			tab := openGraphQLTab(t, a.ps, "用户 GraphQL")
			tab.URL = "https://api.example.com/graphql"
			st := tab.ensureGQLState()
			st.document = "query User($id: ID!) {\n  user(id: $id) {\n    id\n    name\n  }\n}"
			st.variables = `{"id":"demo-001"}`
			st.section = i
			shot("01-pages", name, a.View, 1440, 1000)
		}
		for i, name := range []string{"websocket-headers", "websocket-auth", "websocket-settings", "websocket-script"} {
			a = fresh()
			tab := openWSSocket(t, a.ps, "消息订阅 WebSocket")
			tab.URL = "wss://api.example.com/events"
			tab.ensureWSState().section = i
			shot("01-pages", name, a.View, 1440, 1000)
		}
		a = fresh()
		openDocForTest(t, a.ps, "docs/atlas-guide.md", "# GoRequest 使用指南\n\n离线渲染使用真实的 MyGo GUI 组件。\n\n## 发起请求\n\n- 选择请求方法\n- 输入 URL 与请求参数\n- 点击发送查看响应\n\n```json\n{\"name\": \"GoRequest\", \"ok\": true}\n```\n\n| 项目 | 内容 |\n| --- | --- |\n| 协议 | HTTP / GraphQL / WebSocket |\n")
		shot("01-pages", "document-editor", a.View, 1440, 1000)
		tt := ui.NewTester(a.View, 1440, 1000)
		tt.Advance(time.Second)
		if err := tt.Click("预览"); err == nil {
			tt.Advance(time.Second)
			serial++
			writeRGBA(t, tt.Image(), filepath.Join(out, "01-pages"), fmt.Sprintf("%03d-document-preview-%s.png", serial, tone))
		}
		for i, name := range settingsCategoryTitles(langSimplifiedChinese) {
			a = fresh()
			a.showSettings = true
			tt := ui.NewTester(func(c *ui.Context) {
				applyAppearance(c, a.mgr.cfg)
				ui.Box(c).Fill().Background(c.Theme().Background)
				renderSettings(c, c.Theme(), a.mgr.cfg, a.mgr.workspacePrefs(), &a.showSettings, func(string) {})
			}, 1440, 1000)
			tt.Advance(time.Second)
			if err := tt.Click(name); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			serial++
			writeRGBA(t, tt.Image(), filepath.Join(out, "02-dialogs"), fmt.Sprintf("%03d-settings-%02d-%s.png", serial, i+1, tone))
		}
		for i, name := range []string{"auth-schemes", "auth-folder-policy", "auth-secret-metadata", "auth-diagnostics"} {
			a = identityLayoutFixture(t)
			a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
			if dark {
				a.mgr.cfg.cfg.Appearance = "Dark"
			}
			a.openIdentityManagement(nil, i)
			shot("02-dialogs", name, a.View, 1440, 1000)
		}
		a = fresh()
		a.ps.envSel = "dev"
		a.openEditEnvironment()
		shot("02-dialogs", "environment-editor", a.View, 1440, 1000)
		a = fresh()
		a.ps.active = 3
		a.openCookieJarModal(a.ps)
		shot("02-dialogs", "cookie-jar", a.View, 1440, 1000)
		a = fresh()
		a.ps.active = 3
		a.openNetworkSettingsModal(a.ps)
		shot("02-dialogs", "network-settings", a.View, 1440, 1000)
		a = fresh()
		a.historyView = true
		shot("01-pages", "history-empty", a.View, 1440, 1000)
		a = fresh()
		a.newReqOpen = true
		a.formProject = a.ps
		a.newReqName = "新增 API 请求"
		shot("02-dialogs", "new-request", a.View, 1440, 1000)
		a = fresh()
		a.newFolderOpen = true
		a.formProject = a.ps
		a.newFolderName = "用户服务"
		shot("02-dialogs", "new-folder", a.View, 1440, 1000)
		a = fresh()
		a.openCloseGuard(false)
		shot("02-dialogs", "unsaved-close-confirmation", a.View, 1440, 1000)
		a = fresh()
		a.OpenRunner()
		shot("02-dialogs", "runner-setup", a.View, 1440, 1000)
		a.runnerState(false).result = longRunnerResult(5)
		shot("02-dialogs", "runner-results-demo", a.View, 1440, 1000)
		a = fresh()
		a.OpenRunnerEditor()
		a.BeginRunnerEditorRow(runner.TargetStatus)
		a.ApplyRunnerEditorRow()
		shot("02-dialogs", "runner-assertion-editor", a.View, 1440, 1100)
		a = fresh()
		a.OpenSuiteEditor()
		a.NewSuiteEditor()
		a.AddSuiteStep()
		shot("02-dialogs", "suite-editor", a.View, 1440, 1100)
		a = fresh()
		a.OpenMockServer()
		shot("02-dialogs", "mock-server-stopped", a.View, 1440, 1000)
		a.NewMockRuleDraft("")
		shot("02-dialogs", "mock-rule-editor", a.View, 1440, 1100)
		a = fresh()
		a.OpenImportCURLModal()
		a.Interop().CURLInput = `curl -X POST https://api.example.com/users -H 'Content-Type: application/json' -d '{"name":"demo"}'`
		shot("02-dialogs", "import-curl", a.View, 1440, 1000)
		a = fresh()
		a.OpenSDKModal()
		a.SDK().TargetDir = filepath.Join(t.TempDir(), "sdk")
		a.RefreshSDKPreview()
		waitSDKPreview(t, a.SDK())
		shot("02-dialogs", "sdk-preview", a.View, 1440, 1000)
		a = fresh()
		a.gitView = true
		shot("01-pages", "git-uninitialized", a.View, 1440, 1000)

		for i, name := range []string{"openapi-import-sync", "openapi-export-coverage", "openapi-contract-validator"} {
			a = fresh()
			a.OpenOpenAPIModal(i)
			shot("02-dialogs", name, a.View, 1440, 1100)
		}
		a = fresh()
		a.OpenPerformance()
		shot("02-dialogs", "performance-diagnostics-idle", a.View, 1440, 1100)
		a = fresh()
		a.OpenSnippetModal()
		shot("02-dialogs", "code-snippet-generator", a.View, 1440, 1000)
		a = fresh()
		a.ps.active = 3
		a.ps.activeTab().RespRawIdx = 2
		shot("03-components", "response-json-tree", a.View, 1440, 1000)
		a = fresh()
		a.ps.active = 3
		a.ps.activeTab().Section = 2
		tt = ui.NewTester(a.View, 1440, 1000)
		tt.Advance(time.Second)
		if err := tt.Click("auto-headers-summary"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		serial++
		writeRGBA(t, tt.Image(), filepath.Join(out, "02-dialogs"), fmt.Sprintf("%03d-automatic-headers-%s.png", serial, tone))
		// Reusable design system components, not simulated HTML.
		shot("03-components", "buttons-inputs-tabs-notices", func(c *ui.Context) {
			p := uikit.PaletteFor(&ui.Theme{Dark: dark})
			c.SetTheme(uikit.Theme(p, dark))
			sel := 1
			on := true
			text := "GoRequest 演示输入"
			multi := "多行输入\nAPI Client"
			ui.Column(c).Fill().Padding(24).Gap(16).Background(p.BG).Children(func() {
				ui.Text(c, "GoRequest · 真实组件图鉴").FontSize(23)
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					uikit.IconButton(c, p, uikit.IconSearch, "搜索")
					uikit.RoundButton(c, p, uikit.IconPlus, "新建")
					uikit.PillButton(c, p, uikit.PillPrimary, "发送", uikit.IconSend)
					uikit.PillButton(c, p, uikit.PillSecondary, "取消", nil)
					uikit.Switch(c, &on)
				})
				ui.Row(c).Gap(16).Children(func() {
					for _, m := range methods {
						ui.Text(c, m).TextColor(uikit.MethodColor(m, p))
					}
				})
				uikit.CompactSegmented(c, p, &sel, "内联", "项目文件", "本地文件")
				uikit.FormSegmented(c, p, &sel, []string{"正文", "头部", "Cookie"})
				uikit.UnderlineTabs(c, p, &sel, []string{"参数", "鉴权", "头部", "正文"}, []string{"(2)", "", "(3)", ""})
				uikit.TextInput(c, &text).Width(600)
				uikit.TextArea(c, &multi).Width(600).Height(90)
				for i, s := range []string{"普通说明 Neutral", "提示 Info", "成功 Success", "警告 Warning", "错误 Danger"} {
					uikit.NoticeBanner(c, p, uikit.NoticeTone(i), s).FillWidth()
				}
			})
		}, 1000, 780)

	}
}
