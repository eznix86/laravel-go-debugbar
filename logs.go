package debugbar

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

var outgoingRequest = regexp.MustCompile(`^[A-Z]+ https?://\S+ (\d{3}|failed)$`)

// logHandler records each log line into the recorder of the request,
// command or job that wrote it, then passes it on to the application's logs.
type logHandler struct {
	next  slog.Handler
	bar   *Debugbar
	attrs []slog.Attr
	group string
}

func (h *logHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level) || h.bar.recorderFor(ctx) != nil
}

func (h *logHandler) Handle(ctx context.Context, record slog.Record) error {
	if rec := h.bar.recorderFor(ctx); rec != nil && rec.active.Load() {
		h.bar.capture(ctx, rec, record, h.fields(record))
	}
	if !h.next.Enabled(ctx, record.Level) {
		return nil
	}

	return h.next.Handle(ctx, record)
}

func (h *logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	copied := *h
	copied.next = h.next.WithAttrs(attrs)
	copied.attrs = append(append([]slog.Attr{}, h.attrs...), attrs...)

	return &copied
}

func (h *logHandler) WithGroup(name string) slog.Handler {
	copied := *h
	copied.next = h.next.WithGroup(name)
	copied.group = strings.TrimPrefix(h.group+"."+name, ".")

	return &copied
}

func (h *logHandler) fields(record slog.Record) Pairs {
	fields := Pairs{}
	add := func(attr slog.Attr) bool {
		fields = flatten(fields, h.group, attr)
		return true
	}
	for _, attr := range h.attrs {
		add(attr)
	}
	record.Attrs(add)

	return fields
}

func flatten(fields Pairs, prefix string, attr slog.Attr) Pairs {
	value := attr.Value.Resolve()
	key := strings.TrimPrefix(prefix+"."+attr.Key, ".")
	if value.Kind() == slog.KindGroup {
		for _, inner := range value.Group() {
			fields = flatten(fields, key, inner)
		}
		return fields
	}

	return append(fields, [2]string{key, value.String()})
}

func (d *Debugbar) capture(ctx context.Context, rec *recorder, record slog.Record, fields Pairs) {
	at := record.Time
	if at.IsZero() {
		at = time.Now()
	}
	switch {
	case record.Message == "query" && fields.Value("sql") != "":
		d.captureQuery(rec, record, fields)
	case record.Message == "command finished":
		d.finishCommand(ctx, fields)
	case strings.HasPrefix(record.Message, "cache ") && fields.Value("store") != "":
		d.addActivity(rec, ActivityCache, record.Message, fields, at)
	case record.Message == "mail sent":
		d.addActivity(rec, ActivityMail, record.Message, fields, at)
	case record.Message == "SMS sent" && fields.Value("sender") != "",
		record.Message == "Slack message posted" && fields.Value("route") != "":
		d.addActivity(rec, ActivityNotification, record.Message, fields, at)
	case record.Message == "broadcasting event" && fields.Value("event") != "" && fields.Value("channels") != "":
		d.addActivity(rec, ActivityBroadcast, record.Message, fields, at)
	case outgoingRequest.MatchString(record.Message):
		d.addActivity(rec, ActivityHTTP, record.Message, fields, at)
	case record.Level >= slog.LevelError && fields.Value("type") != "":
		d.addException(rec, record.Message, fields, at)
	default:
		location := d.frames.location(record.PC)
		rec.collect(func(c *collected) {
			c.messages = append(c.messages, MessageEntry{
				Level:    levelName(record.Level),
				Target:   target(record.PC),
				Message:  record.Message,
				Fields:   fields,
				AtMS:     rec.since(at),
				Location: optional(location),
			})
		})
	}
}

func (d *Debugbar) addActivity(rec *recorder, kind ActivityKind, message string, fields Pairs, at time.Time) {
	activity := Activity{Kind: kind, Message: message, Fields: Pairs{}, AtMS: rec.since(at)}
	for _, field := range fields {
		if field[0] == "duration_ms" {
			var duration float64
			if _, err := fmt.Sscan(field[1], &duration); err == nil {
				activity.DurationMS = &duration
			}
			continue
		}
		activity.Fields = append(activity.Fields, field)
	}
	rec.addActivity(activity)
}

