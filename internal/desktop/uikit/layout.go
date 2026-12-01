package uikit

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Shared logical-DIP metrics. See design/foundations.md; code editors and the
// fixed native window controls deliberately use their own metrics.
const (
	SpaceUnit     float32 = 4
	GapRelated    float32 = 8
	GapFields     float32 = 12
	GapSections   float32 = 16
	DialogPadding float32 = 20
	RadiusControl float32 = 8
	RadiusDialog  float32 = 12
	HeightCompact float32 = 28
	HeightControl float32 = 32
	TypeTitle     float32 = 16
	TypeSection   float32 = 13
	TypeBody      float32 = 13
	TypeCaption   float32 = 12
	TypeMeta      float32 = 11
)

// ControlHeight grows with the user interface font rather than clipping its
// natural line box. Context zoom is applied later by MyGo, exactly once.
func ControlHeight(c *ui.Context) float32 {
	return max(HeightControl, float32(math.Ceil(float64((UIFontSize(c, TypeBody)*1.5+12)/4)))*4)
}

func Button(c *ui.Context, label string) ui.Element {
	return ActionCursor(ui.Button(c, label)).Height(ControlHeight(c)).Padding(4, 12).
		Radius(RadiusControl).FontSize(UIFontSize(c, TypeBody)).AlignItems(ui.Center)
}
func DialogTitle(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(UIFontSize(c, TypeTitle)).FontWeight(600).LetterSpacing(0).
		TextColor(PaletteFor(c.Theme()).Text)
}
func SectionTitle(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(UIFontSize(c, TypeSection)).FontWeight(600).LetterSpacing(0).
		TextColor(PaletteFor(c.Theme()).Text)
}

// Modal retains MyGo's DialogBase focus trap, escape/click-outside dismissal
// and Dismissed result, but gives all GoRequest dialogs one shell. The 20-DIP
// padding and 20-DIP window margin preserve the settings' established geometry.
func Modal(c *ui.Context, open *bool, body func()) ui.Element {
	return ui.DialogBase(c, open, func(back, panel ui.Element) {
		p := PaletteFor(c.Theme())
		w, h := c.Size()
		back.Background(ui.RGBA(0, 0, 0, .32))
		panel.Padding(DialogPadding).Gap(GapFields).Radius(RadiusDialog).Background(p.BG).
			Border(1, p.Hairline).MaxWidth(max(1, w-40)).MaxHeight(max(1, h-40)).
			Shadow(0, 8, 24, 0, p.CardShade)
		body()
	})
}

// DialogSize returns the usable inner content box, accounting for the shell
// and viewport margin. In particular no positive minimum can force overflow.
func DialogSize(c *ui.Context, width, height float32) (float32, float32) {
	w, h := c.Size()
	return min(width, max(1, w-82)), min(height, max(1, h-82))
}
func DialogContent(c *ui.Context, width, height float32) ui.Element {
	w, h := DialogSize(c, width, height)
	return ui.Column(c).Width(w).Height(h).Gap(GapSections).MinHeight(0).Label("tool-dialog-content")
}

func DialogWidth(c *ui.Context) float32 { w, _ := c.Size(); return max(1, w-82) }

// FormSegmented has the standard form-control height while retaining the
// compact radio group's keyboard and accessibility semantics.
func FormSegmented(c *ui.Context, p Palette, selected *int, labels []string) (ui.Element, bool) {
	parts := ui.SegmentedBase(c, selected, len(labels))
	track := parts.Track.MinHeight(ControlHeight(c)).Padding(2).Gap(2).Wrap().Radius(RadiusControl).
		Background(p.Sidebar).Border(1, p.Hairline)
	track.Children(func() {
		for i, label := range labels {
			segment := ActionCursor(parts.Segment(i)).Height(ControlHeight(c)-6).Padding(0, 10).Radius(6).AlignItems(ui.Center).Label(label)
			face, ink := ui.Transparent, p.Muted
			switch {
			case segment.IsDisabled():
				ink = p.Faint
			case i == *selected:
				face, ink = capsuleColor(p), p.Text
			case segment.Pressed():
				face = p.Press
			case segment.Hovered():
				face = p.Hover
			}
			segment.Background(face).Children(func() { ui.Text(c, label).FontSize(UIFontSize(c, TypeBody)).TextColor(ink).SingleLine() })
		}
	})
	return track, track.Changed()
}

// DialogContentAuto keeps short/empty tool dialogs proportional to their
// actual content, with a scroll cap instead of an unconditional tall slab.
func DialogContentAuto(c *ui.Context, width, height float32) ui.Element {
	w, h := DialogSize(c, width, height)
	return ui.Column(c).Width(w).MaxHeight(h).Gap(GapSections).MinHeight(0).Label("tool-dialog-content")
}
