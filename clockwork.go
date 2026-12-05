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

	headers := map[string][]string{}
	for _, header := range rec.RequestHeaders {
		headers[header[0]] = append(headers[header[0]], header[1])
	}
	queries := make([]map[string]any, 0, len(rec.Queries))
	database := 0.0
	for _, q := range rec.Queries {
		at := q.Location
		if q.Origin != nil {
			at = *q.Origin
		}
		file, lineText, _ := cutLast(at, ":")
		line, _ := strconv.Atoi(lineText)
		queries = append(queries, map[string]any{"query": q.SQL, "duration": q.DurationMS, "connection": q.Connection, "file": file, "line": line})
		database += q.DurationMS
	}
	logs := make([]map[string]any, 0, len(rec.Messages))
	for _, m := range rec.Messages {
		context := map[string]string{}
		for _, field := range m.Fields {
			context[field[0]] = field[1]
		}
		logs = append(logs, map[string]any{"message": m.Message, "level": strings.ToLower(m.Level), "time": started + m.AtMS/1000, "context": context})
	}
	timeline := make([]map[string]any, 0, len(rec.Measures))
	for _, m := range rec.Measures {
		timeline = append(timeline, map[string]any{
			"description": m.Label,
			"start":       started + m.StartMS/1000,
			"end":         started + (m.StartMS+m.DurationMS)/1000,
			"duration":    m.DurationMS,
		})
	}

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
		"headers":              headers,
		"databaseQueries":      queries,
		"databaseQueriesCount": len(rec.Queries),
		"databaseDuration":     database,
		"log":                  logs,
		"timelineData":         timeline,
		"memoryUsage":          rec.MemoryPeakBytes,
	})
}
