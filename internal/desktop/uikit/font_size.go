package uikit

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// UIFontSize scales interface typography relative to its platform default,
// independent of Context.Zoom and editor fonts. Explicit code/diagram sizes
// must not use this helper.
func UIFontSize(c *ui.Context, base float32) float32 {
	if c == nil || c.Theme() == nil || c.Theme().FontSize <= 0 {
		return base
	}
	return base * c.Theme().FontSize / DefaultUIFontSize()
}
func DefaultUIFontSize() float32 {
	if runtime.GOOS == "darwin" {
		return 13
	}
	return 14
}
