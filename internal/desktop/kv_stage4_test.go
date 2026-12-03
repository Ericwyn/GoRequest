package desktop

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// kvTabFixture opens a project whose Params tab holds rows, focused on the
// requested cell through the same "focus next frame" mechanism Tab and Enter
// use.
func kvTabFixture(t *testing.T, rows []*KVRow, focusID string, focusVal bool) (*Tab, *ui.Tester) {
	t.Helper()
	a, ps := openTestProject(t, "KVStage4")
	tab := openRequestTabs(t, ps, "Alpha")[0]
	tab.Section = 0 // Params
	tab.QueryRows = rows
	tab.kvFocusID = focusID
	tab.kvFocusVal = focusVal
	tt := ui.NewTester(a.View, 1100, 820)
	tt.Frame()
	return tab, tt
}

// TestKVTabKeyToValue verifies the first leg of the §6 keyboard flow: Tab in a
// Key cell moves the caret to that row's Value, so typed text lands in Value
// and leaves the Key untouched.
func TestKVTabKeyToValue(t *testing.T) {
	row := &KVRow{ID: "row-a", Enabled: true, Name: "seed"}
	_, tt := kvTabFixture(t, []*KVRow{row, newBlankRow()}, row.ID, false)

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Type("abc")
	tt.Frame()

	if row.Value != "abc" {
		t.Fatalf("typed text did not reach Value: value=%q", row.Value)
	}
	if row.Name != "seed" {
		t.Fatalf("Key must keep its text, got %q", row.Name)
	}
}

// TestKVTabValueToNextRowKey verifies the second leg: Tab in a Value cell moves
// to the next row's Key, not its Value.
func TestKVTabValueToNextRowKey(t *testing.T) {
	first := &KVRow{ID: "row-a", Enabled: true, Name: "k1", Value: "v1"}
	second := newBlankRow()
	tab, tt := kvTabFixture(t, []*KVRow{first, second}, first.ID, true)

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Type("next")
	tt.Frame()

	if second.Name != "next" {
		t.Fatalf("Tab from Value should focus the next row's Key, got name=%q value=%q", second.Name, second.Value)
	}
	if second.Value != "" {
		t.Fatalf("Tab from Value must not focus the next Value: %q", second.Value)
	}
	if first.Name != "k1" || first.Value != "v1" {
		t.Fatalf("previous row changed: %+v", first)
	}
	// Typing in the trailing ghost Key keeps a fresh ghost row available.
	if n := len(tab.QueryRows); n != 3 {
		t.Fatalf("rows = %d, want 3 (two data rows + ghost)", n)
	}
}

// TestKVShiftTabValueToKey verifies the reverse leg: Shift+Tab in a Value cell
// returns to the same row's Key.
func TestKVShiftTabValueToKey(t *testing.T) {
	row := &KVRow{ID: "row-a", Enabled: true, Name: "k", Value: "v"}
	_, tt := kvTabFixture(t, []*KVRow{row, newBlankRow()}, row.ID, true)

	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	tt.Type("x")
	tt.Frame()

	if row.Value != "v" {
		t.Fatalf("Shift+Tab from Value must return to Key; value changed to %q", row.Value)
	}
	if !strings.Contains(row.Name, "x") {
		t.Fatalf("typed text did not reach Key: name=%q", row.Name)
	}
}

// TestKVTabFirstCellShiftTabStays verifies the flow never leaves the table: on
// the first row's Key, Shift+Tab has no previous cell to go to.
func TestKVTabFirstCellShiftTabStays(t *testing.T) {
	row := &KVRow{ID: "row-a", Enabled: true, Name: "k", Value: "v"}
	_, tt := kvTabFixture(t, []*KVRow{row, newBlankRow()}, row.ID, false)

	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	tt.Type("x")
	tt.Frame()

	if row.Name != "kx" && row.Name != "xk" {
		t.Fatalf("Shift+Tab on the first Key should keep the focus there, name=%q", row.Name)
	}
	if row.Value != "v" {
		t.Fatalf("Shift+Tab must not move to a previous row's Value: %q", row.Value)
	}
}

