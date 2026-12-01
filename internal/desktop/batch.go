package desktop

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Ericwyn/goto/internal/core"
)

// Batch send runs the active request several times from one panel: either
// the same request N times, or once per row of a temporary variable table
// whose columns override the request's {{variables}}. It reuses the normal
// send path (plan building, auth, network settings and target policy) and
// never writes to request history. The panel state is per window and
// temporary: nothing is saved into the project.

const (
	batchMaxRuns        = 1000
	batchMaxConcurrency = 8
	batchMaxIntervalMs  = 60000
	// batchKeepBody caps the response body kept per result for the detail
	// view, so a 1000-run batch cannot hold 1000 full responses in memory.
	batchKeepBody = 256 << 10
)

const (
	batchModeRepeat = 0
	batchModeTable  = 1
)

type batchVar struct{ Name, Value string }

type batchJob struct {
	index int
	vars  []batchVar
	plan  *core.Plan
	red   *core.Redactor
}

type batchResult struct {
	Index    int
	Vars     []batchVar
	Status   int
	Duration time.Duration
	Size     int64
	Err      string
	Res      *core.ExecResult
	// BodyCut reports that Res.Body was cut to batchKeepBody for display.
	BodyCut bool
}

// ok reports a received response with a non-error status.
func (r *batchResult) ok() bool { return r != nil && r.Err == "" && r.Status > 0 && r.Status < 400 }

type batchRunConfig struct {
	concurrency int
	interval    time.Duration
	stopOnFail  bool
}

type batchExecFunc func(ctx context.Context, plan *core.Plan) (*core.ExecResult, error)

// runBatchJobs executes jobs with at most cfg.concurrency in flight, starting
// one at most every cfg.interval, and calls emit for each finished job from
// the worker goroutines. It returns once every started job has finished.
// stopOnFail stops starting new jobs after the first failure; a canceled ctx
// stops starting them too, and in-flight jobs see the cancellation.
func runBatchJobs(ctx context.Context, jobs []batchJob, cfg batchRunConfig, exec batchExecFunc, emit func(batchResult)) {
	if cfg.concurrency < 1 {
		cfg.concurrency = 1
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var (
		mu        sync.Mutex
		next      int
		nextStart time.Time
		wg        sync.WaitGroup
	)
	take := func() (batchJob, bool) {
		mu.Lock()
		if ctx.Err() != nil || next >= len(jobs) {
			mu.Unlock()
			return batchJob{}, false
		}
		job := jobs[next]
		next++
		wait := time.Duration(0)
		now := time.Now()
		if cfg.interval > 0 {
			if nextStart.After(now) {
				wait = nextStart.Sub(now)
				nextStart = nextStart.Add(cfg.interval)
			} else {
				nextStart = now.Add(cfg.interval)
			}
		}
		mu.Unlock()
		if wait > 0 {
			t := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				t.Stop()
				return batchJob{}, false
			case <-t.C:
			}
		}
		return job, true
	}
	for w := 0; w < cfg.concurrency && w < len(jobs); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				job, ok := take()
				if !ok {
					return
				}
				r := executeBatchJob(ctx, job, exec)
				emit(r)
				if cfg.stopOnFail && !r.ok() {
					stop()
				}
			}
		}()
	}
	wg.Wait()
}

func executeBatchJob(ctx context.Context, job batchJob, exec batchExecFunc) batchResult {
	r := batchResult{Index: job.index, Vars: job.vars}
	started := time.Now()
	res, err := exec(ctx, job.plan)
	if err != nil {
		if job.red != nil {
			err = job.red.RedactError(err)
		}
		r.Err = err.Error()
		r.Duration = time.Since(started)
		return r
	}
	if res == nil {
		r.Err = "no response"
		return r
	}
	r.Status, r.Duration, r.Size = res.Status, res.Duration, res.BodySize
	kept := *res
	if len(kept.Body) > batchKeepBody {
		kept.Body = append([]byte(nil), kept.Body[:batchKeepBody]...)
		r.BodyCut = true
	}
	if len(kept.Pretty) > batchKeepBody {
		kept.Pretty = ""
	}
	r.Res = &kept
	return r
}

// parseBatchTable reads a variable table: the first line names the variables
// and each following line is one run. Values are comma separated, or tab
// separated when the first line holds a tab (as pasted from a spreadsheet).
func parseBatchTable(text string, m *batchMessages) ([]string, [][]batchVar, error) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		return nil, nil, fmt.Errorf("%s", m.ErrTableEmpty)
	}
	first, _, _ := strings.Cut(text, "\n")
	r := csv.NewReader(strings.NewReader(text))
	if strings.Contains(first, "\t") {
		r.Comma = '\t'
	}
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil {
		return nil, nil, err
	}
	if len(records) == 0 {
		return nil, nil, fmt.Errorf("%s", m.ErrTableEmpty)
	}
	names := make([]string, len(records[0]))
	seen := map[string]bool{}
	for i, raw := range records[0] {
		name := strings.TrimSpace(raw)
		name = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(name, "{{"), "}}"))
		if name == "" || seen[name] {
			return nil, nil, fmt.Errorf(m.ErrTableHeader, strings.TrimSpace(raw))
		}
		if core.IsReservedNamespace(name) {
			return nil, nil, fmt.Errorf(m.ErrTableReserved, name)
		}
		seen[name] = true
		names[i] = name
	}
	var rows [][]batchVar
	for li, rec := range records[1:] {
		blank := true
		for _, v := range rec {
			if strings.TrimSpace(v) != "" {
				blank = false
				break
			}
		}
		if blank {
			continue
		}
		if len(rec) != len(names) {
			return nil, nil, fmt.Errorf(m.ErrTableRow, li+2, len(rec), len(names))
		}
		row := make([]batchVar, len(names))
		for i, v := range rec {
			row[i] = batchVar{Name: names[i], Value: v}
		}
		rows = append(rows, row)
		if len(rows) > batchMaxRuns {
			return nil, nil, fmt.Errorf(m.ErrTableRows, batchMaxRuns)
		}
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("%s", m.ErrTableNoRows)
	}
	return names, rows, nil
}

