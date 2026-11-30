package uikit

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUIFontSizeKeepsControlAndCodeMetrics(t *testing.T) {
	for _, size := range []float32{11, 14, 18, 20} {
		var result float32
		tt := ui.NewTester(func(c *ui.Context) {
			th := Theme(lightPalette, false)
			th.FontSize = size
			c.SetTheme(th)
			result = UIFontSize(c, 12)
			ui.Text(c, "Interface text").FontSize(result)
		}, 300, 100)
		tt.Frame()
		if math.Abs(float64(result-12*size/DefaultUIFontSize())) > .01 {
			t.Fatalf("wrong interface scale: %g at %g", result, size)
		}
	}
}
