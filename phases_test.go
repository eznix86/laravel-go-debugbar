package debugbar_test

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

const slice = 40 * time.Millisecond

var slowMiddleware = web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
	time.Sleep(slice)
	res := next(r)
	time.Sleep(slice)

	return res
})

func phaseApp(t testing.TB, change func(m *laravel.Middleware), env map[string]string) *laraveltest.Client {
	t.Helper()
	if change == nil {
		change = func(*laravel.Middleware) {}
	}
	all := map[string]string{"DATABASE_URL": "sqlite::memory:", "DEBUGBAR_STORAGE": "memory", "DEBUGBAR_ENABLED": "true"}
	for name, value := range env {
		all[name] = value
	}

	return laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{debugbar.New()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) { change(m) },
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/slow", func(*web.Request) *web.Response {
					time.Sleep(slice)
					return web.JSON(map[string]bool{"ok": true})
				})
				route.Get("/fail", func(*web.Request) *web.Response {
					time.Sleep(slice)
					return web.Fail(errors.New("the payment gateway timed out"))
				})
				route.Middleware(web.MiddlewareFunc(routeLevel)).Get("/guarded", func(*web.Request) *web.Response {
					return web.NoContent()
				})
				route.Get("/panic", func(*web.Request) *web.Response {
					time.Sleep(slice)
					panic("boom")
				})
				route.Get("/stream", func(*web.Request) *web.Response {
					return web.Stream(func(w io.Writer) error {
						time.Sleep(5 * slice)
						_, err := w.Write([]byte("done"))
						return err
					})
				})
			},
			Bare: func(route *routing.Router, _ *config.Config) {
				route.Middleware(web.MiddlewareFunc(routeLevel)).Get("/hook", func(*web.Request) *web.Response {
					time.Sleep(slice)
					return web.NoContent()
				})
			},
		},
	}, laraveltest.Env(all))
}

func prepended(r *web.Request, next web.Next) *web.Response  { return next(r) }
func appended(r *web.Request, next web.Next) *web.Response   { return next(r) }
func routeLevel(r *web.Request, next web.Next) *web.Response { return next(r) }

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func phaseDetails(rec debugbar.Record) []string {
	var parts []string
	for _, p := range rec.Phases {
		parts = append(parts, p.Kind+":"+p.Detail)
	}

	return parts
}

func TestPhasesSplitGlobalMiddlewareBeforeAndAfterFromTheHandler(t *testing.T) {
	client := phaseApp(t, func(m *laravel.Middleware) {
		m.Global.Append(slowMiddleware)
	}, nil)

	rec := recordOf(t, client, client.Get("/slow").AssertOK())

	if got := strings.Join(phaseDetails(rec), " "); !strings.HasPrefix(got, "middleware:before handler:") || !strings.HasSuffix(got, " middleware:after") {
		t.Fatalf("got phases %s, want before, handler, after", got)
	}
	before, handler, after := rec.Phases[0], rec.Phases[1], rec.Phases[2]
	if before.DurationMS < ms(slice) || handler.DurationMS < ms(slice) || handler.DurationMS > ms(slice)*1.9 || after.DurationMS < ms(slice) {
		t.Fatalf("got before %.1f handler %.1f after %.1f ms, want each at least %.0f and the handler under %.0f", before.DurationMS, handler.DurationMS, after.DurationMS, ms(slice), ms(slice)*1.9)
	}
}

func TestTheHandlerPhaseIsNamedAfterTheRecordsHandler(t *testing.T) {
	client := phaseApp(t, nil, nil)

	rec := recordOf(t, client, client.Get("/slow").AssertOK())

	if rec.Handler == nil || rec.Phases[1].Detail != *rec.Handler {
		t.Fatalf("got handler phase %q, want the record's handler %v", rec.Phases[1].Detail, rec.Handler)
	}
}

func TestPhasesRunInTimeOrderWithoutGaps(t *testing.T) {
	client := phaseApp(t, nil, nil)

	rec := recordOf(t, client, client.Get("/slow").AssertOK())

	end := 0.0
	for _, p := range rec.Phases {
		if p.StartMS < end-0.01 || p.StartMS > end+0.01 {
			t.Fatalf("phase %s:%s starts at %.2f, want %.2f: %+v", p.Kind, p.Detail, p.StartMS, end, rec.Phases)
		}
		end = p.StartMS + p.DurationMS
	}
	if end > rec.DurationMS+1 {
		t.Fatalf("phases end at %.2f ms, after the request at %.2f ms", end, rec.DurationMS)
	}
}