func parseBoundedInt(raw string, lo, hi int) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < lo || n > hi {
		return 0, false
	}
	return n, true
}

// batchVarsText renders a run's variables for the results table and export.
func batchVarsText(vars []batchVar) string {
	parts := make([]string, len(vars))
	for i, v := range vars {
		parts[i] = v.Name + "=" + v.Value
	}
	return strings.Join(parts, ", ")
}

type batchStats struct {
	done, ok, failed int
	p50, p95         time.Duration
	hasLatency       bool
}

func computeBatchStats(results []*batchResult) batchStats {
	var s batchStats
	var lat []time.Duration
	for _, r := range results {
		if r == nil {
			continue
		}
		s.done++
		if r.ok() {
			s.ok++
		} else {
			s.failed++
		}
		if r.Err == "" && r.Status > 0 {
			lat = append(lat, r.Duration)
		}
	}
	if len(lat) > 0 {
		sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
		s.p50, s.p95, s.hasLatency = nearestRank(lat, 50), nearestRank(lat, 95), true
	}
	return s
}

// nearestRank returns the p-th percentile of sorted by the nearest-rank rule.
func nearestRank(sorted []time.Duration, p int) time.Duration {
	k := (p*len(sorted) + 99) / 100
	if k < 1 {
		k = 1
	}
	return sorted[k-1]
}

// batchCSV exports results in run order. Values come from already redacted
// errors; variable values are exported as the user typed them.
func batchCSV(results []*batchResult) []byte {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"index", "variables", "status", "duration_ms", "size_bytes", "error"})
	for _, r := range results {
		if r == nil {
			continue
		}
		status := ""
		if r.Status > 0 {
			status = strconv.Itoa(r.Status)
		}
		_ = w.Write([]string{
			strconv.Itoa(r.Index + 1),
			batchVarsText(r.Vars),
			status,
			strconv.FormatInt(r.Duration.Milliseconds(), 10),
			strconv.FormatInt(r.Size, 10),
			r.Err,
		})
	}
	w.Flush()
	return buf.Bytes()
}

// batchTarget is one origin the target policy wants confirmed before a run.
type batchTarget struct{ Origin, Reasons string }

// planTargetURL is the URL Execute evaluates for the initial hop.
func planTargetURL(plan *core.Plan) string {
	if plan == nil {
		return ""
	}
	u, err := url.Parse(strings.TrimSpace(plan.URL))
	if err != nil {
		return plan.URL
	}
	if len(plan.Query) > 0 {
		q := u.Query()
		for _, kv := range plan.Query {
			q.Add(kv[0], kv[1])
		}
		u.RawQuery = q.Encode()
	}
	return u.String()
}

// batchPolicyCheck evaluates every job's initial hop the way Execute will.
// It returns the denied targets, and the distinct origins that need a
// confirmation. Redirect hops are still checked during the run and never
// inherit the batch confirmation.
func batchPolicyCheck(jobs []batchJob, envID string, hasCreds bool) (denied, confirm []batchTarget, needs []bool, err error) {
	seenDeny, seenConfirm := map[string]bool{}, map[string]bool{}
	needs = make([]bool, len(jobs))
	for i, job := range jobs {
		if job.plan == nil || job.plan.Network == nil || !job.plan.Network.HasTargetPolicy {
			continue
		}
		dec, err := core.EvaluateTarget(job.plan.Network.EffectiveTargetPolicy(), core.TargetCheckInput{
			URL:            planTargetURL(job.plan),
			Method:         strings.ToUpper(strings.TrimSpace(job.plan.Method)),
			EnvID:          envID,
			HasCredentials: hasCreds,
			Interactive:    true,
		})
		if err != nil {
			if job.red != nil {
				err = job.red.RedactError(err)
			}
			return nil, nil, nil, err
		}
		if dec == nil {
			continue
		}
		reasons := strings.Join(dec.Reasons, "; ")
		if job.red != nil {
			reasons = job.red.RedactString(reasons)
		}
		t := batchTarget{Origin: dec.Origin, Reasons: reasons}
		switch dec.Outcome {
		case core.DecisionDeny:
			if !seenDeny[t.Origin] {
				seenDeny[t.Origin] = true
				denied = append(denied, t)
			}
		case core.DecisionConfirmRequired:
			needs[i] = true
			if !seenConfirm[t.Origin] {
				seenConfirm[t.Origin] = true
				confirm = append(confirm, t)
			}
		}
	}
	return denied, confirm, needs, nil
}
