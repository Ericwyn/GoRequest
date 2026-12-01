package desktop

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

// batchState is one window's batch send panel. It lives only in memory: the
// variable table and the results are dropped with the window.
type batchState struct {
	open bool
	tab  *Tab

	mode         int
	countText    string
	concText     string
	intervalText string
	stopOnFail   bool
	tableText    string

	running    bool
	canceled   bool
	cancel     context.CancelFunc
	generation uint64
	total      int
	results    []*batchResult
	selected   int

	notice       string
	exportNotice string

	// confirm holds targets the policy wants confirmed; pending is the batch
	// waiting on that confirmation.
	confirm      []batchTarget
	pending      []batchJob
	pendingNeeds []bool
	pendingCfg   batchRunConfig

	list ui.ListState

	// Tests replace the network call and run the batch on the calling
	// goroutine.
	testExec batchExecFunc
	testSync bool
}

func newBatchState() *batchState {
	return &batchState{countText: "10", concText: "1", intervalText: "0", selected: -1}
}

// openBatch shows the batch panel for tab, keeping the window's earlier
// settings and variable table. Results from another request are cleared.
func (a *App) openBatch(tab *Tab) {
	if a == nil || tab == nil || tab.Kind != "request" {
		return
	}
	if isWebSocketTab(tab) {
		a.status = a.batchMsg().Unsupported
		return
	}
	if a.batch == nil {
		a.batch = newBatchState()
	}
	s := a.batch
	if s.tab != tab && !s.running {
		s.results, s.total, s.selected = nil, 0, -1
		s.notice, s.exportNotice = "", ""
		s.confirm, s.pending, s.pendingNeeds = nil, nil, nil
	}
	s.tab = tab
	s.open = true
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Update(func() {})
	}
}

func (a *App) openBatchForActive() {
	if a == nil || a.ps == nil {
		return
	}
	if tab := a.ps.activeTab(); tab != nil && tab.Kind == "request" && !isWebSocketTab(tab) {
		a.openBatch(tab)
	}
}

// closeBatch hides the panel and stops a run, so no invisible batch keeps
// sending.
func (a *App) closeBatch() {
	s := a.batch
	if s == nil {
		return
	}
	s.open = false
	if s.cancel != nil {
		s.cancel()
	}
	s.confirm, s.pending, s.pendingNeeds = nil, nil, nil
}

func (a *App) stopBatch() {
	if s := a.batch; s != nil && s.cancel != nil {
		s.canceled = true
		s.cancel()
	}
}

// startBatch validates the settings, builds every run's plan from the tab's
// current (possibly unsaved) state, checks the target policy and starts.
func (a *App) startBatch() {
	s := a.batch
	if s == nil || s.running || s.tab == nil {
		return
	}
	m := a.batchMsg()
	s.notice, s.exportNotice = "", ""
	s.confirm, s.pending, s.pendingNeeds = nil, nil, nil
	tab := s.tab
	ps := tab.Owner
	if ps == nil {
		ps = a.ps
	}
	if ps == nil || ps.indexOfTab(tab) < 0 {
		return
	}
	if err := a.CanSendTab(tab); err != nil {
		s.notice = err.Error()
		return
	}
	conc, ok := parseBoundedInt(s.concText, 1, batchMaxConcurrency)
	if !ok {
		s.notice = fmt.Sprintf(m.ErrConcurrency, batchMaxConcurrency)
		return
	}
	interval, ok := parseBoundedInt(s.intervalText, 0, batchMaxIntervalMs)
	if !ok {
		s.notice = fmt.Sprintf(m.ErrInterval, batchMaxIntervalMs)
		return
	}
	var rows [][]batchVar
	if s.mode == batchModeTable {
		_, parsed, err := parseBatchTable(s.tableText, m)
		if err != nil {
			s.notice = err.Error()
			return
		}
		rows = parsed
	} else {
		n, ok := parseBoundedInt(s.countText, 1, batchMaxRuns)
		if !ok {
			s.notice = fmt.Sprintf(m.ErrCount, batchMaxRuns)
			return
		}
		rows = make([][]batchVar, n)
	}

	jobs, err := a.buildBatchJobs(tab, rows)
	if err != nil {
		s.notice = err.Error()
		return
	}
	denied, confirm, needs, err := batchPolicyCheck(jobs, ps.currentEnv(), tabHasEffectiveCredentials(ps.project, tab))
	if err != nil {
		s.notice = err.Error()
		return
	}
	if len(denied) > 0 {
		s.notice = fmt.Sprintf(m.ErrDeniedFmt, denied[0].Origin, denied[0].Reasons)
		return
	}
	cfg := batchRunConfig{concurrency: conc, interval: time.Duration(interval) * time.Millisecond, stopOnFail: s.stopOnFail}
	if len(confirm) > 0 {
		s.confirm, s.pending, s.pendingNeeds = confirm, jobs, needs
		s.pendingCfg = cfg
		return
	}
	a.launchBatch(jobs, cfg)
}

