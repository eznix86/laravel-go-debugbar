package debugbar

import (
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/web"
)

func (d *Debugbar) clockwork(r *web.Request) *web.Response {
	if !d.cfg.Clockwork {
		return web.Abort(http.StatusForbidden)
	}
	rec, failed := d.find(r)
	if failed != nil {
		return failed
	}
	started := float64(rec.TimeMS) / 1000

	return web.JSON(map[string]any{
		"id":                   strconv.FormatUint(rec.ID, 10),
		"version":              1,
		"type":                 "request",
		"time":                 started,
		"method":               rec.Method,
		"uri":                  rec.URI,
		"controller":           rec.Route,
		"responseStatus":       rec.Status,
		"responseTime":         started + rec.DurationMS/1000,
		"responseDuration":     rec.DurationMS,
		"headers":              clockworkHeaders(rec.RequestHeaders),
		"databaseQueries":      clockworkQueries(rec.Queries),
		"databaseQueriesCount": len(rec.Queries),
		"databaseDuration":     queryTime(rec.Queries),
		"log":                  clockworkLogs(rec.Messages, started),
		"timelineData":         clockworkTimeline(rec.Measures, started),
		"memoryUsage":          rec.MemoryPeakBytes,
	})
}

func clockworkHeaders(pairs Pairs) map[string][]string {
	headers := map[string][]string{}
	for _, header := range pairs {
		headers[header[0]] = append(headers[header[0]], header[1])
	}

	return headers
}

func clockworkQueries(queries []Query) []map[string]any {
	entries := make([]map[string]any, 0, len(queries))
	for _, q := range queries {
		file, lineText, _ := cutLast(q.where(), ":")
		line, _ := strconv.Atoi(lineText)
		entries = append(entries, map[string]any{"query": q.SQL, "duration": q.DurationMS, "connection": q.Connection, "file": file, "line": line})
	}

	return entries
}

func clockworkLogs(messages []MessageEntry, started float64) []map[string]any {
	logs := make([]map[string]any, 0, len(messages))
	for _, m := range messages {
		context := map[string]string{}
		for _, field := range m.Fields {
			context[field[0]] = field[1]
		}
		logs = append(logs, map[string]any{"message": m.Message, "level": strings.ToLower(m.Level), "time": started + m.AtMS/1000, "context": context})
	}

	return logs
}

func clockworkTimeline(measures []MeasureEntry, started float64) []map[string]any {
	timeline := make([]map[string]any, 0, len(measures))
	for _, m := range measures {
		timeline = append(timeline, map[string]any{
			"description": m.Label,
			"start":       started + m.StartMS/1000,
			"end":         started + (m.StartMS+m.DurationMS)/1000,
			"duration":    m.DurationMS,
		})
	}

	return timeline
}

func queryTime(queries []Query) float64 {
	total := 0.0
	for _, q := range queries {
		total += q.DurationMS
	}

	return total
}