func TestWebMiddlewareTheAppAddsRunsInsideTheHandlerPhase(t *testing.T) {
	client := phaseApp(t, func(m *laravel.Middleware) {
		m.Web.Append(slowMiddleware)
	}, nil)

	rec := recordOf(t, client, client.Get("/slow").AssertOK())

	if handler := rec.Phases[1]; handler.DurationMS < ms(slice)*3 {
		t.Fatalf("got a handler phase of %.1f ms, want the app middleware and the handler together, at least %.0f", handler.DurationMS, ms(slice)*3)
	}
}

func TestWebMiddlewareTheAppPrependsRunsBeforeTheHandlerPhase(t *testing.T) {
	client := phaseApp(t, func(m *laravel.Middleware) {
		m.Web.Prepend(slowMiddleware)
	}, nil)

	rec := recordOf(t, client, client.Get("/slow").AssertOK())

	if before, handler, after := rec.Phases[0], rec.Phases[1], rec.Phases[2]; before.DurationMS < ms(slice) || handler.DurationMS > ms(slice)*1.9 || after.DurationMS < ms(slice) {
		t.Fatalf("got before %.1f handler %.1f after %.1f ms", before.DurationMS, handler.DurationMS, after.DurationMS)
	}
}

func TestMiddlewareThatAnswersItselfIsOneBeforePhaseWithNoHandler(t *testing.T) {
	client := phaseApp(t, func(m *laravel.Middleware) {
		m.Web.Prepend(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
			time.Sleep(slice)
			return web.Abort(403)
		}))
	}, nil)

	rec := recordOf(t, client, client.Get("/slow").AssertStatus(403))

	if len(rec.Phases) != 1 || rec.Phases[0].Kind != "middleware" || rec.Phases[0].Detail != "before" || rec.Phases[0].DurationMS < ms(slice) {
		t.Fatalf("got %+v, want one before phase of at least %.0f ms", rec.Phases, ms(slice))
	}
}

func TestAHandlerThatReturnsAnErrorStillGivesThreePhases(t *testing.T) {
	client := phaseApp(t, nil, nil)

	rec := recordOf(t, client, client.Get("/fail").AssertStatus(500))

	if got := phaseDetails(rec); len(got) != 3 || rec.Phases[1].Kind != "handler" || rec.Phases[1].DurationMS < ms(slice) {
		t.Fatalf("got %v %+v, want before, handler of at least %.0f ms, after", got, rec.Phases, ms(slice))
	}
}

func TestTheHandlerPhaseOfAStreamedBodyEndsWhenTheHandlerReturns(t *testing.T) {
	client := phaseApp(t, nil, nil)

	rec := recordOf(t, client, client.Get("/stream").AssertOK())

	if len(rec.Phases) != 3 || rec.Phases[1].DurationMS > ms(slice) {
		t.Fatalf("got %+v, want a handler phase far shorter than the %.0f ms stream", rec.Phases, ms(5*slice))
	}
}

func TestARouteOutsideTheWebAndAPIGroupsIsOneHandlerPhase(t *testing.T) {
	client := phaseApp(t, nil, nil)

	rec := recordOf(t, client, client.Get("/hook").AssertStatus(204))

	if len(rec.Phases) != 1 || rec.Phases[0].Kind != "handler" || rec.Phases[0].DurationMS < ms(slice) {
		t.Fatalf("got %+v, want one handler phase of at least %.0f ms", rec.Phases, ms(slice))
	}
}

func TestTheTimelineSwitchTurnsPhasesOff(t *testing.T) {
	client := phaseApp(t, nil, map[string]string{"DEBUGBAR_DISABLED_COLLECTORS": "timeline"})

	rec := recordOf(t, client, client.Get("/slow").AssertOK())

	if len(rec.Phases) != 0 {
		t.Fatalf("got %+v, want no phases", rec.Phases)
	}
}

func TestTheRouteMiddlewareListHidesThePhaseMarker(t *testing.T) {
	client := phaseApp(t, nil, nil)

	rec := recordOf(t, client, client.Get("/guarded").AssertStatus(204))

	want := []string{"go.laravel.com/middleware.EncryptCookies", "go.laravel.com/middleware.StartSession", "go.laravel.com/middleware.ValidateCSRFToken", "github.com/eznix86/laravel-go-debugbar_test.routeLevel"}
	if !slices.Equal(rec.Middleware, want) {
		t.Fatalf("got %v, want %v without the phase marker", rec.Middleware, want)
	}
}

