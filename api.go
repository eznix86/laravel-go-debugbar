package debugbar

import (
	"context"
	"fmt"
	"runtime"
	"time"

	laravel "go.laravel.com"
)

// Collector adds its own tab to every record.
type Collector interface {
	// Name is the tab's name.
	Name() string
	// Collect returns the tab's entry for rec, or false to add nothing.
	Collect(rec *Record) (any, bool)
}

// current returns the recorder that ctx belongs to, or nil outside a
// recorded request, command or job.
func current(ctx context.Context) *recorder {
	if rec := recorderFrom(ctx); rec != nil {
		return rec
	}
	if bar := installed(ctx); bar != nil {
		return bar.recorderFor(ctx)
	}

	return nil
}

func installed(ctx context.Context) (bar *Debugbar) {
	defer func() {
		if recover() != nil {
			bar = nil
		}
	}()

	return laravel.ServicesOf[*Debugbar](ctx)
}

func collect(ctx context.Context, add func(rec *recorder, c *collected)) {
	if rec := current(ctx); rec != nil {
		rec.collect(func(c *collected) { add(rec, c) })
	}
}

// Dump shows value as a tree in the Messages tab.
func Dump(ctx context.Context, value any) {
	push(ctx, "DEBUG", "dump", "", value)
}

// Message adds text to the Messages tab, under label.
func Message(ctx context.Context, label, text string) {
	push(ctx, "INFO", label, text, nil)
}

func push(ctx context.Context, level, label, text string, value any) {
	at := time.Now()
	location := callerLocation(ctx)
	collect(ctx, func(rec *recorder, c *collected) {
		c.messages = append(c.messages, MessageEntry{
			Level: level, Target: label, Message: text, Fields: Pairs{},
			AtMS: rec.since(at), Location: optional(location), Value: value,
		})
	})
}

// AddError adds err to the Exceptions tab.
func AddError(ctx context.Context, err error) {
	at := time.Now()
	location := callerLocation(ctx)
	bar := installed(ctx)
	collect(ctx, func(rec *recorder, c *collected) {
		activity := Activity{
			Kind:    ActivityExceptions,
			Message: err.Error(),
			Fields:  Pairs{{"type", fmt.Sprintf("%T", err)}, {"location", location}},
			AtMS:    rec.since(at),
		}
		if bar != nil {
			activity.Code = bar.frames.snippet(location)
		}
		c.activity = append(c.activity, activity)
	})
}

// Measure times work and adds it to the Timeline tab under label. Params are
// name and value pairs shown with the measure.
func Measure[T any](ctx context.Context, label string, work func(ctx context.Context) (T, error), params ...any) (T, error) {
	started := time.Now()
	value, err := work(ctx)
	duration := time.Since(started)
	pairs := Pairs{}
	for i := 0; i+1 < len(params); i += 2 {
		pairs = append(pairs, [2]string{fmt.Sprint(params[i]), fmt.Sprint(params[i+1])})
	}
	collect(ctx, func(rec *recorder, c *collected) {
		c.measures = append(c.measures, MeasureEntry{Label: label, StartMS: rec.since(started), DurationMS: milliseconds(duration), Params: pairs})
	})

	return value, err
}

// StartMeasure starts timing label. [StopMeasure] adds it to the Timeline tab.
func StartMeasure(ctx context.Context, label string) {
	started := time.Now()
	collect(ctx, func(_ *recorder, c *collected) {
		c.pending = append(c.pending, pendingMeasure{label: label, started: started})
	})
}

// StopMeasure stops the newest measure that [StartMeasure] started with label.
func StopMeasure(ctx context.Context, label string) {
	stopped := time.Now()
	collect(ctx, func(rec *recorder, c *collected) {
		for i := len(c.pending) - 1; i >= 0; i-- {
			if c.pending[i].label != label {
				continue
			}
			started := c.pending[i].started
			c.pending = append(c.pending[:i], c.pending[i+1:]...)
			c.measures = append(c.measures, MeasureEntry{Label: label, StartMS: rec.since(started), DurationMS: milliseconds(stopped.Sub(started)), Params: Pairs{}})
			return
		}
	})
}

// Collect adds value to the custom tab named tab.
func Collect(ctx context.Context, tab string, value any) {
	collect(ctx, func(_ *recorder, c *collected) {
		c.custom = pushCustom(c.custom, tab, value)
	})
}

// Enable records the current request, command or job, when DEBUGBAR_FORCE_ALLOW_ENABLE left the bar off.
func Enable(ctx context.Context) {
	if rec := current(ctx); rec != nil {
		rec.active.Store(true)
	}
}

// Disable stops recording the current request, command or job.
func Disable(ctx context.Context) {
	if rec := current(ctx); rec != nil {
		rec.active.Store(false)
	}
}

func callerLocation(ctx context.Context) string {
	pcs := make([]uintptr, 16)
	pcs = pcs[:runtime.Callers(2, pcs)]
	f := frames{}
	if bar := installed(ctx); bar != nil {
		f = bar.frames
	}

	return f.caller(pcs)
}
