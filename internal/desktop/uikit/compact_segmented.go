package uikit

import "github.com/egoist/mygo/ui"

// CompactSegmented is the dense inspector variant of the segmented family.
// Keep radio-group keyboard/focus semantics; only its visual density differs
// from NativeSegmented. Labels have intrinsic widths rather than equal columns.
func CompactSegmented(c *ui.Context, p Palette, selected *int, labels ...string) ui.Element {
	return segmentedControl(c, p, selected, labels, HeightCompact, TypeCaption, 6)
}

func segmentedControl(c *ui.Context, p Palette, selected *int, labels []string, height, fontSize, radius float32) ui.Element {
	parts := ui.SegmentedBase(c, selected, len(labels))
	track := parts.Track
	track.Height(height).Padding(2).Gap(2).Radius(radius).Background(p.Sidebar).Border(1, p.Hairline)
	track.Children(func() {
		for i, label := range labels {
			segment := ActionCursor(parts.Segment(i)).FillHeight().Padding(0, 8).Radius(4).AlignItems(ui.Center).Label(label)
			face, ink := ui.Transparent, p.Muted
			switch {
			case segment.IsDisabled():
				ink = p.Faint
			case i == *selected:
				face, ink = capsuleColor(p), p.Text
			case segment.Pressed():
				face, ink = p.Press, p.Text
			case segment.Hovered():
				face, ink = p.Hover, p.Text
			}
			segment.Background(face)
			segment.Children(func() { ui.Text(c, label).FontSize(UIFontSize(c, fontSize)).TextColor(ink).SingleLine() })
		}
	})
	return track
}
