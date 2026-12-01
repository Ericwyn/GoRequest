package desktop

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

type autoHeaderMessages struct{ Title, Summary, Required, Unknown, Note, Length string }

func (a *App) autoHeaderMsg() autoHeaderMessages {
	if a.mgr.cfg.language() == langEnglish {
		return autoHeaderMessages{"Automatic headers", "Automatic headers (%d/%d)", "Required", "Available after variables and body resolve", "Optional defaults can be disabled; explicit header rows take precedence. Host is required by HTTP.", "Disabled Content-Length uses transport framing; HTTP/1.1 sends a chunked body."}
	}
	return autoHeaderMessages{"自动头部", "自动头部（%d/%d）", "必需", "变量与正文解析后可用", "可关闭自动生成的可选头部；手动填写的同名头部优先。Host 是 HTTP 必需信息。", "关闭 Content-Length 后由传输层分帧；HTTP/1.1 使用分块传输。"}
}

func setAutoHeaderEnabled(tab *Tab, name string, enabled bool) {
	if name == "Host" {
		return
	}
	out := make([]string, 0, len(tab.DisabledAutoHeaders)+1)
	for _, key := range tab.DisabledAutoHeaders {
		if !strings.EqualFold(key, name) {
			out = append(out, key)
		}
	}
	if !enabled {
		out = append(out, name)
	}
	if slices.Equal(out, tab.DisabledAutoHeaders) {
		return
	}
	tab.DisabledAutoHeaders = out
	tab.Dirty = true
}

// Derive the optional row without resolving variables, files, or credentials.
func (a *App) autoHeaderNames(tab *Tab) []string {
	names := []string{"Host", "Content-Length", "Accept-Encoding", "User-Agent"}
	if isGraphQLTab(tab) || tab != nil && ensureBodyState(tab, a).currentKind() != core.BodyNone {
		names = append(names, "Content-Type")
	}
	return names
}

func (a *App) autoHeadersSummary(c *ui.Context, p uikit.Palette, tab *Tab) {
	names := a.autoHeaderNames(tab)
	enabled := len(names)
	for _, name := range names {
		if core.AutoHeaderDisabled(tab.DisabledAutoHeaders, name) {
			enabled--
		}
	}
	ui.Row(c).Height(28).Gap(4).AlignItems(ui.Center).Label("auto-headers-toolbar").Children(func() {
		all := enabled == len(names)
		toggleTip := "启用自动头部（Host 必需）"
		if a.mgr.cfg.language() == langEnglish {
			toggleTip = "Enable automatic headers (Host required)"
		}
		if uikit.ActionCursor(kvCheckbox(c, p, &all)).Label("auto-headers-enable").Tooltip(toggleTip).Changed() {
			for _, name := range names {
				setAutoHeaderEnabled(tab, name, all)
			}
		}
		b := uikit.ActionCursor(ui.ButtonBase(c)).Height(28).Padding(0, 4).Gap(6).AlignItems(ui.Center).Radius(6).Label("auto-headers-summary")
		if b.Hovered() {
			b.Background(p.Hover)
		}
		b.Children(func() {
			ui.Text(c, fmt.Sprintf(a.autoHeaderMsg().Summary, enabled, len(names))).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).SingleLine()
			ui.Icon(c, uikit.IconChevron).Size(10, 10).TextColor(p.Muted)
		})
		if b.Clicked() {
			tab.autoHeaderPreview = a.autoHeaderValues(tab)
			tab.autoHeadersOpen = true
		}
	})
}

