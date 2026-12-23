package debugbar_test

import (
	"context"
	"html/template"
	"maps"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/routing"
	"go.laravel.com/view"
	"go.laravel.com/web"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

const renderTime = 60 * time.Millisecond

func viewApp(t testing.TB, env ...map[string]string) *laraveltest.Client {
	t.Helper()
	pages := func(route *routing.Router, _ *config.Config) {
		route.Get("/slowview", func(*web.Request) *web.Response {
			time.Sleep(10 * time.Millisecond)
			return web.View("slow", map[string]int{"ms": 60})
		})
		route.Get("/slowview/{ms}", func(r *web.Request) *web.Response {
			return web.View("slow", map[string]string{"ms": r.PathValue("ms")})
		})
		route.Get("/stringfirst", func(r *web.Request) *web.Response {
			if _, err := view.Render(r, "slow", map[string]int{"ms": 150}); err != nil {
				return web.Fail(err)
			}
			return web.View("slow", map[string]int{"ms": 60})
		})
		route.Get("/sub/literal", func(r *web.Request) *web.Response {
			if _, err := view.Render(r, "partial", map[string]int{"ms": 0}); err != nil {
				return web.Fail(err)
			}
			return web.JSON(map[string]bool{"ok": true})
		})
		route.Get("/sub/multiline", func(r *web.Request) *web.Response {
			if _, err := view.Render(
				r,
				"partial",
				map[string]int{"ms": 0},
			); err != nil {
				return web.Fail(err)
			}
			return web.JSON(map[string]bool{"ok": true})
		})
		route.Get("/sub/variable", func(r *web.Request) *web.Response {
			name := "partial"
			if _, err := view.Render(r, name, map[string]int{"ms": 0}); err != nil {
				return web.Fail(err)
			}
			return web.JSON(map[string]bool{"ok": true})
		})
		route.Get("/sub/twice", func(r *web.Request) *web.Response {
			for range 2 {
				if _, err := view.Render(r, "partial", map[string]int{"ms": 0}); err != nil {
					return web.Fail(err)
				}
			}
			return web.JSON(map[string]bool{"ok": true})
		})
		route.Get("/sub/hidden", func(r *web.Request) *web.Response {
			if _, err := view.Render(r, "hidden.card", map[string]int{"ms": 0}); err != nil {
				return web.Fail(err)
			}
			return web.JSON(map[string]bool{"ok": true})
		})
		route.Get("/sub/beforepage", func(r *web.Request) *web.Response {
			if _, err := view.Render(r, "partial", map[string]int{"ms": 150}); err != nil {
				return web.Fail(err)
			}
			return web.View("slow", map[string]int{"ms": 60})
		})
		route.Get("/sub/mail", func(r *web.Request) *web.Response {
			err := mail.To(mail.Addr("taylor@example.com")).Send(r, viewMail{})
			if err != nil {
				return web.Fail(err)
			}
			return web.JSON(map[string]bool{"ok": true})
		})
		route.Get("/noview", func(*web.Request) *web.Response { return web.JSON(map[string]bool{"ok": true}) })
		route.Get("/text", func(*web.Request) *web.Response { return web.NoContent() })
	}

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{debugbar.New()},
		Views: fstest.MapFS{
			"slow.html":        {Data: []byte(`<html><body>{{pause .ms}}ok</body></html>`)},
			"partial.html":     {Data: []byte(`<p>{{pause .ms}}partial</p>`)},
			"hidden/card.html": {Data: []byte(`<p>{{pause .ms}}card</p>`)},
		},
		ViewFuncs: func(context.Context) template.FuncMap {
			return template.FuncMap{"pause": func(ms any) string {
				var n int
				switch v := ms.(type) {
				case int:
					n = v
				case string:
					d, _ := time.ParseDuration(v + "ms")
					n = int(d.Milliseconds())
				}
				time.Sleep(time.Duration(n) * time.Millisecond)
				return ""
			}}
		},
		Routes: laravel.Routes{
			Web: pages,
			Bare: func(route *routing.Router, _ *config.Config) {
				route.Get("/barepage", func(*web.Request) *web.Response { return web.View("slow", map[string]int{"ms": 60}) })
			},
		},
	}, laraveltest.Env(viewEnv(env)))
}

