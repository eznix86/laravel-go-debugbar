package debugbar

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"runtime"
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
	rec.collect(func(c *collected) { c.activity = append(c.activity, activity) })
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
	rec.collect(func(c *collected) { c.activity = append(c.activity, activity) })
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
	sql := fields.Value("sql")
	dialect := fields.Value("dialect")
	cfg := d.cfg

	pcs := make([]uintptr, 64)
	pcs = pcs[:runtime.Callers(3, pcs)]

	rec.collect(func(c *collected) {
		recorded := len(c.queries)
		if recorded >= cfg.QueryHardLimit {
			c.queriesExcluded++
			if !c.hardLimited {
				c.hardLimited = true
				c.messages = append(c.messages, limitMessage(rec.since(finished),
					fmt.Sprintf("The query hard limit of %d was reached. Later queries are not recorded.", cfg.QueryHardLimit)))
			}
			return
		}
		detailed := recorded < cfg.QuerySoftLimit

		app, first := d.frames.of(pcs)
		location := first
		if len(app) > 0 {
			location = app[0]
		}
		var backtrace []string
		if cfg.Backtrace && detailed {
			backtrace = app[:min(len(app), cfg.BacktraceFrames)]
		}
		for _, path := range cfg.QueryExcludePaths {
			if strings.HasPrefix(location, path) {
				c.queriesExcluded++
				return
			}
		}

		if recorded == cfg.QuerySoftLimit {
			c.messages = append(c.messages, limitMessage(rec.since(finished),
				fmt.Sprintf("The query soft limit of %d was reached. Later queries have no backtrace.", cfg.QuerySoftLimit)))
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
			StartMS:        max(rec.since(finished)-durationMS, 0),
			DurationMS:     durationMS,
		}
		if len(backtrace) > 0 {
			query.Origin = &backtrace[0]
		}
		c.queries = append(c.queries, query)
	})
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