func (d *Debugbar) addException(rec *recorder, message string, fields Pairs, at time.Time) {
	activity := Activity{Kind: ActivityExceptions, Message: message, Fields: Pairs{}, AtMS: rec.since(at)}
	for _, field := range fields {
		switch field[0] {
		case "stack":
			causes, _ := json.Marshal(stackFrames(field[1]))
			activity.Fields = append(activity.Fields, [2]string{"causes", string(causes)})
		case "location":
			location := d.frames.short(field[1])
			activity.Fields = append(activity.Fields, [2]string{"location", location})
			activity.Code = d.frames.snippet(field[1])
		default:
			activity.Fields = append(activity.Fields, field)
		}
	}
	rec.addActivity(activity)
}

func stackFrames(stack string) []string {
	var frames []string
	lines := strings.Split(stack, "\n")
	for i := 1; i+1 < len(lines); i += 2 {
		function := strings.TrimSpace(lines[i])
		at, _, _ := strings.Cut(strings.TrimSpace(lines[i+1]), " +")
		if function == "" || strings.HasPrefix(function, "runtime.") || strings.HasPrefix(function, "panic(") {
			continue
		}
		frames = append(frames, function+" at "+at)
	}

	return frames
}

func (d *Debugbar) captureQuery(rec *recorder, record slog.Record, fields Pairs) {
	finished := record.Time
	if finished.IsZero() {
		finished = time.Now()
	}
	var durationMS float64
	fmt.Sscan(fields.Value("duration_ms"), &durationMS)
	pcs := make([]uintptr, 64)
	pcs = pcs[:runtime.Callers(3, pcs)]

	rec.collect(func(c *collected) {
		if d.excludeOverHardLimit(c, rec, finished) {
			return
		}
		app, location := d.queryLocation(pcs)
		if d.excludedPath(location) {
			c.queriesExcluded++
			return
		}
		d.noteSoftLimit(c, rec, finished)
		c.queries = append(c.queries, d.buildQuery(fields, app, location, rec.since(finished), durationMS, len(c.queries)))
	})
}

func (d *Debugbar) excludeOverHardLimit(c *collected, rec *recorder, finished time.Time) bool {
	if len(c.queries) < d.cfg.QueryHardLimit {
		return false
	}
	c.queriesExcluded++
	if !c.hardLimited {
		c.hardLimited = true
		c.messages = append(c.messages, limitMessage(rec.since(finished),
			fmt.Sprintf("The query hard limit of %d was reached. Later queries are not recorded.", d.cfg.QueryHardLimit)))
	}

	return true
}

func (d *Debugbar) queryLocation(pcs []uintptr) ([]string, string) {
	app, first := d.frames.of(pcs)
	if len(app) > 0 {
		return app, app[0]
	}

	return app, first
}

func (d *Debugbar) excludedPath(location string) bool {
	return slices.ContainsFunc(d.cfg.QueryExcludePaths, func(path string) bool {
		return strings.HasPrefix(location, path)
	})
}

func (d *Debugbar) noteSoftLimit(c *collected, rec *recorder, finished time.Time) {
	if len(c.queries) != d.cfg.QuerySoftLimit {
		return
	}
	c.messages = append(c.messages, limitMessage(rec.since(finished),
		fmt.Sprintf("The query soft limit of %d was reached. Later queries have no backtrace.", d.cfg.QuerySoftLimit)))
}

func (d *Debugbar) buildQuery(fields Pairs, app []string, location string, finishedMS, durationMS float64, recorded int) Query {
	cfg := d.cfg
	sql := fields.Value("sql")
	dialect := fields.Value("dialect")
	var backtrace []string
	if cfg.Backtrace && recorded < cfg.QuerySoftLimit {
		backtrace = app[:min(len(app), cfg.BacktraceFrames)]
	}
	selecting := isSelect(sql)
	placeholders := countPlaceholders(sql)
	query := Query{
		SQL:            sql,
		Bindings:       []string{},
		BindingsHidden: placeholders > 0,
		Backtrace:      orEmpty(backtrace),
		Explainable:    cfg.Explain && selecting && explainable(dialect),
		Runnable:       cfg.ShowQueryResult && selecting && placeholders == 0,
		Connection:     "default",
		Dialect:        dialect,
		Location:       location,
		StartMS:        max(finishedMS-durationMS, 0),
		DurationMS:     durationMS,
	}
	if len(backtrace) > 0 {
		query.Origin = &backtrace[0]
	}

	return query
}

func limitMessage(at float64, text string) MessageEntry {
	return MessageEntry{Level: "INFO", Target: "debugbar", Message: text, Fields: Pairs{}, AtMS: at}
}

func levelName(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "ERROR"
	case level >= slog.LevelWarn:
		return "WARN"
	case level >= slog.LevelInfo:
		return "INFO"
	default:
		return "DEBUG"
	}
}

func optional(value string) *string {
	if value == "" {
		return nil
	}

	return &value
}
