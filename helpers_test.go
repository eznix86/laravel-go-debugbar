package debugbar_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/broadcast"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/routing"
	"go.laravel.com/slack"
	"go.laravel.com/sms"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

const page = "<html><body><h1>Hello</h1></body></html>"

var enabled = laraveltest.Env(map[string]string{"DEBUGBAR_ENABLED": "true"})

var hideSecrets = laraveltest.Env(map[string]string{"DEBUGBAR_HIDE_SECRETS": "true"})

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "DEBUGBAR_STORAGE": "memory"}),
	}, with...)

	var logger *slog.Logger

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{debugbar.New()},
		Views:    fstest.MapFS{"orders/index.html": {Data: []byte("orders")}, "dashboard.html": {Data: []byte("<html><body>Hi {{.user}}</body></html>")}},
		Routes: laravel.Routes{Web: func(route *routing.Router, cfg *config.Config) {
			hostRoutes(route, func() *slog.Logger { return logger })
		}},
		LogHandler: func(next slog.Handler, _ *config.Env) (slog.Handler, error) {
			logger = slog.New(next)
			return next, nil
		},
	}, with...)
}

// hostRoutes are the application's routes. logger is the application's
// logger, which slog's default is once the application runs.
func hostRoutes(route *routing.Router, logger func() *slog.Logger) {
	route.Get("/page", func(r *web.Request) *web.Response {
		return web.HTML(page)
	})
	route.Get("/links", func(r *web.Request) *web.Response {
		r.Session().Put("url.intended", r.FullURL())
		return web.Redirect("/next?"+r.URL.RawQuery+"#done").WithHeader("X-Inertia-Location", "http://localhost/next?"+r.URL.RawQuery)
	})
	route.Get("/json", func(r *web.Request) *web.Response {
		return web.JSON(map[string]bool{"ok": true})
	})
	route.Get("/work", func(r *web.Request) *web.Response {
		return work(r, logger())
	})
	route.Get("/notify", func(r *web.Request) *web.Response {
		if err := sendConcepts(r, r.URL.Query().Get("webhook")); err != nil {
			return web.Fail(err)
		}
		return web.NoContent()
	})
	route.Get("/lookalike", func(r *web.Request) *web.Response {
		for _, line := range []string{"SMS sent", "Slack message posted", "broadcasting event"} {
			logger().InfoContext(r, line)
		}
		return web.NoContent()
	})
	route.Get("/transaction", func(r *web.Request) *web.Response {
		err := db.Transaction(r, func(ctx context.Context) error {
			rows, err := db.From(ctx).QueryContext(ctx, "select 3")
			if err != nil {
				return err
			}
			return rows.Close()
		})
		if err != nil {
			return web.Fail(err)
		}
		return web.NoContent()
	})
	route.Get("/stream", func(r *web.Request) *web.Response {
		return web.Stream(func(w io.Writer) error {
			time.Sleep(20 * time.Millisecond)
			_, err := io.WriteString(w, "done")
			return err
		})
	})
	route.Get("/mixed-queries", func(r *web.Request) *web.Response {
		for range 3 {
			if err := noisyQuery(r); err != nil {
				return web.Fail(err)
			}
		}
		for range 2 {
			rows, err := db.From(r).QueryContext(r, "select 1")
			if err != nil {
				return web.Fail(err)
			}
			rows.Close()
		}
		return web.NoContent()
	})
	route.Get("/bound", func(r *web.Request) *web.Response {
		rows, err := db.From(r).QueryContext(r, "select ?", 7)
		if err != nil {
			return web.Fail(err)
		}
		rows.Close()
		return web.NoContent()
	})
	route.Get("/orders", func(*web.Request) *web.Response { return web.View("orders.index", nil) })
	route.Get("/dashboard", func(r *web.Request) *web.Response {
		return web.View("dashboard", map[string]any{"user": "Taylor", "password": "secret"})
	}).Name("dashboard")
	route.Post("/signup", func(r *web.Request) *web.Response { return web.NoContent() })
	route.Get("/users", func(r *web.Request) *web.Response {
		return web.JSON(map[string]any{"component": "Users/Index", "props": map[string]any{}}).WithHeader("X-Inertia", "true")
	})
	route.Get("/two-factor", func(r *web.Request) *web.Response {
		return web.JSON(map[string]any{"component": "Settings/TwoFactor", "props": twoFactorPage()}).WithHeader("X-Inertia", "true")
	})
	route.Get("/two-factor-view", func(r *web.Request) *web.Response {
		return web.View("dashboard", twoFactorPage())
	})
	route.Get("/fail", func(r *web.Request) *web.Response {
		return web.Fail(errors.New("the payment gateway timed out"))
	})
	route.Get("/redirect", func(r *web.Request) *web.Response {
		return web.Redirect("/page")
	})
}