// confirmBatch runs the batch waiting on a policy confirmation. The approval
// covers only each job's initial hop; redirects are still checked one by one.
func (a *App) confirmBatch() {
	s := a.batch
	if s == nil || len(s.pending) == 0 {
		return
	}
	jobs, needs, cfg := s.pending, s.pendingNeeds, s.pendingCfg
	s.confirm, s.pending, s.pendingNeeds = nil, nil, nil
	for i := range jobs {
		if i < len(needs) && needs[i] && jobs[i].plan != nil && jobs[i].plan.Network != nil {
			jobs[i].plan.Network.Confirmed = true
		}
	}
	a.launchBatch(jobs, cfg)
}

// buildBatchJobs builds one plan per row. A repeat batch builds the plan once
// and gives each run its own copy of the options.
func (a *App) buildBatchJobs(tab *Tab, rows [][]batchVar) ([]batchJob, error) {
	m := a.batchMsg()
	ctx := context.Background()
	jobs := make([]batchJob, 0, len(rows))
	var shared *batchJob
	for i, row := range rows {
		if len(row) == 0 && shared != nil {
			jobs = append(jobs, batchJob{index: i, plan: clonePlan(shared.plan), red: shared.red})
			continue
		}
		var opts *core.ResolveOptions
		if len(row) > 0 {
			over := make(map[string]string, len(row))
			for _, v := range row {
				over[v.Name] = v.Value
			}
			opts = &core.ResolveOptions{OverrideVars: over}
		}
		req, plan, red, err := a.buildTabPlanWith(ctx, tab, opts)
		if err != nil {
			if red != nil {
				err = red.RedactError(err)
			}
			return nil, fmt.Errorf(m.ErrBuildFmt, i+1, err)
		}
		a.attachNetworkToPlan(tab, req, plan, red)
		if plan.Network != nil {
			// Batch runs never reuse a single send's confirmation, and their
			// results are not history, so they stay redacted.
			plan.Network.Confirmed = false
			plan.Network.UnredactedResult = false
			plan.Network.Stream = nil
		}
		job := batchJob{index: i, vars: row, plan: plan, red: red}
		jobs = append(jobs, job)
		if len(row) == 0 {
			shared = &jobs[len(jobs)-1]
		}
	}
	return jobs, nil
}

func clonePlan(p *core.Plan) *core.Plan {
	if p == nil {
		return nil
	}
	c := *p
	if p.Network != nil {
		n := *p.Network
		c.Network = &n
	}
	return &c
}

