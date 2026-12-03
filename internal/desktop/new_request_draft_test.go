package desktop

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

func saveDraftForTest(t *testing.T, a *App, tab *Tab, name string) {
	t.Helper()
	a.openRequestSaveAs(tab)
	if a.saveAs == nil || !a.saveAs.open {
		t.Fatal("first save did not open the save-as form")
	}
	a.saveAs.name = name
	a.submitRequestSaveAs()
	if a.saveAs.open || tab.Unsaved || tab.Dirty {
		t.Fatalf("draft was not promoted to a saved request: %+v", a.saveAs)
	}
}

func TestNewHTTPRequestDraftCanDebugThenSave(t *testing.T) {
	a, ps := openTestProject(t, "Draft debug")
	if _, err := ps.createFolder("", "team"); err != nil {
		t.Fatal(err)
	}
	ps.sel = "folder:collections/team"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	a.openNewRequest()
	tab := ps.activeTab()
	if tab == nil || !tab.Unsaved || !tab.Dirty || tab.DraftFolder != "collections/team" {
		t.Fatalf("new HTTP request did not open as a folder-targeted draft: %+v", tab)
	}
	if len(ps.project.Requests) != 0 || a.newReqOpen {
		t.Fatal("new request wrote a project file or opened a naming dialog")
	}
	if saved, _ := a.AutoSaveTick(); saved != 0 {
		t.Fatal("auto-save persisted an unsaved request draft")
	}

	tab.Method = "POST"
	tab.URL = srv.URL + "/debug"
	_, plan, err := a.buildTabPlan(context.Background(), tab)
	if err != nil {
		t.Fatal(err)
	}
	res, err := core.Execute(context.Background(), plan, nil)
	if err != nil {
		t.Fatal(err)
	}
	tab.Resp = res

	saveDraftForTest(t, a, tab, "Debugged request")
	wantRel := "collections/team/debugged-request.request.yaml"
	if tab.Entry.RelPath != wantRel || ps.activeTab() != tab || tab.Resp != res {
		t.Fatalf("save did not preserve the draft tab/response: tab=%+v", tab)
	}
	if _, _, err := ps.project.Store.Read(wantRel); err != nil {
		t.Fatalf("saved request file missing: %v", err)
	}
	loaded, err := core.OpenProject(ps.root)
	if err != nil {
		t.Fatal(err)
	}
	saved := loaded.Requests[tab.Entry.Request.ID]
	if saved == nil || saved.Request.HTTP.URL != srv.URL+"/debug" || saved.Request.HTTP.Method != "POST" {
		t.Fatalf("saved request lost edited state: %+v", saved)
	}
}

func TestNewWebSocketAndGraphQLRequestsOpenAsDrafts(t *testing.T) {
	t.Run("websocket", func(t *testing.T) {
		a, ps := openTestProject(t, "WS draft")
		a.openNewWebSocket()
		tab := ps.activeTab()
		if tab == nil || !tab.Unsaved || !isWebSocketTab(tab) {
			t.Fatalf("new WebSocket was not drafted: %+v", tab)
		}
		if len(ps.project.Requests) != 0 {
			t.Fatal("new WebSocket wrote a project request before save")
		}
		tab.URL = "wss://example.test/socket"
		saveDraftForTest(t, a, tab, "Socket")
		loaded, err := core.OpenProject(ps.root)
		if err != nil {
			t.Fatal(err)
		}
		saved := loaded.Requests[tab.Entry.Request.ID]
		if saved == nil || saved.Request.Protocol != core.ProtocolWebSocket || saved.Request.HTTP.URL != "wss://example.test/socket" {
			t.Fatalf("saved WebSocket draft lost its protocol or URL: %+v", saved)
		}
	})

	t.Run("graphql", func(t *testing.T) {
		a, ps := openTestProject(t, "GQL draft")
		a.openNewGraphQL()
		tab := ps.activeTab()
		if tab == nil || !tab.Unsaved || !isGraphQLTab(tab) {
			t.Fatalf("new GraphQL request was not drafted: %+v", tab)
		}
		if len(ps.project.Requests) != 0 {
			t.Fatal("new GraphQL request wrote a project request before save")
		}
		st := tab.ensureGQLState()
		st.document = "query Me { me { id } }"
		st.operationName = "Me"
		saveDraftForTest(t, a, tab, "Me")
		loaded, err := core.OpenProject(ps.root)
		if err != nil {
			t.Fatal(err)
		}
		saved := loaded.Requests[tab.Entry.Request.ID]
		if saved == nil || saved.Request.Protocol != core.ProtocolGraphQL || saved.Request.GraphQL == nil || saved.Request.GraphQL.Document != st.document {
			t.Fatalf("saved GraphQL draft lost its document: %+v", saved)
		}
	})
}

func TestNewRequestDraftShowsImmediatelyWithoutModal(t *testing.T) {
	a, ps := openTestProject(t, "Draft immediate")
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	a.openNewRequest()
	tt.Frame()
	tab := ps.activeTab()
	if tab == nil || !tab.Unsaved || a.newReqOpen {
		t.Fatalf("new request should render immediately as a draft: tab=%+v modal=%v", tab, a.newReqOpen)
	}
	if !tt.HasText(tab.Title) || !tt.HasText(a.msg().Save) {
		t.Fatalf("draft editor or save action missing: %v", tt.Texts())
	}
	if tab.Entry.RelPath != "" {
		t.Fatalf("draft unexpectedly has a project path: %q", tab.Entry.RelPath)
	}
}
