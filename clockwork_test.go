package debugbar_test

import (
	"context"
	"maps"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

func appStoring(t testing.TB, rec debugbar.Record, env map[string]string) *laraveltest.Client {
	t.Helper()
	storage := &debugbar.MemoryStorage{}
	if err := storage.Save(context.Background(), &rec); err != nil {
		t.Fatal(err)
	}
	all := map[string]string{"DATABASE_URL": "sqlite::memory:", "DEBUGBAR_ENABLED": "true"}
	maps.Copy(all, env)

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{debugbar.New(func(cfg *debugbar.Config) { cfg.Storage = storage })},
	}, laraveltest.Env(all))
}

func clockworkRecord() debugbar.Record {
	return debugbar.Record{
		ID:             7,
		Kind:           debugbar.KindRequest,
		TimeMS:         1700000000000,
		Method:         "GET",
		URI:            "/users?page=2",
		Status:         200,
		DurationMS:     500,
		Route:          ptr("/users"),
		RequestHeaders: debugbar.Pairs{{"accept", "text/html"}, {"accept", "application/json"}, {"host", "example.test"}},
		Queries: []debugbar.Query{
			{SQL: "select 1", Connection: "default", Location: "app/users.go:12", Origin: ptr("app/repo.go:30"), DurationMS: 2},
			{SQL: "select 2", Connection: "default", Location: "app/other.go:5", DurationMS: 3},
		},
		Messages:        []debugbar.MessageEntry{{Level: "WARN", Message: "Low stock", Fields: debugbar.Pairs{{"sku", "A1"}}, AtMS: 500}},
		Measures:        []debugbar.MeasureEntry{{Label: "report", StartMS: 250, DurationMS: 500}},
		MemoryPeakBytes: ptr(uint64(2048)),
	}
}

func ptr[T any](value T) *T { return &value }

func TestAResponseCarriesTheClockworkHeaders(t *testing.T) {
	client := newApp(t, enabled)

	res := client.Get("/json").AssertOK()

	res.AssertHeader("X-Clockwork-Version", "9").AssertHeader("X-Clockwork-Path", "/__clockwork/")
	if got, want := res.Header.Get("X-Clockwork-Id"), res.Header.Get("X-Debugbar-Id"); got == "" || got != want {
		t.Fatalf("got X-Clockwork-Id %q, want the record's id %q", got, want)
	}
}

func TestTurningClockworkOffRemovesItsHeaders(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_CLOCKWORK": "false"}))

	client.Get("/json").AssertOK().AssertHeaderMissing("X-Clockwork-Id").AssertHeaderMissing("X-Clockwork-Version").AssertHeaderMissing("X-Clockwork-Path")
}

func TestTurningClockworkOffClosesItsEndpoint(t *testing.T) {
	client := appStoring(t, clockworkRecord(), map[string]string{"DEBUGBAR_CLOCKWORK": "false"})

	local(client).Get("/__clockwork/7").AssertForbidden()
}

func TestClockworkServesARecordInItsOwnFormat(t *testing.T) {
	client := appStoring(t, clockworkRecord(), nil)

	res := local(client).Get("/__clockwork/7").AssertOK()

	res.AssertJSON(map[string]any{
		"id":               "7",
		"version":          float64(1),
		"type":             "request",
		"time":             float64(1700000000),
		"method":           "GET",
		"uri":              "/users?page=2",
		"controller":       "/users",
		"responseStatus":   float64(200),
		"responseTime":     float64(1700000000.5),
		"responseDuration": float64(500),
		"headers":          map[string]any{"accept": []any{"text/html", "application/json"}, "host": []any{"example.test"}},
		"databaseQueries": []any{
			map[string]any{"query": "select 1", "duration": float64(2), "connection": "default", "file": "app/repo.go", "line": float64(30)},
			map[string]any{"query": "select 2", "duration": float64(3), "connection": "default", "file": "app/other.go", "line": float64(5)},
		},
		"databaseQueriesCount": float64(2),
		"databaseDuration":     float64(5),
		"log":                  []any{map[string]any{"message": "Low stock", "level": "warn", "time": float64(1700000000.5), "context": map[string]any{"sku": "A1"}}},
		"timelineData":         []any{map[string]any{"description": "report", "start": float64(1700000000.25), "end": float64(1700000000.75), "duration": float64(500)}},
		"memoryUsage":          float64(2048),
	})
}
