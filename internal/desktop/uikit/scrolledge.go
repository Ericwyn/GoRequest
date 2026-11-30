package uikit

import "github.com/egoist/mygo/ui"

// ScrollEdges marks content hidden above/below a sidebar viewport with a quiet
// hairline. Do not replay the content-area background or tone/blur the rail:
// an opaque scroll-edge material creates a contrasting band on this surface.
// The overlays consume no layout space and never intercept scrolling/clicks.
func ScrollEdges(c *ui.Context, p Palette, state *ui.ScrollState) {
	topOp, botOp := float32(0), float32(0)
	if state != nil {
		if state.Y > 1 {
			topOp = 1
		}
		if state.Y < state.MaxY-1 {
			botOp = 1
		}
	}
	top := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(1).PassThrough().
		Background(p.Hairline).Label("scroll-edge-top")
	top.Opacity(top.AnimateTo("scroll-edge-top", topOp, AnimHover))
	bot := ui.Box(c).Absolute().Bottom(0).Left(0).Right(0).Height(1).PassThrough().
		Background(p.Hairline).Label("scroll-edge-bottom")
	bot.Opacity(bot.AnimateTo("scroll-edge-bottom", botOp, AnimHover))
}