// launchBatch starts the run. Results are posted to this window in groups,
// and a run left behind by a newer one, a closed panel or a closed window is
// ignored.
func (a *App) launchBatch(jobs []batchJob, cfg batchRunConfig) {
	s := a.batch
	ctx, cancel := context.WithCancel(context.Background())
	s.generation++
	gen := s.generation
	s.cancel, s.running, s.canceled = cancel, true, false
	s.total = len(jobs)
	s.results = make([]*batchResult, len(jobs))
	s.selected = -1
	exec := s.testExec
	if exec == nil {
		exec = func(ctx context.Context, plan *core.Plan) (*core.ExecResult, error) {
			return core.Execute(ctx, plan, nil)
		}
	}
	key := weak.Make(a)
	apply := func(rs []batchResult, finished bool) {
		owner := key.Value()
		if owner == nil || owner.closed || owner.batch == nil || owner.batch.generation != gen {
			return
		}
		st := owner.batch
		for i := range rs {
			r := rs[i]
			if r.Index >= 0 && r.Index < len(st.results) {
				st.results[r.Index] = &r
			}
		}
		if finished {
			st.running = false
			st.cancel = nil
			stats := computeBatchStats(st.results)
			bm := owner.batchMsg()
			owner.status = bm.Title + " · " + fmt.Sprintf(bm.SummaryFmt, stats.done, st.total, stats.ok, stats.failed)
			if st.canceled {
				st.notice = bm.Canceled
			}
		}
	}
	if s.testSync {
		runBatchJobs(ctx, jobs, cfg, exec, func(r batchResult) { apply([]batchResult{r}, false) })
		cancel()
		apply(nil, true)
		return
	}
	win := a.win
	var (
		mu        sync.Mutex
		buf       []batchResult
		scheduled bool
	)
	flush := func() {
		mu.Lock()
		rs := buf
		buf, scheduled = nil, false
		mu.Unlock()
		apply(rs, false)
	}
	post := func(fn func()) {
		if win != nil && !win.IsDestroyed() {
			win.Update(fn)
		}
	}
	emit := func(r batchResult) {
		mu.Lock()
		buf = append(buf, r)
		need := !scheduled
		scheduled = true
		mu.Unlock()
		if need {
			post(flush)
		}
	}
	go func() {
		runBatchJobs(ctx, jobs, cfg, exec, emit)
		cancel()
		post(func() {
			flush()
			apply(nil, true)
		})
	}()
}

// batchModal renders the panel while it is open for a request tab that still
// exists.
func (a *App) batchModal(c *ui.Context, t *ui.Theme) {
	s := a.batch
	if s == nil || !s.open {
		return
	}
	if s.tab == nil || s.tab.Owner == nil || s.tab.Owner.indexOfTab(s.tab) < 0 {
		a.closeBatch()
		return
	}
	m := a.batchMsg()
	p := uikit.PaletteFor(t)
	modal := uikit.Modal(c, &s.open, func() {
		_, winH := c.Size()
		uikit.DialogContentAuto(c, 1080, 740).Height(min(float32(740), max(1, winH-82))).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Shrink(0).Children(func() {
				uikit.DialogTitle(c, m.Title).Shrink(0)
				ui.Text(c, strings.ToUpper(s.tab.Method)).FontSize(uikit.UIFontSize(c, 12)).FontWeight(700).
					TextColor(uikit.MethodColor(s.tab.Method, p)).Shrink(0)
				ui.Text(c, s.tab.Title).FontSize(uikit.UIFontSize(c, 13)).TextColor(p.Muted).SingleLine().Grow(1).MinWidth(0)
				if uikit.ActionCursor(uikit.Button(c, m.Close)).Shrink(0).Clicked() {
					a.closeBatch()
				}
			})
			ui.Row(c).Gap(16).FillWidth().Grow(1).MinHeight(0).Children(func() {
				ui.Scroll(c).Width(300).FillHeight().Shrink(0).Label("batch-config").Children(func() {
					a.batchConfig(c, t, p, s, m)
				})
				ui.Box(c).Width(1).FillHeight().Background(p.Hairline).Shrink(0)
				ui.Column(c).Grow(1).MinWidth(0).FillHeight().Gap(8).Label("batch-results").Children(func() {
					a.batchResults(c, t, p, s, m)
				})
			})
		})
	})
	if modal.Dismissed() || !s.open {
		a.closeBatch()
	}
}

