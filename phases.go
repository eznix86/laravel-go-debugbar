package debugbar

import (
	"context"
	"html/template"
	"reflect"
	"slices"
	"time"

	"go.laravel.com/web"
)

const (
	PhaseMiddleware = "middleware"
	PhaseHandler    = "handler"
	PhaseBefore     = "before"
	PhaseAfter      = "after"
)

// Phase is one stretch of a request: middleware before the handler, the handler, or middleware after it.
type Phase struct {
	Kind       string   `json:"kind"`
	Detail     string   `json:"detail"`
	StartMS    float64  `json:"start_ms"`
	DurationMS float64  `json:"duration_ms"`
	Includes   []string `json:"includes"`
}

var phaseMarkerName = reflect.TypeFor[phaseMarker]().PkgPath() + "." + reflect.TypeFor[phaseMarker]().Name()

// phaseMarker sits in the web and API middleware stacks. The handler phase runs from its start to its end.
type phaseMarker struct{}

// Handle notes when the request enters and leaves the marker.
func (phaseMarker) Handle(r *web.Request, next web.Next) *web.Response {
	rec := recorderFrom(r)
	if rec == nil || !rec.enterHandler(time.Now()) {
		return next(r)
	}
	defer func() { rec.leaveHandler(time.Now()) }()

	return next(r)
}

func (r *recorder) enterHandler(at time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.entered.IsZero() {
		return false
	}
	r.entered = at

	return true
}

func (r *recorder) leaveHandler(at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.left = at
}

// phases returns the phases of a request that ended at end, with route as the route it matched.
func (r *recorder) phases(route web.Route, end time.Time) []Phase {
	r.mu.Lock()
	entered, left := r.entered, r.left
	r.mu.Unlock()

	total := r.since(end)
	handler := route.Handler
	inside := route.Middleware
	if at := slices.Index(inside, phaseMarkerName); at >= 0 {
		inside = inside[at+1:]
	}
	inside = orEmpty(slices.Clone(inside))
	switch {
	case entered.IsZero() && route.URI != "" && !slices.Contains(route.Middleware, phaseMarkerName):
		return []Phase{{Kind: PhaseHandler, Detail: handler, StartMS: 0, DurationMS: total, Includes: inside}}
	case entered.IsZero():
		return []Phase{{Kind: PhaseMiddleware, Detail: PhaseBefore, StartMS: 0, DurationMS: total, Includes: []string{}}}
	}
	if left.IsZero() {
		left = end
	}
	start, stop := r.since(entered), r.since(left)

	return []Phase{
		{Kind: PhaseMiddleware, Detail: PhaseBefore, StartMS: 0, DurationMS: start, Includes: []string{}},
		{Kind: PhaseHandler, Detail: handler, StartMS: start, DurationMS: stop - start, Includes: inside},
		{Kind: PhaseMiddleware, Detail: PhaseAfter, StartMS: stop, DurationMS: max(total-stop, 0), Includes: []string{}},
	}
}

func (r *recorder) noteRender(at time.Time, site *renderSite) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.renders = append(r.renders, renderNote{at: at, site: site})
}

// pageRender returns when the page view started rendering and when its handler phase ended. Each is zero when unknown.
func (r *recorder) pageRender() (started, ended time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.renders) - 1; i >= 0; i-- {
		if r.renders[i].site != nil {
			continue
		}
		started = r.renders[i].at
		if r.left.IsZero() || started.After(r.left) {
			return started, time.Time{}
		}

		return started, r.left
	}

	return time.Time{}, time.Time{}
}

// subViews returns the views the request rendered to a string with view.Render.
func (r *recorder) subViews() []renderNote {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.DeleteFunc(slices.Clone(r.renders), func(n renderNote) bool { return n.site == nil })
}

// renderNotes returns the view functions that note when each render starts.
func renderNotes(ctx context.Context) template.FuncMap {
	if rec := recorderFrom(ctx); rec != nil && rec.active.Load() {
		rec.noteRender(time.Now(), callerOfViewRender())
	}

	return nil
}
