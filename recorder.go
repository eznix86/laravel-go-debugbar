package debugbar

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

type recorderKey struct{}

// recorder collects what one request, command or job does, while it runs.
type recorder struct {
	started time.Time
	active  atomic.Bool
	// pendingRecord is the record a command or job fills until it finishes.
	pendingRecord *Record

	mu        sync.Mutex
	collected collected
	taken     bool
	entered   time.Time
	left      time.Time
	renders   []renderNote
}

type pendingMeasure struct {
	label   string
	started time.Time
}

type collected struct {
	queries         []Query
	messages        []MessageEntry
	activity        []Activity
	measures        []MeasureEntry
	custom          []CustomTab
	ai              aiTrace
	pending         []pendingMeasure
	queriesExcluded int
	hardLimited     bool
}

func newRecorder(active bool) *recorder {
	rec := &recorder{started: time.Now()}
	rec.active.Store(active)

	return rec
}

func withRecorder(ctx context.Context, rec *recorder) context.Context {
	return context.WithValue(ctx, recorderKey{}, rec)
}

func recorderFrom(ctx context.Context) *recorder {
	if ctx == nil {
		return nil
	}
	rec, _ := ctx.Value(recorderKey{}).(*recorder)

	return rec
}

func (r *recorder) since(at time.Time) float64 {
	return max(milliseconds(at.Sub(r.started)), 0)
}

func (r *recorder) collect(add func(c *collected)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.taken {
		add(&r.collected)
	}
}

func (r *recorder) take() collected {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.taken = true
	r.active.Store(false)
	taken := r.collected
	r.collected = collected{}

	return taken
}

func (r *recorder) addActivity(activity Activity) {
	r.collect(func(c *collected) { c.activity = append(c.activity, activity) })
}