func (a *App) batchConfig(c *ui.Context, t *ui.Theme, p uikit.Palette, s *batchState, m *batchMessages) {
	small := uikit.UIFontSize(c, 12)
	label := func(text string) {
		ui.Text(c, text).FontSize(small).FontWeight(600).TextColor(p.Muted)
	}
	ui.Column(c).Gap(10).FillWidth().Padding(0, 8, 0, 0).Children(func() {
		ui.Column(c).Gap(6).FillWidth().Disabled(s.running).Children(func() {
			label(m.Run)
			uikit.NativeSegmented(c, &s.mode, m.ModeRepeat, m.ModeTable)
		})
		if s.mode == batchModeTable {
			ui.Column(c).Gap(6).FillWidth().Disabled(s.running).Children(func() {
				label(m.TableLabel)
				uikit.TextArea(c, &s.tableText).Height(190).FillWidth().Font(a.codeFont()).
					FontSize(uikit.UIFontSize(c, 12)).Placeholder("id,name\n1,alice\n2,bob").Label("batch-table")
				ui.Text(c, m.TableHint).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted)
			})
		} else {
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Disabled(s.running).Children(func() {
				ui.Text(c, m.Count).FontSize(small).TextColor(p.Muted).Grow(1)
				uikit.TextInput(c, &s.countText).Width(110).Font("monospace").Label("batch-count")
			})
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Disabled(s.running).Children(func() {
			ui.Text(c, m.Concurrency).FontSize(small).TextColor(p.Muted).Grow(1)
			uikit.TextInput(c, &s.concText).Width(110).Font("monospace").Placeholder("1").Label("batch-concurrency")
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Disabled(s.running).Children(func() {
			ui.Text(c, m.Interval).FontSize(small).TextColor(p.Muted).Grow(1)
			uikit.TextInput(c, &s.intervalText).Width(110).Font("monospace").Placeholder("0").Label("batch-interval")
		})
		ui.Box(c).Disabled(s.running).Children(func() {
			uikit.ActionCursor(ui.Checkbox(c, &s.stopOnFail, m.StopOnFail))
		})
		if undef := a.batchUndefined(s); len(undef) > 0 {
			ui.Text(c, fmt.Sprintf(m.UndefinedFmt, strings.Join(undef, ", "))).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Warning)
		}
		if s.notice != "" {
			ui.Text(c, s.notice).FontSize(small).TextColor(t.Danger).Label("batch-notice")
		}
		if len(s.confirm) > 0 {
			ui.Column(c).Gap(6).Padding(8, 10).Radius(8).BorderWidth(1).BorderColor(p.Warning).FillWidth().Children(func() {
				ui.Text(c, m.ConfirmTitle).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Text)
				for _, tg := range s.confirm {
					ui.Text(c, "• "+tg.Origin+"  "+tg.Reasons).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted)
				}
				ui.Row(c).Gap(8).Justify(ui.End).FillWidth().Children(func() {
					if uikit.ActionCursor(uikit.Button(c, a.msg().Cancel)).Clicked() {
						s.confirm, s.pending, s.pendingNeeds = nil, nil, nil
					}
					if uikit.ActionCursor(uikit.PrimaryButton(c, fmt.Sprintf(m.ConfirmRunFmt, len(s.pending)))).Clicked() {
						a.confirmBatch()
					}
				})
			})
		}
		if s.running {
			if uikit.ActionCursor(uikit.Button(c, m.Stop)).FillWidth().Label("batch-stop").Clicked() {
				a.stopBatch()
			}
		} else if len(s.confirm) == 0 {
			if uikit.ActionCursor(uikit.PrimaryButton(c, fmt.Sprintf(m.StartFmt, a.batchPlannedRuns(s)))).FillWidth().Label("batch-start").Clicked() {
				a.startBatch()
			}
		}
		ui.Text(c, m.NoHistory).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Faint)
	})
}

// batchPlannedRuns is the run count the Send button shows, or 0 while the
// settings are invalid.
func (a *App) batchPlannedRuns(s *batchState) int {
	if s.mode == batchModeTable {
		_, rows, err := parseBatchTable(s.tableText, a.batchMsg())
		if err != nil {
			return 0
		}
		return len(rows)
	}
	n, ok := parseBoundedInt(s.countText, 1, batchMaxRuns)
	if !ok {
		return 0
	}
	return n
}

// batchUndefined lists the request's undefined variables the table does not
// supply.
func (a *App) batchUndefined(s *batchState) []string {
	undef := a.undefinedFor(s.tab)
	if len(undef) == 0 {
		return nil
	}
	have := map[string]bool{}
	if s.mode == batchModeTable {
		if names, _, err := parseBatchTable(s.tableText, a.batchMsg()); err == nil {
			for _, n := range names {
				have[n] = true
			}
		}
	}
	var out []string
	for _, n := range undef {
		if !have[n] {
			out = append(out, "{{"+n+"}}")
		}
	}
	return out
}