func TestARecordStoredBeforePhasesExistedLoadsWithNone(t *testing.T) {
	client := storedRecord(t, 7, `{"id":7,"kind":"request","time_ms":1,"method":"GET","uri":"/old","status":200,"duration_ms":1.5,"queries":[],"messages":[],"activity":[],"measures":[],"custom":[],"ai":[]}`)

	client.WithIP("127.0.0.1").Get("/_debugbar/requests/7").AssertOK().AssertJSONPath("uri", "/old").AssertJSONCount("phases", 0)
}

func TestAHandlerThatPanicsStillGivesThreePhases(t *testing.T) {
	client := phaseApp(t, nil, nil)

	rec := recordOf(t, client, client.Get("/panic").AssertStatus(500))

	if got := phaseDetails(rec); len(got) != 3 || rec.Phases[1].Kind != "handler" || rec.Phases[1].DurationMS < ms(slice) {
		t.Fatalf("got %v %+v, want before, handler of at least %.0f ms, after", got, rec.Phases, ms(slice))
	}
}

func TestTheHandlerPhaseListsTheMiddlewareThatRunsInsideIt(t *testing.T) {
	client := phaseApp(t, func(m *laravel.Middleware) {
		m.Web.Prepend(web.MiddlewareFunc(prepended))
		m.Web.Append(web.MiddlewareFunc(appended))
	}, nil)

	rec := recordOf(t, client, client.Get("/guarded").AssertStatus(204))

	if got := rec.Phases[1].Includes; len(got) != 2 || !strings.HasSuffix(got[0], ".appended") || !strings.HasSuffix(got[1], ".routeLevel") {
		t.Fatalf("got includes %v, want the appended and the route-level middleware only", got)
	}
}

func TestTheMiddlewarePhasesListNoIncludes(t *testing.T) {
	client := phaseApp(t, func(m *laravel.Middleware) {
		m.Web.Prepend(web.MiddlewareFunc(prepended))
		m.Web.Append(web.MiddlewareFunc(appended))
	}, nil)

	rec := recordOf(t, client, client.Get("/guarded").AssertStatus(204))

	for _, phase := range []debugbar.Phase{rec.Phases[0], rec.Phases[2]} {
		if phase.Includes == nil || len(phase.Includes) != 0 {
			t.Fatalf("got %+v, want empty includes on a middleware phase", phase)
		}
	}
}

func TestARouteOutsideTheGroupsListsAllItsMiddlewareInTheHandlerPhase(t *testing.T) {
	client := phaseApp(t, nil, nil)

	rec := recordOf(t, client, client.Get("/hook").AssertStatus(204))

	if got := rec.Phases[0].Includes; len(got) != 1 || !strings.HasSuffix(got[0], "routeLevel") {
		t.Fatalf("got includes %v, want the route-level middleware", got)
	}
}

func TestARecordWithPhasesThatLackIncludesLoadsThemEmpty(t *testing.T) {
	client := storedRecord(t, 8, `{"id":8,"kind":"request","time_ms":1,"method":"GET","uri":"/old","status":200,"duration_ms":1.5,"queries":[],"messages":[],"activity":[],"measures":[],"custom":[],"ai":[],"phases":[{"kind":"handler","detail":"x","start_ms":0,"duration_ms":1}]}`)

	client.WithIP("127.0.0.1").Get("/_debugbar/requests/8").AssertOK().AssertJSONCount("phases.0.includes", 0)
}

func TestTheRouteSwitchClearsTheHandlerNameAndIncludes(t *testing.T) {
	client := phaseApp(t, nil, map[string]string{"DEBUGBAR_DISABLED_COLLECTORS": "route"})

	rec := recordOf(t, client, client.Get("/guarded").AssertStatus(204))

	handler := rec.Phases[1]
	if handler.Kind != "handler" || handler.Detail != "" || handler.Includes == nil || len(handler.Includes) != 0 {
		t.Fatalf("got %+v, want the handler phase without its name and includes", handler)
	}
}

func TestTheRouteSwitchKeepsTheThreePhaseTimings(t *testing.T) {
	client := phaseApp(t, nil, map[string]string{"DEBUGBAR_DISABLED_COLLECTORS": "route"})

	rec := recordOf(t, client, client.Get("/guarded").AssertStatus(204))

	if got := phaseDetails(rec); len(got) != 3 || rec.Phases[0].Detail != "before" || rec.Phases[2].Detail != "after" {
		t.Fatalf("got %v, want before, handler and after", got)
	}
}