func viewEnv(extra []map[string]string) map[string]string {
	all := map[string]string{"DATABASE_URL": "sqlite::memory:", "DEBUGBAR_STORAGE": "memory", "DEBUGBAR_ENABLED": "true"}
	for _, more := range extra {
		maps.Copy(all, more)
	}

	return all
}

type viewMail struct{}

func (viewMail) Build(context.Context) mail.Message {
	return mail.Message{Subject: "Hi", View: "partial", Data: map[string]int{"ms": 0}}
}

func viewActivity(t testing.TB, rec debugbar.Record) debugbar.Activity {
	t.Helper()
	for _, a := range rec.Activity {
		if a.Kind == debugbar.ActivityViews {
			return a
		}
	}
	t.Fatalf("got no view activity in %+v", rec.Activity)

	return debugbar.Activity{}
}

func TestAPageViewHasTheDurationOfItsRenderInsideTheHandlerPhase(t *testing.T) {
	client := viewApp(t)

	rec := recordOf(t, client, client.Get("/slowview").AssertOK())

	a, handler := viewActivity(t, rec), rec.Phases[1]
	if a.DurationMS == nil || *a.DurationMS < ms(renderTime) || *a.DurationMS > ms(renderTime)+60 {
		t.Fatalf("got duration %v, want about %.0f ms", a.DurationMS, ms(renderTime))
	}
	if start := a.AtMS - *a.DurationMS; start < handler.StartMS+5 || a.AtMS > handler.StartMS+handler.DurationMS+0.5 {
		t.Fatalf("got view %.1f to %.1f, want inside the handler phase %.1f to %.1f and after its 10 ms of work", start, a.AtMS, handler.StartMS, handler.StartMS+handler.DurationMS)
	}
}

func TestAStringRenderedBeforeThePageViewDoesNotMoveItsStart(t *testing.T) {
	client := viewApp(t)

	rec := recordOf(t, client, client.Get("/stringfirst").AssertOK())

	all := viewActivities(rec)
	a := all[len(all)-1]
	if a.DurationMS == nil || *a.DurationMS > ms(renderTime)+60 {
		t.Fatalf("got duration %v, want about %.0f ms and not the 150 ms string render", a.DurationMS, ms(renderTime))
	}
}

func TestAViewOnARouteWithoutTheMarkerHasItsStartButNoDuration(t *testing.T) {
	client := viewApp(t)

	rec := recordOf(t, client, client.Get("/barepage").AssertOK())

	a := viewActivity(t, rec)
	if a.DurationMS != nil || a.AtMS <= 0 || a.AtMS > rec.DurationMS {
		t.Fatalf("got at %.1f duration %v, want a start inside the request and no duration", a.AtMS, a.DurationMS)
	}
}

func TestResponsesWithoutAViewRecordNoViewActivity(t *testing.T) {
	client := viewApp(t)

	for _, path := range []string{"/noview", "/text"} {
		for _, a := range recordOf(t, client, client.Get(path)).Activity {
			if a.Kind == debugbar.ActivityViews {
				t.Fatalf("got %+v on %s, want no view activity", a, path)
			}
		}
	}
}

func TestConcurrentRequestsKeepTheirOwnViewDurations(t *testing.T) {
	client := viewApp(t)
	var wg sync.WaitGroup
	durations := map[string]float64{}
	var mu sync.Mutex

	for _, delay := range []string{"40", "120", "200"} {
		wg.Go(func() {
			rec := recordOf(t, client, client.Get("/slowview/"+delay).AssertOK())
			mu.Lock()
			defer mu.Unlock()
			if d := viewActivity(t, rec).DurationMS; d != nil {
				durations[delay] = *d
			}
		})
	}
	wg.Wait()

	for delay, want := range map[string]float64{"40": 40, "120": 120, "200": 200} {
		if got := durations[delay]; got < want || got > want+80 {
			t.Fatalf("got %v, want each duration within 80 ms of its delay", durations)
		}
	}
}