func (a *App) batchResults(c *ui.Context, t *ui.Theme, p uikit.Palette, s *batchState, m *batchMessages) {
	small := uikit.UIFontSize(c, 12)
	stats := computeBatchStats(s.results)
	ui.Row(c).Gap(10).AlignItems(ui.Center).FillWidth().Shrink(0).Wrap().Children(func() {
		switch {
		case s.running:
			ui.Text(c, fmt.Sprintf(m.RunningFmt, stats.done, s.total)).FontSize(small).FontWeight(600).TextColor(p.Text).Label("batch-summary")
		case s.total > 0:
			ui.Text(c, fmt.Sprintf(m.SummaryFmt, stats.done, s.total, stats.ok, stats.failed)).FontSize(small).FontWeight(600).TextColor(p.Text).Label("batch-summary")
		}
		if stats.hasLatency {
			ui.Text(c, fmt.Sprintf(m.LatencyFmt, formatDuration(stats.p50), formatDuration(stats.p95))).FontSize(small).TextColor(p.Muted)
		}
		ui.Box(c).Grow(1)
		if stats.done > 0 && !s.running {
			if uikit.ActionCursor(uikit.Button(c, m.CopyCSV)).Clicked() {
				a.copyToClipboard(c, string(batchCSV(s.results)))
			}
			if uikit.ActionCursor(uikit.Button(c, m.ExportCSV)).Clicked() {
				a.exportBatchCSV()
			}
		}
	})
	if s.exportNotice != "" {
		ui.Text(c, s.exportNotice).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted).Shrink(0)
	}
	if s.running && s.total > 0 {
		frac := float32(stats.done) / float32(s.total)
		ui.Box(c).Height(3).FillWidth().Radius(2).Background(p.Hover).Shrink(0).Children(func() {
			ui.Box(c).Height(3).WidthPercent(frac * 100).Radius(2).Background(p.Accent)
		})
	}

	done := make([]*batchResult, 0, len(s.results))
	for _, r := range s.results {
		if r != nil {
			done = append(done, r)
		}
	}
	if len(done) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
			ui.Text(c, m.Empty).FontSize(small).TextColor(p.Muted)
		})
		return
	}
	cols := func(idx, vars, status, dur, size func()) {
		ui.Box(c).Width(48).Shrink(0).Children(idx)
		ui.Box(c).Grow(1).MinWidth(0).Children(vars)
		ui.Box(c).Width(72).Shrink(0).Children(status)
		ui.Box(c).Width(84).Shrink(0).Children(dur)
		ui.Box(c).Width(84).Shrink(0).Children(size)
	}
	head := func(s string) func() {
		return func() {
			ui.Text(c, s).FontSize(uikit.UIFontSize(c, 11)).FontWeight(600).TextColor(p.Muted).SingleLine()
		}
	}
	ui.Row(c).Padding(0, 10).Height(24).AlignItems(ui.Center).FillWidth().Shrink(0).BorderWidth(0, 0, 1, 0).BorderColor(p.Hairline).Children(func() {
		cols(head(m.ColIndex), head(m.ColVars), head(m.ColStatus), head(m.ColTime), head(m.ColSize))
	})
	ui.List(c, &s.list, len(done), func(i int) {
		r := done[i]
		row := uikit.ActionCursor(ui.ButtonBase(c)).FillWidth().Height(28).Padding(0, 10).AlignItems(ui.Center).Radius(6).
			Label(fmt.Sprintf("batch-row-%d", r.Index+1))
		switch {
		case s.selected == r.Index:
			row.Background(p.Selection)
		case row.Hovered():
			row.Background(p.Hover)
		}
		row.Children(func() {
			mono := uikit.UIFontSize(c, 12)
			cols(func() {
				ui.Textf(c, "%d", r.Index+1).FontSize(mono).FontFeatures("tnum").TextColor(p.Muted)
			}, func() {
				v := batchVarsText(r.Vars)
				if v == "" {
					v = "—"
				}
				ui.Text(c, v).Font(a.codeFont()).FontSize(mono).TextColor(p.Text).SingleLine()
			}, func() {
				if r.Err != "" {
					ui.Text(c, m.ErrorLabel).FontSize(mono).FontWeight(600).TextColor(t.Danger).SingleLine()
				} else {
					uikit.StatusPill(c, p, r.Status)
				}
			}, func() {
				ui.Text(c, formatDuration(r.Duration)).FontSize(mono).FontFeatures("tnum").TextColor(p.Text).SingleLine()
			}, func() {
				if r.Err == "" {
					ui.Text(c, formatByteSize(r.Size)).FontSize(mono).FontFeatures("tnum").TextColor(p.Muted).SingleLine()
				}
			})
		})
		if row.Clicked() {
			if s.selected == r.Index {
				s.selected = -1
			} else {
				s.selected = r.Index
			}
		}
	}).Grow(1).FillWidth().MinHeight(80).Label("batch-list")

	if s.selected >= 0 && s.selected < len(s.results) && s.results[s.selected] != nil {
		a.batchDetail(c, t, p, s.results[s.selected], m)
	}
}

