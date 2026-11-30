package desktop

import (
	"github.com/egoist/mygo/ui"

	"gorequest/internal/desktop/uikit"
)

// Keep this optional so lifecycle fakes need only implement window. Close must
// use window.Close, not quit, so the existing unsaved-edit guard still runs.
type titleBarWindow interface {
	Minimize()
	ToggleMaximize()
	IsMaximized() bool
}

func (r *realWindow) Minimize()         { r.w.Minimize() }
func (r *realWindow) ToggleMaximize()   { r.w.ToggleMaximize() }
func (r *realWindow) IsMaximized() bool { return r.w.IsMaximized() }

var (
	titleBarMinimizeIcon = settingsSVG(`<path d="M5 12h14"/>`)
	titleBarMaximizeIcon = settingsSVG(`<rect x="5" y="5" width="14" height="14" rx="1"/>`)
	titleBarRestoreIcon  = settingsSVG(`<path d="M9 5h10v10M5 9h10v10H5z"/>`)
)

// The bar owns its full row; the workbench toolbar and sidebar start below it.
// Only the title area drags, never the controls. HideWindowButtons keeps the
// native resize edges, unlike a frameless window.
func renderWindowTitleBar(c *ui.Context, host window, title string, m *messages) {
	controls, canControl := host.(titleBarWindow)
	// Context zoom applies to the entire native view. Counter it in layout
	// units (not a bitmap transform) so window chrome stays fixed in window
	// DIPs while content zooms, still drawing sharply at the monitor's DPI.
	unit := 1 / c.Zoom()
	ui.Row(c).Height(40*unit).Shrink(0).FillWidth().Background(ui.Hex("#101010")).
		Padding(0, 12*unit).Gap(6 * unit).AlignItems(ui.Center).Label("window-titlebar").Children(func() {
		windowDragRegion(c).Grow(1).AlignSelf(ui.Stretch).Justify(ui.Center).Clip().Children(func() {
			ui.Text(c, title).FontSize(12 * unit).FixedLineHeight(16 * unit).Height(16 * unit).FontWeight(600).TextColor(ui.Hex("#e8e8e8")).SingleLine()
		})
		if titleBarButton(c, titleBarMinimizeIcon, m.WindowMinimize, ui.Hex("#e5b94f")).Disabled(!canControl).Clicked() && canControl {
			controls.Minimize()
		}
		icon, label := titleBarMaximizeIcon, m.WindowMaximize
		if canControl && controls.IsMaximized() {
			icon, label = titleBarRestoreIcon, m.WindowRestore
		}
		if titleBarButton(c, icon, label, ui.Hex("#79bb74")).MaximizeButton().Disabled(!canControl).Clicked() && canControl {
			controls.ToggleMaximize()
		}
		if titleBarButton(c, uikit.IconClose, m.WindowClose, ui.Hex("#e8735e")).Disabled(host == nil).Clicked() && host != nil {
			host.Close()
		}
	})
}

func titleBarButton(c *ui.Context, icon *ui.SVG, label string, color ui.Color) ui.Element {
	unit := 1 / c.Zoom()
	b := uikit.ActionCursor(ui.ButtonBase(c).Size(24*unit, 24*unit).Center().Radius(999).
		BorderWidth(0).Background(color).Label(label).Tooltip(label))
	if b.Hovered() || b.Focused() {
		b.BorderWidth(1.5 * unit).BorderColor(ui.Hex("#ffffff"))
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(12 * unit).TextColor(ui.Hex("#171717"))
	})
	return b
}