// TestKVPanelHeightFollowsRows verifies §6 density: the table hugs its rows
// between a usable floor and a scroll-inducing ceiling instead of filling the
// pane with blank space.
func TestKVPanelHeightFollowsRows(t *testing.T) {
	cases := []struct {
		rows int
		want float32
	}{
		{0, kvPanelFloor},
		{1, kvPanelFloor},
		{2, 2*kvRowHeight + kvPanelInset},
		{3, 3*kvRowHeight + kvPanelInset},
		{6, 6*kvRowHeight + kvPanelInset},
		{8, 8*kvRowHeight + kvPanelInset},
		{9, 9*kvRowHeight + kvPanelInset},
		{11, kvPanelCeil},
		{100, kvPanelCeil},
	}
	for _, c := range cases {
		if got := kvPanelHeight(c.rows); got != c.want {
			t.Errorf("kvPanelHeight(%d) = %v, want %v", c.rows, got, c.want)
		}
	}
	// Height grows with the content between the bounds, so the table never
	// leaves a fixed empty box as rows are added.
	if kvPanelHeight(4) <= kvPanelHeight(3) {
		t.Errorf("panel height must grow with rows: 4 rows=%v, 3 rows=%v", kvPanelHeight(4), kvPanelHeight(3))
	}
	if kvPanelHeight(12) > kvPanelCeil {
		t.Errorf("panel height %v exceeds the ceiling %v", kvPanelHeight(12), kvPanelCeil)
	}
}

// TestKVCompactTableRowsGeometry locks the high-density parameter/header form
// requested for parity with Apifox: a 28 DIP editor in a 30 DIP row at the
// default interface font, with both fields sharing one visual table line.
func TestKVCompactTableRowsGeometry(t *testing.T) {
	for _, zoom := range []float32{1, 1.3, 2} {
		a, tab := headerLayoutFixture(t)
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetZoom(zoom)
			ui.Column(c).Padding(8).Gap(4).Fill().Children(func() {
				a.kvForm(c, c.Theme(), tab, kvHeader)
			})
		}, 1200, 500)
		tt.Advance(time.Second)

		for _, row := range tab.HeaderRows {
			rowRect, ok := tt.Find("kv-row:" + row.ID)
			if !ok {
				t.Fatalf("row %s missing at zoom %g", row.ID, zoom)
			}
			key, keyOK := tt.Find("kv-key:" + row.ID)
			value, valueOK := tt.Find("kv-value:" + row.ID)
			if !keyOK || !valueOK {
				t.Fatalf("row %s editors missing at zoom %g", row.ID, zoom)
			}
			if math.Abs(float64(rowRect.H-kvRowHeight*zoom)) > .5 {
				t.Fatalf("row height = %g, want compact %g at zoom %g", rowRect.H, kvRowHeight*zoom, zoom)
			}
			if math.Abs(float64(key.H-(kvRowHeight-2)*zoom)) > .5 || math.Abs(float64(value.H-key.H)) > .5 {
				t.Fatalf("field heights differ from compact row: key=%+v value=%+v zoom=%g", key, value, zoom)
			}
			if key.X >= value.X || key.X+key.W > value.X {
				t.Fatalf("key/value overlap: key=%+v value=%+v", key, value)
			}
			if !row.isBlank() {
				remove, ok := tt.Find("kv-delete:" + row.ID)
				if !ok || math.Abs(float64(remove.W-24*zoom)) > .5 || math.Abs(float64(remove.H-24*zoom)) > .5 {
					t.Fatalf("delete control should be a compact 24 DIP icon target: %+v zoom=%g", remove, zoom)
				}
			}
		}
	}
}