// batchDetailLimit caps the body text drawn in the detail pane.
const batchDetailLimit = 64 << 10

func (a *App) batchDetail(c *ui.Context, t *ui.Theme, p uikit.Palette, r *batchResult, m *batchMessages) {
	small := uikit.UIFontSize(c, 12)
	ui.Column(c).Height(260).FillWidth().Shrink(0).Gap(6).Padding(8, 10).Radius(8).
		BorderWidth(1).BorderColor(p.Hairline).Background(p.Sidebar).Label("batch-detail").Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Shrink(0).Children(func() {
			ui.Text(c, fmt.Sprintf(m.DetailFmt, r.Index+1)).FontSize(small).FontWeight(600).TextColor(p.Text)
			if r.Err == "" {
				uikit.StatusPill(c, p, r.Status)
				ui.Text(c, formatDuration(r.Duration)+" · "+formatByteSize(r.Size)).FontSize(small).TextColor(p.Muted)
			}
			if v := batchVarsText(r.Vars); v != "" {
				ui.Text(c, v).Font(a.codeFont()).FontSize(small).TextColor(p.Muted).SingleLine().Grow(1).MinWidth(0)
			}
		})
		ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
			ui.Column(c).Gap(4).FillWidth().Children(func() {
				if r.Err != "" {
					ui.Text(c, r.Err).FontSize(small).TextColor(t.Danger).Selectable()
					return
				}
				res := r.Res
				if res == nil {
					return
				}
				if len(res.Headers) > 0 {
					ui.Text(c, m.Headers).FontSize(uikit.UIFontSize(c, 11)).FontWeight(600).TextColor(p.Muted)
					var hb strings.Builder
					for _, h := range res.Headers {
						hb.WriteString(h[0] + ": " + h[1] + "\n")
					}
					ui.Text(c, strings.TrimRight(hb.String(), "\n")).Font(a.codeFont()).FontSize(small).TextColor(p.Text).Selectable()
				}
				ui.Text(c, m.Body).FontSize(uikit.UIFontSize(c, 11)).FontWeight(600).TextColor(p.Muted)
				if res.IsBinary {
					ui.Text(c, fmt.Sprintf(m.BinaryFmt, formatByteSize(r.Size))).FontSize(small).TextColor(p.Muted)
					return
				}
				body := res.Pretty
				if body == "" {
					body = string(res.Body)
				}
				cut := r.BodyCut
				if len(body) > batchDetailLimit {
					body = truncateUTF8(body, batchDetailLimit)
					cut = true
				}
				if cut {
					ui.Text(c, m.BodyCut).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Warning)
				}
				ui.Text(c, body).Font(a.codeFont()).FontSize(small).TextColor(p.Text).Selectable()
			})
		})
	})
}

// exportBatchCSV asks where to save the results and writes them there.
func (a *App) exportBatchCSV() {
	s := a.batch
	if s == nil || a.win == nil {
		return
	}
	m := a.batchMsg()
	nw, ok := a.win.(nativeWindower)
	if !ok || nw.nativeWindow() == nil {
		s.exportNotice = m.ExportUnavailable
		return
	}
	data := batchCSV(s.results)
	parent := nw.nativeWindow()
	win := a.win
	key := weak.Make(a)
	gen := s.generation
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: parent, Title: m.ExportCSV, DefaultPath: "batch-results.csv"})
		win.Update(func() {
			owner := key.Value()
			if owner == nil || owner.closed || owner.batch == nil || owner.batch.generation != gen {
				return
			}
			st := owner.batch
			switch {
			case err != nil:
				st.exportNotice = fmt.Sprintf(m.ExportFail, err)
			case path == "":
			default:
				if werr := os.WriteFile(path, data, 0o644); werr != nil {
					st.exportNotice = fmt.Sprintf(m.ExportFail, werr)
				} else {
					st.exportNotice = fmt.Sprintf(m.ExportedFmt, path)
					owner.notifySuccess(owner.feedbackMsg().ExportOK)
				}
			}
		})
	}()
}
