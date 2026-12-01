package desktop

import (
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/brand"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
	"github.com/Ericwyn/goto/internal/update"
)

// nav draws the project work window's left rail. It shows the GoTo logo,
// wordmark and Settings button below the traffic-light safe area, a filter box,
// and the current project's Requests and Documents trees. Project switching lives in
// the top bar's project menu, so the rail stays about this project's contents.
func (a *App) nav(c *ui.Context, t *ui.Theme) {
	m := a.msg()
	p := uikit.PaletteFor(t)
	rail := ui.Column(c).Width(a.navWidth).FillHeight()
	// Let the system's sidebar vibrancy show through on a real chrome window;
	// otherwise paint the palette's sidebar face.
	if !c.Vibrancy() {
		rail.Background(p.Sidebar)
	}
	rail.Children(func() {
		a.navHeader(c, p)
		ui.Box(c).Height(1).Shrink(0).Background(p.Hairline).Label("sidebar-header-separator")

		// Requests / History / Git switch (§3): a small segmented view toggle.
		ui.Column(c).Padding(6, 10, 6, 10).Children(func() {
			idx := 0
			if a.historyView {
				idx = 1
			}
			if a.gitView {
				idx = 2
			}
			seg, changed := uikit.SimpleSegmented(c, p, &idx, []string{m.RequestsGroup, m.HistoryLabel, a.gitMsg().NavLabel})
			seg.FillWidth()
			if changed {
				a.historyView = idx == 1
				a.gitView = idx == 2
				if a.historyView {
					a.reloadHistory()
				}
			}
		})

		if a.gitView {
			if a.git == nil {
				a.git = newGitController(a)
			}
			a.git.panel(c, t)
		} else if a.historyView {
			a.historyPanel(c, t)
		} else {
			a.filterBox(c, p, m)
			ui.Box(c).Grow(1).FillWidth().Children(func() {
				ui.Scroll(c).Grow(1).FillWidth().Label(m.ProjectContents).TrackScroll(&a.navScroll).Children(func() {
					a.projectContents(c, t)
				})
				uikit.ScrollEdges(c, p, &a.navScroll)
			})
		}
	})
}

// statusBar is the window's bottom line: the latest status message on the
// left and "GoTo API Client, <version>" on the right. The version opens the
// GitHub project page in the system browser.
func (a *App) statusBar(c *ui.Context, t *ui.Theme) {
	p := uikit.PaletteFor(t)
	ui.Row(c).Padding(0, 6, 0, 12).Height(26).Shrink(0).AlignItems(ui.Center).Gap(12).Clip().
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Label("status-bar").Children(func() {
		ui.Text(c, a.status).FontSize(12).TextColor(t.TextMuted).SingleLine().Grow(1).MinWidth(0)
		a.versionLink(c, p)
	})
}

// versionLink is the clickable product name and version in the status bar.
func (a *App) versionLink(c *ui.Context, p uikit.Palette) {
	label := "GoTo API Client, " + navVersionLabel(installedVersion())
	b := uikit.ActionCursor(ui.ButtonBase(c)).Shrink(0).Padding(2, 6).Radius(4).BorderWidth(0).
		Background(ui.Transparent).Label("status-version").Tooltip(aboutProjectURL)
	color := p.Faint
	if b.Hovered() {
		color = p.Muted
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(uikit.UIFontSize(c, 11)).TextColor(color).SingleLine()
	})
	if b.Clicked() {
		c.OpenURL(aboutProjectURL)
	}
}

// navVersionLabel prefixes a release version with "v"; an unpackaged
// development run has no comparable version and reads "dev".
func navVersionLabel(v string) string {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if update.IsDevelopmentVersion(v) {
		return "dev"
	}
	return "v" + v
}

// workbenchHeaderHeight is shared by the sidebar brand and breadcrumb bar.
// The sidebar adds a 1 DIP separator below this face; the workspace includes
// that separator in its bottom border. Native macOS title bands may be taller.
func (a *App) workbenchHeaderHeight(c *ui.Context) float32 {
	height := float32(52)
	if runtime.GOOS == "darwin" && !a.separateTitleBar {
		height = max(height, c.TitleBar().Height+30)
	}
	return height
}

// navHeader centers the logo, wordmark and Settings button between the macOS window-control band and
// the separator below. TitleBar reports AppKit's actual reserved band (and is
// zero in full screen); do not infer the controls' position from an x inset.
// Keep the usual 52-DIP header, allowing 30 DIPs below taller control bands
// for the existing 17-point wordmark and balanced breathing room.
func (a *App) navHeader(c *ui.Context, p uikit.Palette) {
	top, bottom := float32(8), float32(6)
	left, right := float32(14), float32(12)
	if runtime.GOOS == "darwin" && !a.separateTitleBar {
		top, bottom = c.TitleBar().Height, 0
		left, right = 12, 14
	}
	m := a.msg()
	ui.Row(c).Padding(top, right-6, bottom, left).Gap(8).Height(a.workbenchHeaderHeight(c)).Shrink(0).AlignItems(ui.Center).Children(func() {
		// The drag handle is laid out first so the Settings button, drawn
		// after it, stays on top and keeps its clicks.
		windowDragBrandInset(c, left, navSettingsReserve)
		if logo := brand.Logo(); logo != nil {
			ui.Image(c, logo).Size(20, 20).Shrink(0).Label("sidebar-logo")
		}
		ui.Text(c, "GoTo").Bold().FontSize(uikit.UIFontSize(c, 17)).TextColor(p.Text).SingleLine().Grow(1).MinWidth(0)
		b := uikit.IconButton(c, p, iconSettings, m.OpenSettingsTip).Shrink(0).Label(m.Settings)
		if b.Clicked() {
			a.showSettings = true
		}
	})
}

// navSettingsReserve keeps the brand drag handle clear of the Settings
// button at the right end of the header (button plus the header's padding).
const navSettingsReserve = float32(uikit.IconSizeDefault + 16 + 8)

// filterBox draws the sidebar filter (§3): a 32-tall search row with a live
// match count and Esc to clear. Typing filters the whole tree.
func (a *App) filterBox(c *ui.Context, p uikit.Palette, m *messages) {
	ui.Column(c).Padding(4, 10, 6, 10).Children(func() {
		r := ui.Row(c).Height(32).Radius(9).BorderWidth(1).BorderColor(p.Hairline).
			Background(p.Sidebar).AlignItems(ui.Center).Padding(0, 8).Gap(6).Label("sidebar-search")
		r.Children(func() {
			ui.Icon(c, uikit.IconSearch).FontSize(14).TextColor(p.Muted)
			in := ui.TextInputBase(c, &a.filterQuery).Grow(1).MinWidth(0).Padding(0).AlignSelf(ui.Stretch).Placeholder(m.FilterPlaceholder).Label("sidebar-search-input")
			if a.filterFocus {
				in.Focus()
				a.filterFocus = false
			}
			in.OnShortcut(0, ui.KeyEscape, func() { a.filterQuery = "" })
			if a.filtering() {
				ui.Text(c, strconv.Itoa(a.matchCount())).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Faint).SingleLine()
			}
		})
		if r.FocusWithin() {
			r.BorderColor(p.Focus)
		}
	})
}

// matchCount counts matching requests and documents for the filter's hit badge.
func (a *App) matchCount() int {
	if a.ps == nil || a.ps.project == nil {
		return 0
	}
	n := 0
	for _, e := range a.ps.project.Requests {
		if a.reqMatch(e) {
			n++
		}
	}
	for _, d := range a.ps.project.Docs {
		if a.docMatch(d) {
			n++
		}
	}
	return n
}