func viewActivities(rec debugbar.Record) []debugbar.Activity {
	var found []debugbar.Activity
	for _, a := range rec.Activity {
		if a.Kind == debugbar.ActivityViews {
			found = append(found, a)
		}
	}

	return found
}

func TestAViewRenderedToAStringIsListedWithItsNameAndNoDuration(t *testing.T) {
	for _, path := range []string{"/sub/literal", "/sub/multiline"} {
		client := viewApp(t)

		found := viewActivities(recordOf(t, client, client.Get(path).AssertOK()))

		if len(found) != 1 || found[0].Message != "partial" || found[0].DurationMS != nil || found[0].Fields.Value("view") != "partial" {
			t.Fatalf("got %+v on %s, want one partial view with no duration", found, path)
		}
	}
}

func TestAViewNamedByAVariableGetsTheNeutralNameAndTheLineThatRenderedIt(t *testing.T) {
	client := viewApp(t)

	found := viewActivities(recordOf(t, client, client.Get("/sub/variable").AssertOK()))

	if len(found) != 1 || found[0].Message != "view.Render" || !strings.HasPrefix(found[0].Fields.Value("file"), "views_test.go:") {
		t.Fatalf("got %+v, want the neutral name with the line that rendered it", found)
	}
}

func TestTwoRendersOfOneViewAreListedTwice(t *testing.T) {
	client := viewApp(t)

	found := viewActivities(recordOf(t, client, client.Get("/sub/twice").AssertOK()))

	if len(found) != 2 || found[0].Message != "partial" || found[1].Message != "partial" || found[1].AtMS < found[0].AtMS {
		t.Fatalf("got %+v, want two partial renders in order", found)
	}
}

func TestASubViewBeforeThePageViewIsListedOnceAndKeepsThePageViewsStart(t *testing.T) {
	client := viewApp(t)

	found := viewActivities(recordOf(t, client, client.Get("/sub/beforepage").AssertOK()))

	if len(found) != 2 {
		t.Fatalf("got %+v, want the sub view and the page view", found)
	}
	sub, page := found[0], found[1]
	if sub.Message != "partial" || sub.DurationMS != nil || page.Message != "slow" || page.DurationMS == nil || *page.DurationMS > ms(renderTime)+60 || page.Value == nil {
		t.Fatalf("got %+v and %+v, want a bare partial and a slow page view of about %.0f ms with its data", sub, page, ms(renderTime))
	}
}

func TestAnExcludedViewRenderedToAStringIsNotListed(t *testing.T) {
	client := viewApp(t, map[string]string{"DEBUGBAR_VIEW_EXCLUDE": "hidden."})

	found := viewActivities(recordOf(t, client, client.Get("/sub/hidden").AssertOK()))

	if len(found) != 0 {
		t.Fatalf("got %+v, want none", found)
	}
}

func TestTheViewsSwitchRemovesViewsRenderedToAString(t *testing.T) {
	client := viewApp(t, map[string]string{"DEBUGBAR_DISABLED_COLLECTORS": "views"})

	found := viewActivities(recordOf(t, client, client.Get("/sub/literal").AssertOK()))

	if len(found) != 0 {
		t.Fatalf("got %+v, want none", found)
	}
}

func TestAMailViewIsNotListedAsASubView(t *testing.T) {
	client := viewApp(t)

	found := viewActivities(recordOf(t, client, client.Get("/sub/mail").AssertOK()))

	if len(found) != 0 {
		t.Fatalf("got %+v, want none", found)
	}
}

func TestConcurrentRequestsKeepTheirOwnSubViews(t *testing.T) {
	client := viewApp(t)
	var wg sync.WaitGroup
	counts := make([]int, 6)

	for i := range counts {
		wg.Go(func() {
			path := "/sub/literal"
			if i%2 == 1 {
				path = "/sub/twice"
			}
			counts[i] = len(viewActivities(recordOf(t, client, client.Get(path).AssertOK())))
		})
	}
	wg.Wait()

	for i, got := range counts {
		if want := 1 + i%2; got != want {
			t.Fatalf("got %v, want 1 for even and 2 for odd requests", counts)
		}
	}
}
