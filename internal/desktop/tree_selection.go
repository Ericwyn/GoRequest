package desktop

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

// Mirror rendering order, including filter-forced folder expansion. Never use
// the unordered Requests map to calculate a Shift range.
func (a *App) visibleRequestIDs() []string {
	ps := a.ps
	if ps == nil || ps.project == nil || (!a.filtering() && ps.collapsed["requests"]) {
		return nil
	}
	var ids []string
	add := func(entries []*core.RequestEntry) {
		for _, e := range entries {
			if !a.filtering() || a.reqMatch(e) {
				ids = append(ids, "req:"+e.Request.ID)
			}
		}
	}
	add(ps.project.RootRequests())
	var walk func([]*core.CollectionEntry)
	walk = func(nodes []*core.CollectionEntry) {
		for _, n := range nodes {
			if a.filtering() && !a.folderMatch(n) {
				continue
			}
			if !a.filtering() && !ps.expanded[n.RelPath] {
				continue
			}
			add(n.Requests)
			walk(n.Children)
		}
	}
	walk(ps.project.Collections)
	return ids
}

func (a *App) syncRequestSelection() {
	ps := a.ps
	if ps == nil {
		return
	}
	visible := a.visibleRequestIDs()
	if ps.requestSelection == nil {
		ps.requestSelection = map[string]bool{}
	}
	if ps.sel != ps.requestSelectionLead {
		clear(ps.requestSelection)
		if slices.Contains(visible, ps.sel) {
			ps.requestSelection[ps.sel] = true
		}
		ps.requestAnchor = ps.sel
	}
	ps.requestSelectionLead = ps.sel
	for id := range ps.requestSelection {
		if !slices.Contains(visible, id) {
			delete(ps.requestSelection, id)
		}
	}
	if !slices.Contains(visible, ps.requestAnchor) {
		ps.requestAnchor = ""
	}
	// A selection made by other actions (new/open/context menu) is single unless
	// it is already part of the explicit multi-selection.
	if !strings.HasPrefix(ps.sel, "req:") {
		clear(ps.requestSelection)
		ps.requestAnchor = ""
	}
}

func (a *App) requestSelected(id string) bool {
	ps := a.ps
	if ps == nil {
		return false
	}
	if ps.requestSelection != nil {
		return ps.requestSelection[id]
	}
	return ps.sel == id && slices.Contains(a.visibleRequestIDs(), id)
}

func (a *App) selectRequestRow(id string, mods ui.Modifiers) {
	ps := a.ps
	visible := a.visibleRequestIDs()
	if ps == nil || !slices.Contains(visible, id) {
		return
	}
	toggle := mods&(ui.Ctrl|ui.Cmd) != 0
	extend := mods&ui.Shift != 0
	if !toggle && !extend {
		ps.requestSelection = map[string]bool{id: true}
		ps.requestAnchor = id
		ps.sel = id
		ps.requestSelectionLead = ps.sel
		if err := ps.openSelection(id); err != nil {
			a.status = err.Error()
		}
		return
	}
	if ps.requestSelection == nil {
		ps.requestSelection = map[string]bool{}
	}
	if len(ps.requestSelection) == 0 && slices.Contains(visible, ps.sel) {
		ps.requestSelection[ps.sel] = true
	}
	if extend {
		start, end := slices.Index(visible, ps.requestAnchor), slices.Index(visible, id)
		if start < 0 {
			start = end
			ps.requestAnchor = id
		}
		if !toggle {
			clear(ps.requestSelection)
		}
		for _, key := range visible[min(start, end) : max(start, end)+1] {
			ps.requestSelection[key] = true
		}
	} else {
		if ps.requestSelection[id] {
			delete(ps.requestSelection, id)
		} else {
			ps.requestSelection[id] = true
		}
		ps.requestAnchor = id
	}
	ps.sel = id
	if !ps.requestSelection[id] {
		ps.sel = ""
		for _, candidate := range visible {
			if ps.requestSelection[candidate] {
				ps.sel = candidate
				break
			}
		}
	}
	ps.requestSelectionLead = ps.sel
}

// requestMenuEntries targets the visual selection when invoked on one of its
// members. Right-clicking elsewhere first selects just that row, without
// opening a tab. Menu callbacks run only for the active context menu.
func (a *App) requestMenuEntries(e *core.RequestEntry) []*core.RequestEntry {
	ps := a.ps
	if ps == nil || e == nil || e.Request == nil {
		return nil
	}
	id := "req:" + e.Request.ID
	if !a.requestSelected(id) {
		ps.requestSelection = map[string]bool{id: true}
		ps.requestAnchor, ps.sel, ps.requestSelectionLead = id, id, id
	}
	var entries []*core.RequestEntry
	for _, key := range a.visibleRequestIDs() {
		if ps.requestSelection[key] {
			entries = append(entries, ps.project.Requests[strings.TrimPrefix(key, "req:")])
		}
	}
	if len(entries) == 0 {
		entries = append(entries, e)
	}
	return entries
}

func (a *App) selectRequestEntries(entries []*core.RequestEntry) {
	ps := a.ps
	ps.requestSelection = map[string]bool{}
	for _, e := range entries {
		ps.requestSelection["req:"+e.Request.ID] = true
	}
	ps.sel = ""
	if len(entries) > 0 {
		ps.sel = "req:" + entries[0].Request.ID
	}
	ps.requestAnchor, ps.requestSelectionLead = ps.sel, ps.sel
}