func work(r *web.Request, logger *slog.Logger) *web.Response {
	for range 2 {
		rows, err := db.From(r).QueryContext(r, "select 1")
		if err != nil {
			return web.Fail(err)
		}
		rows.Close()
	}
	if err := cache.Put(r, "greeting", "hello", time.Minute); err != nil {
		return web.Fail(err)
	}
	cache.Get[string](r, "greeting")
	cache.Get[string](r, "missing")
	logger.InfoContext(r, "Work started", "step", 1)
	debugbar.Message(r, "billing", "Invoice sent")
	debugbar.Dump(r, map[string]int{"orders": 3})
	debugbar.Measure(r, "report", func(ctx context.Context) (int, error) {
		time.Sleep(time.Millisecond)
		return 0, nil
	}, "rows", 42)
	debugbar.Collect(r, "payments", map[string]string{"status": "paid"})

	return web.JSON(map[string]bool{"done": true})
}

type shipped struct{}

func (shipped) Build(context.Context) mail.Message {
	return mail.Message{Subject: "Shipped", Text: "On its way"}
}

type team struct{ webhook string }

func (t team) SlackRoute() slack.Route { return slack.Route{Webhook: t.webhook} }

type deployed struct{}

func (deployed) Messages(context.Context, team) (notification.Messages, error) {
	return notification.Messages{Channels: []any{slack.Message{Text: "Deployed"}}}, nil
}

func sendConcepts(ctx context.Context, webhook string) error {
	return errors.Join(
		mail.To(mail.Addr("taylor@example.com")).Send(ctx, shipped{}),
		sms.To("+15555550123").Send(ctx, "Your order shipped"),
		notification.Send(ctx, deployed{}, team{webhook}),
		broadcast.SendNow(ctx, broadcast.Public("orders"), "OrderShipped", map[string]int{"order": 42}),
	)
}

// recordOf reads the record that the bar stored for res.
func recordOf(t testing.TB, client *laraveltest.Client, res *webtest.Response) debugbar.Record {
	t.Helper()
	id := res.Header.Get("X-Debugbar-Id")
	if id == "" {
		t.Fatalf("the response has no X-Debugbar-Id header")
	}

	return client.WithIP("127.0.0.1").Get("/_debugbar/requests/" + id).AssertOK().JSON[debugbar.Record]()
}

func onlyRecord(t testing.TB, client *laraveltest.Client) debugbar.Record {
	t.Helper()

	local := client.WithIP("127.0.0.1")
	listed := local.Get("/_debugbar/requests").AssertOK().JSON[[]struct {
		ID uint64 `json:"id"`
	}]()
	if len(listed) != 1 {
		t.Fatalf("got %d records, want 1", len(listed))
	}

	return local.Get("/_debugbar/requests/" + strconv.FormatUint(listed[0].ID, 10)).AssertOK().JSON[debugbar.Record]()
}

func activitiesOf(rec debugbar.Record, kind debugbar.ActivityKind) []debugbar.Activity {
	return slices.DeleteFunc(slices.Clone(rec.Activity), func(a debugbar.Activity) bool { return a.Kind != kind })
}

func storedRecord(t testing.TB, id uint64, content string) *laraveltest.Client {
	t.Helper()
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, strconv.FormatUint(id, 10)+".json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	return newApp(t, enabledWith(map[string]string{"DEBUGBAR_STORAGE": "file", "DEBUGBAR_STORAGE_PATH": directory}))
}

func writeFiles(t testing.TB, root string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		file := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