func (a *App) autoHeaderValues(tab *Tab) [][2]string {
	m := a.autoHeaderMsg()
	values := [][2]string{{"Host", m.Unknown}, {"Content-Length", m.Unknown}, {"Accept-Encoding", "gzip, deflate"}, {"User-Agent", "Go-http-client/1.1"}}
	if slices.Contains(a.autoHeaderNames(tab), "Content-Type") {
		contentType := m.Unknown
		if isGraphQLTab(tab) {
			contentType = "application/json"
		} else if bs := ensureBodyState(tab, a); bs != nil {
			if inferred := map[string]string{core.BodyJSON: "application/json", core.BodyXML: "application/xml", core.BodyText: "text/plain; charset=utf-8", core.BodyURLEncoded: "application/x-www-form-urlencoded"}[bs.currentKind()]; inferred != "" {
				contentType = inferred
			}
		}
		values = append(values, [2]string{"Content-Type", contentType})
	}
	// Only build a plan when the user opens details. Do not perform a network
	// call, OAuth refresh, or copy arbitrary credential header values to this UI.
	request, err := requestFromTab(tab)
	if err != nil {
		return values
	}
	project := a.projectOf(tab)
	if project == nil {
		return values
	}
	// A missing credential in an unrelated user header must not prevent the
	// public URL/body metadata preview. Build from a copy without header/auth
	// values, then mark explicit overrides without displaying their contents.
	originalHeaders := request.HTTP.Headers
	httpPreview := *request.HTTP
	httpPreview.Headers = nil
	httpPreview.DisabledAutoHeaders = nil
	request.HTTP = &httpPreview
	plan, red, err := core.BuildTrackedPlanWithOptions(context.Background(), request, a.resolveTabVars(tab), a.mgrSecrets(), nil, nil, core.PlanOptions{ProjectRoot: project.Dir, LocalFiles: a.localFilesFor(tab.Owner), MaxUploadBytes: core.DefaultMaxUploadBytes, AllowGraphQL: true})
	if err != nil {
		return values
	}
	if u, err := url.Parse(plan.URL); err == nil {
		values[0][1] = red.RedactString(u.Host)
	}
	if !plan.HasBody {
		values[1][1] = "—"
		switch plan.Method {
		case "POST", "PUT", "PATCH":
			values[1][1] = "0"
		}
	}
	defaults := core.AutomaticHeaders(plan, false)
	for _, h := range plan.Headers {
		if strings.EqualFold(h[0], "Content-Type") {
			defaults = append(defaults, [2]string{"Content-Type", red.RedactString(h[1])})
		}
	}
	for _, h := range defaults {
		for i := range values {
			if values[i][0] == h[0] {
				values[i][1] = h[1]
			}
		}
	}
	for i := range values {
		for _, h := range originalHeaders {
			if h.IsEnabled() && strings.EqualFold(strings.TrimSpace(h.Name), values[i][0]) {
				values[i][1] = "由手动头部覆盖"
				if a.mgr.cfg.language() == langEnglish {
					values[i][1] = "Overridden by explicit header"
				}
			}
		}
	}
	return values
}

func (a *App) autoHeadersModal(c *ui.Context, t *ui.Theme) {
	if a.ps == nil {
		return
	}
	tab := a.ps.activeTab()
	if tab == nil || !tab.autoHeadersOpen {
		return
	}
	p := uikit.PaletteFor(t)
	m := a.autoHeaderMsg()
	if tab.autoHeaderPreview == nil {
		tab.autoHeaderPreview = a.autoHeaderValues(tab)
	}
	uikit.Modal(c, &tab.autoHeadersOpen, func() {
		w, h := c.Size()
		width := min(float32(560), max(float32(1), w-80))
		keyWidth := min(float32(200), width*.52)
		ui.Column(c).Width(width).Height(min(float32(300), max(float32(1), h-80))).Gap(12).Children(func() {
			ui.Text(c, m.Title).FontSize(uikit.UIFontSize(c, 16)).FontWeight(600).Shrink(0)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					ui.Text(c, m.Note).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).FillWidth()
					for _, header := range tab.autoHeaderPreview {
						ui.Row(c).FillWidth().MinHeight(uikit.ControlHeight(c)).Gap(8).AlignItems(ui.Center).Children(func() {
							enabled := !core.AutoHeaderDisabled(tab.DisabledAutoHeaders, header[0])
							if uikit.ActionCursor(ui.Checkbox(c, &enabled, header[0])).Label("auto-header:" + header[0]).Disabled(header[0] == "Host").Width(keyWidth).Shrink(0).Changed() {
								setAutoHeaderEnabled(tab, header[0], enabled)
							}
							value := header[1]
							if header[0] == "Host" {
								value += " · " + m.Required
							}
							ui.Text(c, value).Font(a.codeFont()).FontSize(12).Grow(1).MinWidth(0).SingleLine().Tooltip(value)
						})
					}
					ui.Text(c, m.Length).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted).FillWidth()
				})
			})
			ui.Row(c).FillWidth().Justify(ui.End).Shrink(0).Children(func() {
				if uikit.Button(c, a.msg().Done).Label("auto-headers-done").Clicked() {
					tab.autoHeadersOpen = false
				}
			})
		})
	})
}
