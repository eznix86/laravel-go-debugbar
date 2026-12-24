package debugbar

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// Filter selects summaries from the history.
type Filter struct {
	Method string
	URI    string
	IP     string
	Kind   Kind
	Offset int
	Limit  int
}

func (f Filter) matches(s Summary) bool {
	return (f.Method == "" || strings.EqualFold(f.Method, s.Method)) &&
		(f.URI == "" || wildcard(f.URI, s.URI)) &&
		(f.IP == "" || (s.IP != nil && *s.IP == f.IP)) &&
		(f.Kind == "" || f.Kind == s.Kind)
}

// History keeps the records in a [Storage].
type History struct {
	storage  Storage
	cfg      Config
	lastID   atomic.Uint64
	disabled []string
}

func newHistory(storage Storage, cfg Config) *History {
	disabled := make([]string, 0, len(cfg.DisabledCollectors))
	for _, name := range cfg.DisabledCollectors {
		disabled = append(disabled, strings.ToLower(strings.TrimSpace(name)))
	}

	return &History{storage: storage, cfg: cfg, disabled: disabled}
}

func (h *History) nextID() uint64 {
	now := uint64(time.Now().UnixMicro())
	for {
		last := h.lastID.Load()
		next := max(now, last+1)
		if h.lastID.CompareAndSwap(last, next) {
			return next
		}
	}
}

func (h *History) store(ctx context.Context, rec *Record, c collected, collectors []Collector) error {
	recorded := len(c.queries)
	rec.Queries = h.flag(c.queries)
	rec.QueriesExcluded = c.queriesExcluded + recorded - len(rec.Queries)
	rec.Messages = orEmpty(c.messages)
	rec.Activity = orEmpty(c.activity)
	rec.Measures = orEmpty(c.measures)
	rec.Custom = orEmpty(c.custom)
	rec.AI = c.ai.finish(rec.DurationMS)
	for _, collector := range collectors {
		if entry, ok := collector.Collect(rec); ok {
			rec.Custom = pushCustom(rec.Custom, collector.Name(), entry)
		}
	}
	h.strip(rec)

	if err := h.storage.Save(ctx, rec); err != nil {
		return err
	}

	return h.storage.Prune(ctx, max(h.cfg.History, 1), h.oldestKeptID())
}

func (h *History) oldestKeptID() uint64 {
	if h.cfg.HistoryHours <= 0 {
		return 0
	}

	return uint64(time.Now().Add(-time.Duration(h.cfg.HistoryHours) * time.Hour).UnixMicro())
}

// Find returns the record with id.
func (h *History) Find(ctx context.Context, id uint64) (*Record, error) {
	rec, err := h.storage.Find(ctx, id)
	if rec == nil {
		return nil, err
	}
	found := *rec
	found.Phases = slices.Clone(orEmpty(rec.Phases))
	for i := range found.Phases {
		found.Phases[i].Includes = orEmpty(found.Phases[i].Includes)
	}

	return &found, err
}

// Latest returns the newest record, or nil.
func (h *History) Latest(ctx context.Context) (*Record, error) {
	summaries, err := h.storage.Summaries(ctx)
	if err != nil || len(summaries) == 0 {
		return nil, err
	}

	return h.Find(ctx, summaries[0].ID)
}

// Summaries returns the summaries that match filter, newest first.
func (h *History) Summaries(ctx context.Context, filter Filter) ([]Summary, error) {
	all, err := h.storage.Summaries(ctx)
	if err != nil {
		return nil, err
	}
	matched := []Summary{}
	skipped := 0
	for _, summary := range all {
		if !filter.matches(summary) {
			continue
		}
		if skipped < filter.Offset {
			skipped++
			continue
		}
		if filter.Limit > 0 && len(matched) == filter.Limit {
			break
		}
		matched = append(matched, summary)
	}

	return matched, nil
}

// Clear deletes every record.
func (h *History) Clear(ctx context.Context) error {
	return h.storage.Clear(ctx)
}

func (h *History) flag(queries []Query) []Query {
	type shape struct{ sql, bindings string }
	seen := map[shape]int{}
	for _, q := range queries {
		seen[shape{q.SQL, strings.Join(q.Bindings, "\x00")}]++
	}
	for i := range queries {
		q := &queries[i]
		q.Duplicate = !q.BindingsHidden && seen[shape{q.SQL, strings.Join(q.Bindings, "\x00")}] > 1
		q.Slow = q.DurationMS >= float64(h.cfg.SlowQueryMS)
	}
	if h.cfg.OnlySlowQueries {
		queries = slices.DeleteFunc(queries, func(q Query) bool { return !q.Slow })
	}

	return orEmpty(queries)
}

func (h *History) off(collector string) bool {
	return slices.Contains(h.disabled, collector)
}

func (h *History) strip(rec *Record) {
	if h.off("queries") {
		rec.QueriesExcluded += len(rec.Queries)
		rec.Queries = []Query{}
	}
	if h.off("messages") {
		rec.Messages = []MessageEntry{}
	}
	if h.off("timeline") {
		rec.Measures, rec.Phases = []MeasureEntry{}, []Phase{}
	}
	if h.off("headers") {
		rec.RequestHeaders, rec.ResponseHeaders = Pairs{}, Pairs{}
	}
	if h.off("cookies") {
		rec.Cookies = Pairs{}
	}
	if h.off("session") {
		rec.Session = nil
	}
	if h.off("user") {
		rec.User = nil
	}
	if h.off("body") {
		rec.RequestBody = nil
	}
	if h.off("environment") {
		rec.Environment = nil
	}
	if h.off("memory") {
		rec.MemoryPeakBytes = nil
	}
	if h.off("route") {
		rec.Route, rec.RouteName, rec.Handler, rec.HandlerLocation, rec.Middleware = nil, nil, nil, nil, []string{}
		phases := slices.Clone(rec.Phases)
		for i := range phases {
			if phases[i].Kind == PhaseHandler {
				phases[i].Detail, phases[i].Includes = "", []string{}
			}
		}
		rec.Phases = phases
	}
	if h.off("inertia") {
		rec.InertiaComponent, rec.InertiaProps, rec.InertiaPageFile = nil, nil, nil
	}
	if h.off("ai") {
		rec.AI = []AISpan{}
	}
	rec.Activity = slices.DeleteFunc(rec.Activity, func(a Activity) bool { return h.off(string(a.Kind)) })
}

func pushCustom(tabs []CustomTab, name string, entry any) []CustomTab {
	for i := range tabs {
		if tabs[i].Name == name {
			tabs[i].Entries = append(tabs[i].Entries, entry)
			return tabs
		}
	}

	return append(tabs, CustomTab{Name: name, Entries: []any{entry}})
}

func orEmpty[T any](values []T) []T {
	if values == nil {
		return []T{}
	}

	return values
}

func wildcard(pattern, value string) bool {
	parts := strings.Split(pattern, "*")
	rest, ok := strings.CutPrefix(value, parts[0])
	if !ok {
		return false
	}
	parts = parts[1:]
	if len(parts) == 0 {
		return rest == ""
	}
	for i, part := range parts {
		if i == len(parts)-1 {
			return strings.HasSuffix(rest, part)
		}
		at := strings.Index(rest, part)
		if at < 0 {
			return false
		}
		rest = rest[at+len(part):]
	}

	return true
}
