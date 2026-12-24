package debugbar

import (
	"reflect"
	"testing"
)

func fullRecord() *Record {
	rec := newRecord(1, KindRequest, "GET", "/users")
	rec.TimeMS = 1700000000000
	rec.Route, rec.RouteName, rec.Handler, rec.HandlerLocation = ptr("/users"), ptr("users"), ptr("App.Users"), ptr("users.go:3")
	rec.Middleware = []string{"Auth"}
	rec.RequestHeaders, rec.ResponseHeaders = Pairs{{"accept", "x"}}, Pairs{{"content-type", "y"}}
	rec.InertiaComponent, rec.InertiaProps, rec.InertiaPageFile = ptr("Users/Index"), map[string]any{"a": 1}, ptr("Index.tsx")
	rec.RequestBody = map[string]any{"b": 2}
	rec.Cookies = Pairs{{"c", "z"}}
	rec.Session = map[string]any{"s": 1}
	rec.User = map[string]any{"id": "1"}
	rec.Environment = map[string]any{"debug": true}
	rec.MemoryPeakBytes = ptr(uint64(10))
	rec.Queries = []Query{{SQL: "select 1"}, {SQL: "select 2"}}
	rec.QueriesExcluded = 1
	rec.Messages = []MessageEntry{{Message: "m"}}
	rec.Activity = []Activity{
		{Kind: ActivityCache, Message: "cache"}, {Kind: ActivityRedis, Message: "redis"}, {Kind: ActivityMail, Message: "mail"},
		{Kind: ActivityViews, Message: "views"}, {Kind: ActivityHTTP, Message: "http"}, {Kind: ActivityExceptions, Message: "exceptions"},
		{Kind: ActivityNotification, Message: "notification"}, {Kind: ActivityBroadcast, Message: "broadcast"},
	}
	rec.Measures = []MeasureEntry{{Label: "report"}}
	rec.Custom = []CustomTab{{Name: "payments"}}
	rec.AI = []AISpan{{Name: "agent"}}
	rec.Phases = []Phase{{Kind: PhaseMiddleware, Detail: "before"}, {Kind: PhaseHandler, Detail: "App.Users", Includes: []string{"Auth"}}, {Kind: PhaseMiddleware, Detail: "after"}}

	return rec
}

func withoutActivity(kind ActivityKind) func(*Record) {
	return func(rec *Record) {
		kept := rec.Activity[:0]
		for _, activity := range rec.Activity {
			if activity.Kind != kind {
				kept = append(kept, activity)
			}
		}
		rec.Activity = kept
	}
}

func TestEachDisabledCollectorEmptiesItsOwnPartOfTheRecordAndNothingElse(t *testing.T) {
	cases := map[string]func(*Record){
		"queries":      func(r *Record) { r.QueriesExcluded, r.Queries = 3, []Query{} },
		"messages":     func(r *Record) { r.Messages = []MessageEntry{} },
		"timeline":     func(r *Record) { r.Measures, r.Phases = []MeasureEntry{}, []Phase{} },
		"headers":      func(r *Record) { r.RequestHeaders, r.ResponseHeaders = Pairs{}, Pairs{} },
		"cookies":      func(r *Record) { r.Cookies = Pairs{} },
		"session":      func(r *Record) { r.Session = nil },
		"user":         func(r *Record) { r.User = nil },
		"body":         func(r *Record) { r.RequestBody = nil },
		"environment":  func(r *Record) { r.Environment = nil },
		"memory":       func(r *Record) { r.MemoryPeakBytes = nil },
		"inertia":      func(r *Record) { r.InertiaComponent, r.InertiaProps, r.InertiaPageFile = nil, nil, nil },
		"ai":           func(r *Record) { r.AI = []AISpan{} },
		"cache":        withoutActivity(ActivityCache),
		"redis":        withoutActivity(ActivityRedis),
		"mail":         withoutActivity(ActivityMail),
		"views":        withoutActivity(ActivityViews),
		"http":         withoutActivity(ActivityHTTP),
		"exceptions":   withoutActivity(ActivityExceptions),
		"notification": withoutActivity(ActivityNotification),
		"broadcast":    withoutActivity(ActivityBroadcast),
		"route": func(r *Record) {
			r.Route, r.RouteName, r.Handler, r.HandlerLocation, r.Middleware = nil, nil, nil, nil, []string{}
			r.Phases[1].Detail, r.Phases[1].Includes = "", []string{}
		},
		" QUERIES ": func(r *Record) { r.QueriesExcluded, r.Queries = 3, []Query{} },
		"custom":    func(*Record) {},
		"unknown":   func(*Record) {},
	}
	for name, clears := range cases {
		t.Run(name, func(t *testing.T) {
			history := newHistory(&MemoryStorage{}, Config{DisabledCollectors: []string{name}})
			got, want := fullRecord(), fullRecord()
			clears(want)

			history.strip(got)

			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}
