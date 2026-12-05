package debugbar_test

import (
	"context"
	"log/slog"

	laravel "go.laravel.com"
	"go.laravel.com/web"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

type report struct{ Rows int }

func buildReport(ctx context.Context) (report, error) { return report{Rows: 42}, nil }

func ExampleNew() {
	_ = laravel.Options{
		Packages: []laravel.Package{debugbar.New()},
	}
}

func ExampleNew_storage() {
	_ = debugbar.New(func(cfg *debugbar.Config) {
		cfg.Storage = &debugbar.MemoryStorage{}
	})
}

func ExampleMeasure() {
	_ = func(r *web.Request) *web.Response {
		monthly, err := debugbar.Measure(r, "monthly report", buildReport, "month", "2026-12")
		if err != nil {
			return web.Fail(err)
		}

		return web.JSON(monthly)
	}
}

func ExampleMessage() {
	_ = func(r *web.Request) *web.Response {
		slog.InfoContext(r, "Invoice sent", "invoice", 42)
		debugbar.Message(r, "billing", "Invoice sent")
		debugbar.Dump(r, map[string]int{"orders": 3})

		return web.NoContent()
	}
}

type slowRequests struct{}

func (slowRequests) Name() string { return "slow requests" }

func (slowRequests) Collect(rec *debugbar.Record) (any, bool) {
	return map[string]float64{"ms": rec.DurationMS}, rec.DurationMS > 500
}

func ExampleCollector() {
	_ = debugbar.New(func(cfg *debugbar.Config) {
		cfg.Collectors = []debugbar.Collector{slowRequests{}}
	})
}
