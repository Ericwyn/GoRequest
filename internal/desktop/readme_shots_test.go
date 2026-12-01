package desktop

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

// TestREADMEScreenshots renders the screenshots used in README.md from the
// real views. Set README_SHOTS_OUT to a directory to export them, e.g.
//
//	README_SHOTS_OUT=$PWD/assets/screenshots go test ./internal/desktop -run TestREADMEScreenshots
func TestREADMEScreenshots(t *testing.T) {
	out := os.Getenv("README_SHOTS_OUT")
	if out == "" {
		t.Skip("set README_SHOTS_OUT to export README screenshots")
	}
	const w, h = 1440, 900
	const usersJSON = `{
  "page": 1,
  "total": 3,
  "items": [
    { "id": 1001, "name": "Alice", "role": "admin", "active": true },
    { "id": 1002, "name": "Bob", "role": "editor", "active": true },
    { "id": 1003, "name": "Carol", "role": "viewer", "active": false }
  ]
}`
	fixture := func(dark bool) (*App, []*Tab) {
		a, ps := openChineseTestProject(t, "Demo API")
		if dark {
			a.mgr.cfg.setAppearance("Dark")
		} else {
			a.mgr.cfg.setAppearance("Light")
		}
		names := []string{"用户列表", "创建用户", "更新用户", "删除用户"}
		methods := []string{"GET", "POST", "PUT", "DELETE"}
		tabs := openRequestTabs(t, ps, names...)
		for i, tab := range tabs {
			tab.Method = methods[i]
			tab.URL = "{{baseUrl}}/v1/users"
		}
		list := tabs[0]
		list.QueryRows = []*KVRow{
			{ID: nextRowID(), Enabled: true, Name: "page", Value: "1"},
			{ID: nextRowID(), Enabled: true, Name: "limit", Value: "20"},
			{ID: nextRowID(), Enabled: false, Name: "role", Value: "admin"},
			newBlankRow(),
		}
		list.Resp = &core.ExecResult{
			Status: 200, Proto: "HTTP/1.1", Duration: 86 * time.Millisecond,
			Body: []byte(usersJSON), Pretty: usersJSON, BodySize: int64(len(usersJSON)),
			ContentType: "application/json",
			Headers:     [][2]string{{"Content-Type", "application/json"}, {"X-Request-ID", "7f3c9a"}},
		}
		list.respVersion = 1
		// Save the requests so the sidebar shows their methods, then leave
		// one with an unsaved edit to show the dirty marker.
		for _, tab := range tabs {
			if err := ps.saveTab(tab); err != nil {
				t.Fatal(err)
			}
		}
		tabs[1].Dirty = true
		ps.active = 0
		a.status = translate(a.msg().OpenedRequests, ps.name(), len(ps.project.Requests))
		return a, tabs
	}
	shoot := func(name string, a *App, dark bool, prep func(tt *ui.Tester)) {
		t.Helper()
		tt := ui.NewTester(a.View, w, h)
		tt.SetDark(dark)
		tt.Advance(time.Second)
		if prep != nil {
			prep(tt)
			tt.Advance(time.Second)
		}
		writeRGBA(t, tt.Image(), out, name+".png")
	}

	// 1. Main workbench, light and dark.
	a, _ := fixture(false)
	shoot("workspace-light", a, false, nil)
	a, _ = fixture(true)
	shoot("workspace-dark", a, true, nil)

	// 2. Batch send with a variable table and mixed results.
	a, tabs := fixture(false)
	tabs[0].URL = "{{baseUrl}}/v1/users/{{id}}"
	a.openBatch(tabs[0])
	s := a.batch
	s.testSync = true
	s.testExec = func(_ context.Context, plan *core.Plan) (*core.ExecResult, error) {
		if strings.HasSuffix(plan.URL, "/1004") {
			body := `{"error":"user not found"}`
			return &core.ExecResult{Status: 404, Body: []byte(body), BodySize: int64(len(body)), Duration: 41 * time.Millisecond}, nil
		}
		body := `{"id":` + plan.URL[strings.LastIndex(plan.URL, "/")+1:] + `,"name":"demo","active":true}`
		return &core.ExecResult{Status: 200, Body: []byte(body), BodySize: int64(len(body)), Duration: 63 * time.Millisecond,
			Headers: [][2]string{{"Content-Type", "application/json"}}}, nil
	}
	s.mode = batchModeTable
	s.tableText = "id\n1001\n1002\n1003\n1004\n1005"
	s.concText = "2"
	a.startBatch()
	s.selected = 3
	shoot("batch-send", a, false, nil)

	// 3. The Send split button menu.
	a, _ = fixture(false)
	shoot("send-menu", a, false, func(tt *ui.Tester) {
		if err := tt.Click(a.batchMsg().SendOptions); err != nil {
			t.Fatal(err)
		}
	})

	// 4. Markdown documentation next to the requests.
	a, _ = fixture(false)
	openDocForTest(t, a.ps, "docs/users-api.md", "# 用户接口\n\n用户相关接口的说明，和请求一起保存在仓库里。\n\n## 列表\n\n`GET /v1/users` 支持分页：\n\n| 参数 | 说明 | 默认 |\n| --- | --- | --- |\n| page | 页码 | 1 |\n| limit | 每页数量 | 20 |\n\n```json\n{\"page\": 1, \"total\": 3}\n```\n\n- 需要 Bearer Token\n- 返回按创建时间倒序\n")
	shoot("docs", a, false, nil)

	// 5. Settings: network & TLS, and startup & close.
	a, _ = fixture(false)
	a.openNetworkSettingsModal(a.ps)
	shoot("settings-network", a, false, nil)
	a, _ = fixture(false)
	a.settingsJump = int(settingsCategoryStartup) + 1
	a.showSettings = true
	shoot("settings-startup", a, false, nil)
}

// The sidebar's method column must fit DELETE, the longest standard method,
// drawn as the tree draws it; at the old 42 DIPs it ran into the name.
func TestTreeMethodColumnFitsDelete(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Children(func() {
			ui.Text(c, "DELETE").Font("monospace").FontWeight(700).FontSize(11).SingleLine()
		})
	}, 400, 100)
	tt.Frame()
	r, ok := tt.Find("DELETE")
	if !ok {
		t.Fatal("DELETE not drawn")
	}
	if r.W+4 > treeMethodWidth {
		t.Fatalf("DELETE needs %.1f DIPs plus a gap; the column is %d", r.W, treeMethodWidth)
	}
}
