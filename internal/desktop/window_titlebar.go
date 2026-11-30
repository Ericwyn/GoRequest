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
	titleBarCloseIcon    = settingsSVG(`<path d="m5 5 14 14M19 5 5 19"/>`)
)

// Neutral surfaces echo the supplied GNOME reference without depending on the
// host's GTK theme. Keep every action the same color, including Close.
type titleBarColors struct {
	background, button, hover, pressed, text, focus ui.Color
}

func titleBarColorsFor(t *ui.Theme) titleBarColors {
	if t != nil && t.Dark {
		return titleBarColors{
			background: ui.Hex("#242424"), button: ui.Hex("#3c3c3c"),
			hover: ui.Hex("#4b4b4b"), pressed: ui.Hex("#565656"),
			text: ui.Hex("#eeeeec"), focus: ui.Hex("#a8a8a8"),
		}
	}
	return titleBarColors{
		background: ui.Hex("#ffffff"), button: ui.Hex("#ebebeb"),
		hover: ui.Hex("#dedede"), pressed: ui.Hex("#cecece"),
		text: ui.Hex("#303034"), focus: ui.Hex("#77777b"),
	}
}

// The bar owns its full row; the workbench toolbar and sidebar start below it.
// Only the title area drags, never the controls. HideWindowButtons keeps the
// native resize edges, unlike a frameless window.
func renderWindowTitleBar(c *ui.Context, host window, title string, m *messages) {
	controls, canControl := host.(titleBarWindow)
	// Context zoom applies to the entire native view. Counter it in layout
	// units (not a bitmap transform) so window chrome stays fixed in window
	// DIPs while content zooms, still drawing sharply at the monitor's DPI.
	unit := 1 / c.Zoom()
	colors := titleBarColorsFor(c.Theme())
	ui.Row(c).Height(40*unit).Shrink(0).FillWidth().Background(colors.background).
		Padding(0, 12*unit).Gap(6 * unit).AlignItems(ui.Center).Label("window-titlebar").Children(func() {
		windowDragRegion(c).Grow(1).AlignSelf(ui.Stretch).Justify(ui.Center).Clip().Children(func() {
			ui.Text(c, title).FontSize(12 * unit).FixedLineHeight(16 * unit).Height(16 * unit).FontWeight(600).TextColor(colors.text).SingleLine()
		})
		if titleBarButton(c, titleBarMinimizeIcon, m.WindowMinimize, colors).Disabled(!canControl).Clicked() && canControl {
			controls.Minimize()
		}
		icon, label := titleBarMaximizeIcon, m.WindowMaximize
		if canControl && controls.IsMaximized() {
			icon, label = titleBarRestoreIcon, m.WindowRestore
		}
		if titleBarButton(c, icon, label, colors).MaximizeButton().Disabled(!canControl).Clicked() && canControl {
			controls.ToggleMaximize()
		}
		if titleBarButton(c, titleBarCloseIcon, m.WindowClose, colors).Disabled(host == nil).Clicked() && host != nil {
			host.Close()
		}
	})
}

func titleBarButton(c *ui.Context, icon *ui.SVG, label string, colors titleBarColors) ui.Element {
	unit := 1 / c.Zoom()
	b := uikit.ActionCursor(ui.ButtonBase(c).Size(24*unit, 24*unit).Center().Radius(999).
		BorderWidth(0).Label(label).Tooltip(label))
	fill := colors.button
	if b.Pressed() {
		fill = colors.pressed
	} else if b.Hovered() {
		fill = colors.hover
	}
	b.Background(fill)
	if b.FocusVisible() {
		b.BorderWidth(1.5 * unit).BorderColor(colors.focus)
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(12 * unit).TextColor(colors.text)
	})
	return b
}
