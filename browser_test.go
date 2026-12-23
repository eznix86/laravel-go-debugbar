//go:build browser

package debugbar_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/input"
	cdppage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	laravel "go.laravel.com"
	"go.laravel.com/broadcast"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/mail"
	"go.laravel.com/routing"
	"go.laravel.com/sms"
	"go.laravel.com/view"
	"go.laravel.com/web"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

const fixtureView = `<html><body>
<h1>Fixture</h1>
<ul id="list"><li>One</li><li>Two</li><li>Three</li></ul>
<button id="counter">0</button>
<div id="vue"><span id="vue-leaf">Vue leaf</span></div>
<p id="svelte">Svelte leaf</p>
<button id="react">React leaf</button>
<script>
document.getElementById('counter').addEventListener('click', function () {
  this.textContent = String(Number(this.textContent) + 1);
});
document.getElementById('vue').__vueParentComponent = {
  type: { __file: {{.vueFile}}, __name: 'Card' },
  parent: null
};
document.getElementById('svelte').__svelte_meta = { loc: { file: 'resources/js/Badge.svelte' } };
document.getElementById('react')['__reactFiber$test'] = {
  type: 'button',
  _debugStack: { stack: 'Error: react-stack-top-frame\n    at exports.jsxDEV (http://localhost:5174/node_modules/.vite/deps/react_jsx-dev-runtime.js?v=1:196:25)\n    at ReactButton (http://localhost:5174/resources/js/Button.tsx?t=1:7:25)' },
  return: null
};
</script>
</body></html>`

var sourceTags = map[string]string{
	"go.laravel.com/session/database.go:67": "BUTTON",
	"github.com/x/y/z.go:1":                 "BUTTON",
	"main.go:12":                            "A",
	"app/http/home.go:3":                    "A",
	"/srv/app/main.go:9":                    "A",
}

func recordFixtureActivity(r *web.Request, logger *slog.Logger) error {
	time.Sleep(5 * time.Millisecond)
	_, err := debugbar.Measure(r, "outer work", func(ctx context.Context) (int, error) {
		time.Sleep(5 * time.Millisecond)

		return debugbar.Measure(ctx, "inner work", func(context.Context) (int, error) {
			time.Sleep(5 * time.Millisecond)

			return 0, nil
		})
	})
	if err != nil {
		return err
	}
	rows, err := db.From(r).QueryContext(r, "select 1")
	if err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if _, err := db.From(r).ExecContext(r, "pragma user_version"); err != nil {
		return err
	}
	for location := range sourceTags {
		logger.ErrorContext(r, "failed at "+location, "type", "FixtureError", "location", location)
	}

	return nil
}

func recordTimelineActivity(r *web.Request) error {
	measure := func(ctx context.Context, label string, work func(context.Context) error) error {
		_, err := debugbar.Measure(ctx, label, func(ctx context.Context) (int, error) {
			return 0, work(ctx)
		})

		return err
	}
	pause := func(context.Context) error {
		time.Sleep(time.Millisecond)

		return nil
	}
	query := func(ctx context.Context, sql string) error {
		_, err := db.From(r).ExecContext(ctx, sql)

		return err
	}

	return errors.Join(
		measure(r, "boot step", pause),
		measure(r, "slow work", func(ctx context.Context) error {
			return errors.Join(
				measure(ctx, "prepare rows", pause),
				measure(ctx, "render rows", func(ctx context.Context) error {
					return measure(ctx, "format a row", pause)
				}),
				query(r, "select 1"),
				query(r, "select 1"),
			)
		}),
		measure(r, "notify", func(context.Context) error { return query(r, "pragma user_version") }),
		measure(r, "last step", pause),
	)
}

const pinnedTimes = `(() => {
	const times = {
		'boot step': [5, 15], 'slow work': [25, 120], 'prepare rows': [26, 10], 'render rows': [40, 25],
		'format a row': [41, 10], 'notify': [160, 20], 'last step': [186, 10],
	};
	const queries = [[70, 0.5], [140, 0.5], [165, 1]];
	const send = window.fetch;
	window.fetch = async (...args) => {
		const response = await send(...args);
		if (!/\/requests\/\d+$/.test(String(args[0])) || !response.ok) return response;
		const record = await response.json();
		if (record.uri === '/ai') {
			const span = (kind, name, parent, start_ms, duration_ms, extra = {}) => ({ kind, name, parent, start_ms, duration_ms, provider: kind === 'tool' ? '' : 'scripted', model: kind === 'tool' ? '' : 'scripted-1', usage: null, finish_reason: null, error: null, failovers: [], approvals: [], ...extra });
			const usage = (input_tokens, output_tokens, cached_tokens = 0, reasoning_tokens = 0) => ({ usage: { input_tokens, output_tokens, cached_tokens, reasoning_tokens } });
			record.duration_ms = 5000;
			record.phases = [];
			record.activity = [];
			record.queries = [];
			record.measures = [{ label: 'load rows', start_ms: 1400, duration_ms: 5, params: [] }];
			record.ai = [
				span('agent', 'concierge', null, 100, 3400, { ...usage(1000, 300), finish_reason: 'model' }),
				span('model', 'scripted-1', 0, 110, 500, usage(400, 50)),
				span('tool', 'look_up', 0, 620, 900),
				span('tool', 'forecast', 0, 630, 1200),
				span('model', 'scripted-1', 0, 1900, 400, { ...usage(600, 250, 128, 40), finish_reason: 'stop' }),
				span('tool', 'explode', 0, 2310, 100, { error: 'closed <img src=x>' }),
				span('agent', 'helper', 2, 640, 700, usage(40, 5)),
				span('model', 'scripted-1', 6, 650, 600, usage(40, 5)),
				span('embeddings', 'Embeddings', null, 3600, 200, usage(12, 0)),
			];
			return new Response(JSON.stringify(record), response);
		}
		if (record.uri !== '/timeline') return new Response(JSON.stringify(record), response);
		record.duration_ms = 200;
		record.phases = [
			{ kind: 'middleware', detail: 'before', start_ms: 0, duration_ms: 2, includes: [] },
			{ kind: 'handler', detail: 'app.timeline', start_ms: 2, duration_ms: 196, includes: ['app.Audit', 'app.<Throttle>'] },
			{ kind: 'middleware', detail: 'after', start_ms: 198, duration_ms: 2, includes: [] },
		];
		for (const entry of record.activity) [entry.at_ms, entry.duration_ms] = [197.5, 1];
		for (const measure of record.measures) [measure.start_ms, measure.duration_ms] = times[measure.label];
		record.queries.forEach((query, index) => ([query.start_ms, query.duration_ms] = queries[index]));
		if (window.__asJob) Object.assign(record, { kind: 'job', method: 'JOB', status: 0, uri: 'App\\Jobs\\Ship', route: null });
		if (window.__longSql) record.queries.forEach((query) => (query.sql = 'select "users"."id", "users"."name", "users"."email", "users"."created_at" from "users" where "users"."id" in (1, 2, 3, 4, 5, 6, 7, 8, 9) order by "users"."created_at" desc limit 50'));
		if (window.__longAi) record.ai = [
			{ kind: 'agent', name: 'concierge_with_a_very_long_agent_name', parent: null, start_ms: 10, duration_ms: 150, provider: 'a-provider-with-a-long-name', model: 'model-with-a-long-name-1', usage: null, finish_reason: null, error: null, failovers: [], approvals: [] },
			{ kind: 'model', name: 'a_model_call_named_at_great_length', parent: 0, start_ms: 20, duration_ms: 40, provider: 'a-provider-with-a-long-name', model: 'model-with-a-long-name-1', usage: null, finish_reason: null, error: null, failovers: [], approvals: [] },
		];
		if (window.__noPhases) delete record.phases;
		if (window.__repeatedPhases) record.phases[2].detail = 'before';
		if (window.__extras) {
			const entry = (kind, message, at_ms, duration_ms, fields = []) => ({ kind, message, at_ms, duration_ms, fields, code: null, trace: null });
			record.activity = [
				entry('http', 'GET https://api.example.com/users 200 12ms', 40, 12),
				entry('views', 'View rendered', 60, 3, [['view', 'welcome']]),
				entry('views', 'View rendered', 90, 3, [['view', 'footer']]),
				entry('cache', 'Cache key written', 100, 2, [['store', 'memory']]),
			];
		}
		return new Response(JSON.stringify(record), response);
	};
})()`

func sendConceptsInTheBrowser(ctx context.Context) error {
	send := func() error {
		return broadcast.SendNow(ctx, broadcast.Public("orders"), "OrderShipped", map[string]int{"order": 42})
	}

	return errors.Join(
		mail.To(mail.Addr("taylor@example.com")).Send(ctx, browserMail{}),
		sms.To("+15555550123").Send(ctx, "Your order shipped"),
		send(),
		send(),
	)
}

type browserMail struct{}

func (browserMail) Build(context.Context) mail.Message {
	return mail.Message{Subject: "Shipped", Text: "On its way"}
}

type fixture struct {
	base string
	ctx  context.Context
}

func startFixture(t *testing.T) *fixture {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{
		"resources/views/fixture.html",
		"resources/js/Card.vue",
		"resources/js/Badge.svelte",
		"resources/js/Button.tsx",
	} {
		path := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		content := []byte(nil)
		if strings.HasSuffix(file, ".html") {
			content = []byte(fixtureView)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)

	env := config.NewEnv(map[string]string{
		"APP_ENV":              "local",
		"APP_DEBUG":            "true",
		"APP_KEY":              crypt.GenerateKey(crypt.AES256CBC),
		"DEBUGBAR_ENABLED":     "true",
		"DEBUGBAR_STORAGE":     "memory",
		"DATABASE_URL":         "sqlite::memory:",
		"CACHE_STORE":          "memory",
		"SESSION_DRIVER":       "memory",
		"QUEUE_CONNECTION":     "sync",
		"OTEL_SDK_DISABLED":    "true",
		"SMS_FROM":             "+15555550100",
		"BROADCAST_CONNECTION": "log",
	})
	var logger *slog.Logger
	app, err := laravel.New(laravel.Options{
		Env:      env,
		Config:   config.FromEnv(env),
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{debugbar.New()},
		Views:    fstest.MapFS{"fixture.html": {Data: []byte(fixtureView)}},
		LogHandler: func(next slog.Handler, _ *config.Env) (slog.Handler, error) {
			logger = slog.New(next)

			return next, nil
		},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/fixture", func(r *web.Request) *web.Response {
				if err := recordFixtureActivity(r, logger); err != nil {
					return web.Fail(err)
				}

				return web.View("fixture", map[string]any{"vueFile": filepath.Join(root, "resources", "js", "Card.vue")})
			})
			route.Get("/timeline", func(r *web.Request) *web.Response {
				if err := recordTimelineActivity(r); err != nil {
					return web.Fail(err)
				}

				return web.View("fixture", map[string]any{"vueFile": ""})
			})
			route.Get("/subview", func(r *web.Request) *web.Response {
				if _, err := view.Render(r, "fixture", map[string]any{"vueFile": ""}); err != nil {
					return web.Fail(err)
				}

				return web.View("fixture", map[string]any{"vueFile": "", "page": true})
			})
			route.Get("/ai", func(*web.Request) *web.Response {
				return web.View("fixture", map[string]any{"vueFile": ""})
			})
			route.Get("/concepts", func(r *web.Request) *web.Response {
				_, err := debugbar.Measure(r, "checkout", func(ctx context.Context) (int, error) {
					time.Sleep(5 * time.Millisecond)

					return 0, errors.Join(
						cache.Put(ctx, "greeting", "hello", time.Minute),
						sendConceptsInTheBrowser(ctx),
					)
				})
				if err != nil {
					return web.Fail(err)
				}
				_, err = debugbar.Measure(r, "receipt", func(context.Context) (int, error) { return 0, nil })
				if err != nil {
					return web.Fail(err)
				}

				return web.View("fixture", map[string]any{"vueFile": ""})
			})
			route.Get("/boom", func(*web.Request) *web.Response {
				return web.Fail(errors.New("the payment gateway timed out"))
			})
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)

	options := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.WindowSize(1280, 900))
	if path := os.Getenv("CHROME_PATH"); path != "" {
		options = append(options, chromedp.ExecPath(path))
	}
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), options...)
	t.Cleanup(cancelAllocator)
	browser, cancelBrowser := chromedp.NewContext(allocator)
	t.Cleanup(cancelBrowser)
	if err := chromedp.Do(browser, chromedp.EmulateViewport(1280, 900)); err != nil {
		t.Fatal(err)
	}
	ctx, cancelTimeout := context.WithTimeout(browser, 40*time.Second)
	t.Cleanup(cancelTimeout)

	if err := chromedp.Do(ctx, chromedp.Navigate(server.URL+"/fixture")); err != nil {
		t.Fatal(err)
	}
	f := &fixture{base: server.URL, ctx: ctx}
	f.barReady(t)

	return f
}

func (f *fixture) barReady(t *testing.T) {
	t.Helper()
	f.visible(t, `[data-action="annotate"]`)
	f.waitFor(t, 10*time.Second, `!!window.__debugbar?.id && !!document.querySelector('[data-tab="logs"]') && !!document.querySelector('[data-tab="config"]')`)
	f.settle(t)
}

func transient(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "Cannot find context") || strings.Contains(err.Error(), "Execution context was destroyed") || strings.Contains(err.Error(), "Inspected target navigated"))
}

func (f *fixture) run(t *testing.T, actions ...chromedp.Action[chromedp.Void]) {
	t.Helper()
	if err := chromedp.Do(f.ctx, actions...); err != nil {
		t.Fatal(err)
	}
}

func eval[T any](t *testing.T, f *fixture, script string) T {
	t.Helper()
	got, err := chromedp.Run(f.ctx, chromedp.Evaluate[T](script))
	for attempt := 0; transient(err) && attempt < 100; attempt++ {
		time.Sleep(50 * time.Millisecond)
		got, err = chromedp.Run(f.ctx, chromedp.Evaluate[T](script))
	}
	if err != nil {
		t.Fatal(err)
	}

	return got
}

func (f *fixture) mutate(t *testing.T, script string) {
	t.Helper()
	eval[bool](t, f, "("+script+", true)")
}

func (f *fixture) waitFor(t *testing.T, within time.Duration, script string) {
	t.Helper()
	deadline := time.Now().Add(within)
	var err error
	for {
		var ok bool
		ok, err = chromedp.Run(f.ctx, chromedp.Evaluate[bool]("!!("+script+")"))
		if err == nil && ok {
			return
		}
		if err != nil && !transient(err) {
			break
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("the page never satisfied %s: %v", script, err)
	}
	t.Fatalf("the page never satisfied %s", script)
}

func (f *fixture) visible(t *testing.T, selector string) {
	t.Helper()
	f.waitFor(t, 10*time.Second, fmt.Sprintf(`(() => {
		const node = document.querySelector(%q);
		if (!node) return false;
		const box = node.getBoundingClientRect();
		return box.width > 0 && box.height > 0 && getComputedStyle(node).visibility !== 'hidden';
	})()`, selector))
}

func (f *fixture) click(t *testing.T, selector string) {
	t.Helper()
	f.visible(t, selector)
	point := eval[[]float64](t, f, fmt.Sprintf(`(() => {
		const node = document.querySelector(%q);
		node.scrollIntoView({ block: 'nearest', inline: 'nearest' });
		const box = node.getBoundingClientRect();
		return [box.left + box.width / 2, box.top + box.height / 2];
	})()`, selector))
	f.mouse(t, chromedp.MouseMoved, point[0], point[1], 0)
	f.mouse(t, chromedp.MousePressed, point[0], point[1], 1)
	f.mouse(t, chromedp.MouseReleased, point[0], point[1], 1)
}

func (f *fixture) showBar(t *testing.T, tab, dock string, width int, ready string) {
	t.Helper()
	saved := fmt.Sprintf(`{"view":"open","tab":%q,"dock":%q,"width":%d}`, tab, dock, width)
	f.mutate(t, fmt.Sprintf(`localStorage.setItem('laravel-debugbar', %q)`, saved))
	f.run(t, chromedp.Navigate(f.base+"/fixture"))
	f.waitFor(t, 5*time.Second, fmt.Sprintf(`!!document.querySelector(%q)`, ready))
}

func (f *fixture) showTimeline(t *testing.T, dock string, width int) {
	t.Helper()
	f.showTimelineWith(t, dock, width, nil, "")
}

func (f *fixture) showTimelineWith(t *testing.T, dock string, width int, extra map[string]any, script string) {
	t.Helper()
	state := map[string]any{"view": "open", "tab": "timeline", "dock": dock, "width": width, "height": 600}
	maps.Copy(state, extra)
	saved, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	f.mutate(t, fmt.Sprintf(`localStorage.setItem('laravel-debugbar', %q)`, saved))
	f.run(t,
		chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
			_, err := cdp.Call(ctx, target, cdppage.AddScriptToEvaluateOnNewDocument, cdppage.AddScriptToEvaluateOnNewDocumentParams{Source: script + ";" + pinnedTimes})

			return err
		}),
		chromedp.Navigate(f.base+"/timeline"))
	f.waitFor(t, 5*time.Second, `!!document.querySelector('.dbb-tl-label') && getComputedStyle(document.querySelector('.dbb-tl-label')).position === 'sticky' && !!document.querySelector('[data-tab="logs"]') && !!document.querySelector('[data-tab="config"]')`)
	f.settle(t)
}

func (f *fixture) settle(t *testing.T) {
	t.Helper()
	f.mutate(t, `window.__settled = false, requestAnimationFrame(() => requestAnimationFrame(() => window.__settled = true))`)
	f.waitFor(t, 5*time.Second, `window.__settled`)
}

func (f *fixture) mouse(t *testing.T, kind input.DispatchMouseEventType, x, y float64, count int) {
	t.Helper()
	f.run(t, chromedp.MouseEvent(kind, x, y, chromedp.ButtonLeft, chromedp.ClickCount(count)))
}

func (f *fixture) handlePoint(t *testing.T) (float64, float64) {
	t.Helper()
	point := eval[[]float64](t, f, `(() => {
		const axis = document.querySelector('.dbb-tl-axis').getBoundingClientRect();
		const handle = document.querySelector('.dbb-tl-handle').getBoundingClientRect();
		return [handle.left + handle.width / 2, axis.top + axis.height / 2];
	})()`)

	return point[0], point[1]
}

func (f *fixture) doubleClickHandle(t *testing.T) {
	t.Helper()
	x, y := f.handlePoint(t)
	for count := 1; count <= 2; count++ {
		f.mouse(t, chromedp.MousePressed, x, y, count)
		f.mouse(t, chromedp.MouseReleased, x, y, count)
	}
}

func (f *fixture) dragNames(t *testing.T, by float64) {
	t.Helper()
	x, y := f.handlePoint(t)
	f.mouse(t, chromedp.MouseMoved, x, y, 1)
	f.mouse(t, chromedp.MousePressed, x, y, 1)
	for part := 1.0; part <= 4; part++ {
		f.mouse(t, chromedp.MouseMoved, x+by*part/4, y, 1)
	}
	f.mouse(t, chromedp.MouseReleased, x+by, y, 1)
}

func (f *fixture) press(t *testing.T, key string, code int64) {
	t.Helper()
	for _, kind := range []input.DispatchKeyEventType{input.DispatchKeyEventTypeKeyDown, input.DispatchKeyEventTypeKeyUp} {
		f.run(t, chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
			_, err := cdp.Call(ctx, target, input.DispatchKeyEvent, input.DispatchKeyEventParams{Type: kind, Key: key, Code: key, WindowsVirtualKeyCode: code, NativeVirtualKeyCode: code})

			return err
		}))
	}
}

func (f *fixture) namesWidth(t *testing.T) float64 {
	t.Helper()

	return eval[float64](t, f, `document.querySelector('.dbb-tl-axis .dbb-tl-label').getBoundingClientRect().width`)
}

func (f *fixture) rowKey(t *testing.T, name string) string {
	t.Helper()

	return eval[string](t, f, fmt.Sprintf(`[...document.querySelectorAll('.dbb-tl-row[data-tip]')].find((row) => row.querySelector('.dbb-tl-name').textContent === %q).dataset.focusKey`, name))
}

func (f *fixture) clickRow(t *testing.T, name string) {
	t.Helper()
	f.click(t, fmt.Sprintf(`[data-focus-key="%s"] .dbb-tl-name`, f.rowKey(t, name)))
}

func (f *fixture) selected(t *testing.T) []string {
	t.Helper()

	return eval[[]string](t, f, `[...document.querySelectorAll('.dbb-tl-row.is-selected .dbb-tl-name')].map((name) => name.textContent)`)
}

type edgeMarks struct {
	Wrong float64 `json:"wrong"`
	Shown float64 `json:"shown"`
	Under float64 `json:"under"`
}

func (f *fixture) edges(t *testing.T) edgeMarks {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		got := eval[edgeMarks](t, f, edgesScript)
		if (got.Wrong == 0 && got.Under == 0) || time.Now().After(deadline) {
			return got
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (f *fixture) zoom(t *testing.T, level int) {
	t.Helper()
	f.click(t, fmt.Sprintf(`[data-zoom="%d"]`, level))
	f.waitFor(t, 5*time.Second, fmt.Sprintf(`document.querySelector('[data-zoom="%d"]').getAttribute('aria-pressed') === 'true'`, level))
}

func (f *fixture) renderAgain(t *testing.T) {
	t.Helper()
	f.click(t, `[data-action="settings"]`)
	f.waitFor(t, 5*time.Second, `!document.querySelector('.dbb-timeline')`)
	f.click(t, `[data-action="settings"]`)
	f.waitFor(t, 5*time.Second, `!!document.querySelector('.dbb-timeline')`)
}

func (f *fixture) rowNames(t *testing.T) []string {
	t.Helper()

	return eval[[]string](t, f, `[...document.querySelectorAll('.dbb-tl-row[data-tip] .dbb-tl-name')].map((name) => name.textContent)`)
}

func (f *fixture) toggle(t *testing.T, name string) {
	t.Helper()
	key := eval[string](t, f, fmt.Sprintf(`[...document.querySelectorAll('.dbb-tl-toggle')].find((button) => button.closest('.dbb-tl-row').querySelector('.dbb-tl-name').textContent === %q).dataset.focusKey`, name))
	f.click(t, fmt.Sprintf(`[data-focus-key="%s"]`, key))
}

const edgesScript = `(() => {
	const scroller = document.querySelector('.dbb-tl-scroll');
	const names = scroller.querySelector('.dbb-tl-label').getBoundingClientRect().right;
	const edge = scroller.getBoundingClientRect().right;
	let wrong = 0, shown = 0, under = 0;
	for (const row of scroller.querySelectorAll('.dbb-tl-row[data-tip]')) {
		const left = row.querySelector('.dbb-tl-edge.is-left');
		const right = row.querySelector('.dbb-tl-edge.is-right');
		if (!left) continue;
		const track = row.querySelector('.dbb-tl-track').getBoundingClientRect();
		const box = row.querySelector('.dbb-tl-bar').getBoundingClientRect();
		const from = Math.max(track.left, names);
		const to = Math.min(track.right, edge);
		if (to - from >= 90 && (left.hidden !== !(box.right <= from + 0.5) || right.hidden !== !(box.left >= to - 0.5))) wrong++;
		for (const mark of [left, right].filter((mark) => !mark.hidden)) {
			shown++;
			const at = mark.getBoundingClientRect();
			if (at.left < names - 0.5 || at.right > edge + 0.5) under++;
		}
		const time = row.querySelector('.dbb-tl-time');
		if (time.parentElement.classList.contains('dbb-tl-track') && getComputedStyle(time).visibility !== 'hidden') {
			const at = time.getBoundingClientRect();
			if (at.left < names - 0.5 || at.right > edge + 0.5) under++;
		}
	}
	return { wrong, shown, under };
})()`

type placed struct {
	Name  string `json:"name"`
	Side  string `json:"side"`
	Cut   bool   `json:"cut"`
	Badge bool   `json:"badge"`
}

func (f *fixture) durations(t *testing.T) []placed {
	t.Helper()

	return eval[[]placed](t, f, `[...document.querySelectorAll('.dbb-tl-row[data-tip]')].filter((row) => !row.querySelector('.is-dot')).map((row) => {
		const time = row.querySelector('.dbb-tl-time');
		const text = time.getBoundingClientRect();
		const holder = time.parentElement.getBoundingClientRect();
		const bar = row.querySelector('.dbb-tl-bar').getBoundingClientRect();
		const edge = time.dataset.side === 'before' || time.dataset.side === 'after';
		return {
			name: row.querySelector('.dbb-tl-name').textContent,
			side: edge ? time.dataset.side : time.parentElement.classList.contains('dbb-tl-label') ? 'name' : text.left >= bar.right ? 'right' : text.right <= bar.left ? 'left' : 'on the bar',
			cut: text.left < holder.left - 0.5 || text.right > holder.right + 0.5,
			badge: !!time.querySelector('.dbb-tl-slowest'),
		};
	})`)
}

func (f *fixture) annotate(t *testing.T, selector, note string) {
	t.Helper()
	f.click(t, `[data-action="annotate"]`)
	f.click(t, selector)
	f.click(t, `.dbb-popup-note`)
	f.run(t, chromedp.KeyEvent(note))
	f.click(t, `[data-popup="save"]`)
	f.waitFor(t, 5*time.Second, `document.querySelectorAll('.dbb-pin').length > 0`)
}

func (f *fixture) isOnTopOf(t *testing.T, selector, container string) bool {
	t.Helper()

	return eval[bool](t, f, fmt.Sprintf(`(() => {
		const box = document.querySelector(%q).getBoundingClientRect();
		const hit = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
		return !!hit?.closest(%q);
	})()`, selector, container))
}

func (f *fixture) annotations(t *testing.T) []debugbar.Annotation {
	t.Helper()
	res, err := http.Get(f.base + "/_debugbar/annotations")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("got status %d listing the annotations", res.StatusCode)
	}
	var got []debugbar.Annotation
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}

	return got
}

func (f *fixture) only(t *testing.T) debugbar.Annotation {
	t.Helper()
	got := f.annotations(t)
	if len(got) != 1 {
		t.Fatalf("got %d annotations, want 1", len(got))
	}

	return got[0]
}

func TestPickingAnElementAndSavingANoteStoresItWithAMarker(t *testing.T) {
	f := startFixture(t)
	requestID := eval[float64](t, f, `window.__debugbar.id`)

	f.annotate(t, "#list li:nth-child(2)", "Make this bolder")

	got := f.only(t)
	if got.Note != "Make this bolder" || got.Status != debugbar.AnnotationPending || got.Path != "/fixture" {
		t.Fatalf("got note %q, status %q, path %q", got.Note, got.Status, got.Path)
	}
	if got.Element.Tag != "li" || got.Element.Text != "Two" || !strings.Contains(got.Selector, "li") {
		t.Fatalf("got element %+v, selector %q, want the second list item", got.Element, got.Selector)
	}
	if got.RequestID != uint64(requestID) || got.Request != "GET /fixture" || got.ViewFile != "resources/views/fixture.html" {
		t.Fatalf("got request %d %q, view %q, want %d GET /fixture resources/views/fixture.html", got.RequestID, got.Request, got.ViewFile, uint64(requestID))
	}
	pin := eval[string](t, f, `document.querySelector('.dbb-pin').textContent`)
	if pin != "1" {
		t.Fatalf("got marker %q, want 1", pin)
	}
}

func TestPickModeSwallowsThePagesClickAndEscapeLeavesIt(t *testing.T) {
	f := startFixture(t)
	f.mutate(t, `window.__windowClicks = 0, window.addEventListener('click', () => window.__windowClicks++, true)`)

	f.click(t, `[data-action="annotate"]`)
	f.click(t, `#counter`)
	f.visible(t, `.dbb-popup-note`)
	counter := eval[string](t, f, `document.getElementById('counter').textContent`)
	if counter != "0" {
		t.Fatalf("got counter %q after a pick, want 0", counter)
	}
	if clicks := eval[float64](t, f, `window.__windowClicks`); clicks != 1 {
		t.Fatalf("got %v clicks on a window listener the page added later, want only the click on the Annotate button", clicks)
	}

	f.click(t, `[data-popup="cancel"]`)
	f.click(t, `[data-action="annotate"]`)
	if !eval[bool](t, f, `document.documentElement.classList.contains('dbb-picking')`) {
		t.Fatal("pick mode did not start")
	}
	f.run(t, chromedp.KeyEvent("\x1b"))
	f.waitFor(t, 3*time.Second, `!document.documentElement.classList.contains('dbb-picking')`)

	f.click(t, `#counter`)
	counter = eval[string](t, f, `document.getElementById('counter').textContent`)
	if counter != "1" {
		t.Fatalf("got counter %q after a click outside pick mode, want 1", counter)
	}
}

func TestTheFrameworkAdaptersGiveTheComponentNameAndFile(t *testing.T) {
	cases := []struct {
		name, selector, framework, component, file string
	}{
		{"vue", "#vue-leaf", "vue", "Card", "resources/js/Card.vue"},
		{"svelte", "#svelte", "svelte", "Badge", "resources/js/Badge.svelte"},
		{"react 19", "#react", "react", "ReactButton", "resources/js/Button.tsx"},
	}
	for _, want := range cases {
		t.Run(want.name, func(t *testing.T) {
			f := startFixture(t)

			f.annotate(t, want.selector, "Check the component")

			got := f.only(t).Component
			if got == nil {
				t.Fatal("the annotation has no component")
			}
			if got.Framework != want.framework || got.Name != want.component || got.File != want.file {
				t.Fatalf("got %+v, want %s %s %s", *got, want.framework, want.component, want.file)
			}
		})
	}
}

func TestAMarkerFollowsItsElementByTextAndGoesWhenTheElementIsRemoved(t *testing.T) {
	f := startFixture(t)
	f.annotate(t, "#list li:nth-child(2)", "Rename this row")

	f.mutate(t, `(() => {
		const row = document.createElement('li');
		row.textContent = 'Zero';
		const list = document.getElementById('list');
		list.insertBefore(row, list.firstChild);
	})()`)
	f.waitFor(t, 5*time.Second, `(() => {
		const pin = document.querySelector('.dbb-pin');
		const row = [...document.querySelectorAll('#list li')].find((li) => li.textContent === 'Two');
		return pin && !pin.hidden && Math.abs(parseFloat(pin.style.top) - row.getBoundingClientRect().top) < 1;
	})()`)

	f.mutate(t, `[...document.querySelectorAll('#list li')].find((li) => li.textContent === 'Two').remove()`)
	f.waitFor(t, 5*time.Second, `document.querySelectorAll('.dbb-pin').length === 0`)
	f.click(t, `[data-tab="annotations"]`)
	f.waitFor(t, 5*time.Second, `document.querySelector('.dbb-annotation-line.is-missing')?.textContent === 'The element is not on this page anymore.'`)
}

func TestResolvingANoteThroughTheAPIRemovesItsMarkerWithoutAReload(t *testing.T) {
	f := startFixture(t)
	f.annotate(t, "#list li:nth-child(3)", "Resolve me from outside")
	f.mutate(t, `window.__stayed = performance.timeOrigin`)
	id := f.only(t).ID

	request, err := http.NewRequest(http.MethodPatch, fmt.Sprintf("%s/_debugbar/annotations/%d", f.base, id), strings.NewReader(`{"status":"resolved"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("got status %d resolving the note: %s", res.StatusCode, body)
	}

	f.waitFor(t, 5*time.Second, `document.querySelectorAll('.dbb-pin').length === 0`)
	if !eval[bool](t, f, `window.__stayed === performance.timeOrigin`) {
		t.Fatal("the page reloaded")
	}
}

func TestTheButtonsOfAQueryRowEndAtTheEdgeOfTheToolbarWithOrWithoutExplain(t *testing.T) {
	f := startFixture(t)
	f.showBar(t, "queries", "bottom", 0, ".dbb-table .dbb-actions .dbb-action")

	got := eval[map[string]float64](t, f, `(() => {
		const right = (element) => element.getBoundingClientRect().right;
		const rows = [...document.querySelectorAll('.dbb-table tr')];
		const lastButton = (row) => [...row.querySelectorAll('.dbb-actions .dbb-action')].at(-1);
		return {
			toolbar: right(document.querySelector('.dbb-toolbar .dbb-group')),
			divider: right(document.querySelector('.dbb-table')),
			withExplain: right(lastButton(rows.find((row) => row.querySelector('[data-action="explain"]')))),
			withoutExplain: right(lastButton(rows.find((row) => !row.querySelector('[data-action="explain"]')))),
		};
	})()`)

	for _, name := range []string{"divider", "withExplain", "withoutExplain"} {
		if math.Abs(got[name]-got["toolbar"]) > 0.5 {
			t.Errorf("got %s ending at %.1f, want %.1f like the toolbar", name, got[name], got["toolbar"])
		}
	}
}

func TestTimelineLabelsStartAtTheSameLeftEdgeInTheBottomDock(t *testing.T) {
	f := startFixture(t)
	f.showBar(t, "timeline", "bottom", 0, ".dbb-tl-row .dbb-tl-bar")

	got := eval[map[string][]float64](t, f, `(() => {
		const rows = [...document.querySelectorAll('.dbb-tl-row:not(.dbb-tl-axis)')];
		const left = (row, selector) => row.querySelector(selector).getBoundingClientRect().left;
		return {
			labels: rows.map((row) => left(row, '.dbb-tl-label')),
			bars: rows.map((row) => left(row, '.dbb-tl-bar')),
		};
	})()`)

	if len(got["labels"]) < 3 || slices.Max(got["bars"])-slices.Min(got["bars"]) < 20 {
		t.Fatalf("got labels at %v and bars at %v, want rows whose bars start apart", got["labels"], got["bars"])
	}
	if spread := slices.Max(got["labels"]) - slices.Min(got["labels"]); spread > 0.5 {
		t.Errorf("got labels starting %.1fpx apart at %v, want the same left edge", spread, got["labels"])
	}
}

func TestNamesAndBarsSitSideBySideAtEveryWidthAndThePanelNeverScrollsSideways(t *testing.T) {
	f := startFixture(t)
	for _, dock := range []struct {
		name  string
		width int
	}{{"bottom", 0}, {"right", 600}, {"right", 440}, {"right", 280}} {
		f.showTimeline(t, dock.name, dock.width)

		got := eval[map[string]float64](t, f, `(() => {
			const body = document.querySelector('.dbb-body');
			const rows = [...document.querySelectorAll('.dbb-tl-row:not(.dbb-tl-axis)')];
			const sideBySide = (row) => {
				const label = row.querySelector('.dbb-tl-label').getBoundingClientRect();
				const track = row.querySelector('.dbb-tl-track').getBoundingClientRect();
				return label.right <= track.left + 0.5 && Math.abs(label.top - track.top) <= 0.5;
			};
			return {
				scrolls: body.scrollWidth > body.clientWidth ? 1 : 0,
				stacked: rows.filter((row) => !sideBySide(row)).length,
				rows: rows.length,
			};
		})()`)

		if got["rows"] < 3 {
			t.Fatalf("got %v rows in the %s dock %d, want timeline rows", got["rows"], dock.name, dock.width)
		}
		if got["stacked"] != 0 {
			t.Errorf("got %v names above their bars in the %s dock %d, want none", got["stacked"], dock.name, dock.width)
		}
		if got["scrolls"] != 0 {
			t.Errorf("got a panel that scrolls sideways in the %s dock %d", dock.name, dock.width)
		}
	}
}

func TestInTheSideDockTheQueriesTabDoesNotScrollSidewaysAndKeepsEveryButtonInsideTheBar(t *testing.T) {
	f := startFixture(t)
	for _, width := range []int{440, 280} {
		f.showBar(t, "queries", "right", width, ".dbb-table .dbb-actions .dbb-action")

		got := eval[struct {
			Dock    float64 `json:"dock"`
			Scrolls bool    `json:"scrolls"`
			Buttons int     `json:"buttons"`
			Outside int     `json:"outside"`
		}](t, f, `(() => {
			const body = document.querySelector('.dbb-body');
			const bar = document.getElementById('laravel-debugbar').getBoundingClientRect();
			const buttons = [...document.querySelectorAll('.dbb-table .dbb-actions .dbb-action')];
			return {
				dock: bar.width,
				scrolls: body.scrollWidth > body.clientWidth,
				buttons: buttons.length,
				outside: buttons.filter((button) => {
					const box = button.getBoundingClientRect();
					return box.left < bar.left || box.right > bar.right;
				}).length,
			};
		})()`)

		if math.Abs(got.Dock-float64(width)) > 1 || got.Buttons < 4 {
			t.Fatalf("got a dock %v wide with %d buttons, want %d wide with the buttons of every row", got.Dock, got.Buttons, width)
		}
		if got.Scrolls {
			t.Errorf("got a Queries tab that scrolls sideways at %dpx", width)
		}
		if got.Outside != 0 {
			t.Errorf("got %d buttons outside the bar at %dpx, want none", got.Outside, width)
		}
	}
}

func TestAFrameworkFileIsACopyButtonAndAnAppFileIsAnEditorLink(t *testing.T) {
	f := startFixture(t)
	f.showBar(t, "exceptions", "bottom", 0, ".dbb-exception .dbb-sub")

	got := eval[map[string]string](t, f, `Object.fromEntries([...document.querySelectorAll('.dbb-exception .dbb-sub > *')].map((element) => [element.textContent, element.tagName]))`)

	if !maps.Equal(got, sourceTags) {
		t.Errorf("got %v, want %v", got, sourceTags)
	}
}

func TestTheDebugbarStaysUsableOnTheErrorPage(t *testing.T) {
	f := startFixture(t)
	f.run(t, chromedp.Navigate(f.base+"/boom"))
	f.visible(t, `.laravel-error`)
	f.visible(t, `#laravel-debugbar [data-tab="exceptions"]`)
	const hiddenBelowTheBar = `(() => {
		const overlay = document.querySelector('.laravel-error');
		overlay.scrollTop = overlay.scrollHeight;
		const bar = document.getElementById('laravel-debugbar').getBoundingClientRect();
		return document.querySelector('.laravel-error main').getBoundingClientRect().bottom - bar.top;
	})()`

	if covered := eval[float64](t, f, hiddenBelowTheBar); covered > 0.5 {
		t.Errorf("got the end of the error page %.1fpx under the collapsed bar, want it scrolled above", covered)
	}
	if !f.isOnTopOf(t, `#laravel-debugbar [data-tab="exceptions"]`, "#laravel-debugbar") {
		t.Error("got the error overlay on top of the Exceptions tab, want the debugbar on top")
	}

	f.click(t, `#laravel-debugbar [data-tab="exceptions"]`)
	f.waitFor(t, 5*time.Second, `document.getElementById('laravel-debugbar').classList.contains('is-open') && !!document.querySelector('.dbb-exception')`)
	if covered := eval[float64](t, f, hiddenBelowTheBar); covered > 0.5 {
		t.Errorf("got the end of the error page %.1fpx under the open panel, want it scrolled above", covered)
	}
}

func TestAnnotationMarkersShowAboveTheErrorPageAndStayUnderTheDebugbar(t *testing.T) {
	f := startFixture(t)
	f.run(t, chromedp.Navigate(f.base+"/boom"))
	f.visible(t, `.laravel-error`)
	f.visible(t, `#laravel-debugbar [data-action="annotate"]`)
	if !f.isOnTopOf(t, `#laravel-debugbar [data-action="annotate"]`, "#laravel-debugbar") {
		t.Fatal("got the error overlay on top of the Annotate button, want the debugbar on top")
	}
	f.annotate(t, ".laravel-error h1", "Name the exception")

	if !f.isOnTopOf(t, ".dbb-pin", "#dbb-annotations") {
		t.Error("got the error overlay on top of the annotation marker, want the marker above it")
	}

	f.click(t, `.dbb-pin`)
	f.visible(t, `.dbb-popup`)
	popupUnderBar := eval[bool](t, f, `(() => {
		const tab = document.querySelector('#laravel-debugbar [data-tab="exceptions"]').getBoundingClientRect();
		const popup = document.querySelector('.dbb-popup');
		popup.style.left = tab.left + 'px';
		popup.style.top = tab.top + 'px';
		const hit = document.elementFromPoint(tab.left + tab.width / 2, tab.top + tab.height / 2);
		return !!hit?.closest('#laravel-debugbar');
	})()`)
	if !popupUnderBar {
		t.Error("got the annotation popup on top of the debugbar, want the debugbar above it")
	}
}

const trackWidth = `document.querySelector('.dbb-tl-axis .dbb-tl-track').getBoundingClientRect().width`

func TestTheBarsAreaIs420pxAtLeastSoSmallSizesScrollInsideTheTimelineAndWideOnesFit(t *testing.T) {
	f := startFixture(t)
	const overflow = `(() => {
		const scroller = document.querySelector('.dbb-tl-scroll');
		return scroller.scrollWidth - scroller.clientWidth;
	})()`
	for _, dock := range []struct {
		name  string
		width int
		fits  bool
	}{{"bottom", 0, true}, {"right", 440, false}, {"right", 280, false}} {
		f.showTimeline(t, dock.name, dock.width)

		at1x := eval[float64](t, f, trackWidth)
		sideways := eval[float64](t, f, overflow)
		f.zoom(t, 4)
		zoomed := eval[float64](t, f, trackWidth)

		if at1x < 419.5 {
			t.Errorf("got a bars area of %vpx at 1x in the %s dock %d, want 420 at least", at1x, dock.name, dock.width)
		}
		if (sideways <= 0) != dock.fits {
			t.Errorf("got %vpx of overflow at 1x in the %s dock %d, want it to fit: %v", sideways, dock.name, dock.width, dock.fits)
		}
		if math.Abs(zoomed-at1x*4) > 1 {
			t.Errorf("got a bars area of %vpx at 4x in the %s dock %d, want 4 times %vpx", zoomed, dock.name, dock.width, at1x)
		}
	}
}

func TestTheTimelineNameColumnStaysPutAndCoversTheBarsWhenScrolledSidewaysAt4x(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)
	f.zoom(t, 4)

	got := eval[map[string]float64](t, f, `(() => {
		const scroller = document.querySelector('.dbb-tl-scroll');
		scroller.scrollLeft = 0;
		const rows = [...document.querySelectorAll('.dbb-tl-row')];
		const lefts = (selector) => rows.map((row) => row.querySelector(selector).getBoundingClientRect().left);
		const labels = lefts('.dbb-tl-label');
		const tracks = lefts('.dbb-tl-track');
		scroller.scrollLeft = 400;
		const moved = lefts('.dbb-tl-label').map((left, index) => Math.abs(left - labels[index]));
		const shifted = lefts('.dbb-tl-track').map((left, index) => tracks[index] - left);
		const label = rows[1].querySelector('.dbb-tl-label');
		const box = label.getBoundingClientRect();
		const hit = document.elementFromPoint(box.right - 14, box.top + box.height / 2);
		return {
			moved: Math.max(...moved),
			shifted: Math.min(...shifted),
			covered: hit.closest('.dbb-tl-label') ? 1 : 0,
			opaque: getComputedStyle(label).backgroundColor.startsWith('rgb(') ? 1 : 0,
		};
	})()`)

	if got["moved"] > 0.5 {
		t.Errorf("got names moved by %vpx, want them to stay", got["moved"])
	}
	if math.Abs(got["shifted"]-400) > 1 {
		t.Errorf("got tracks moved by %vpx, want 400", got["shifted"])
	}
	if got["covered"] != 1 || got["opaque"] != 1 {
		t.Errorf("got covered %v and opaque %v, want the name column to hide the Request bar", got["covered"], got["opaque"])
	}
}

func TestZoomingKeepsTheTimeAtTheCenterAndAReRenderKeepsTheSidewaysScroll(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)
	const center = `(() => {
		const scroller = document.querySelector('.dbb-tl-scroll');
		const track = scroller.querySelector('.dbb-tl-track').getBoundingClientRect();
		const label = scroller.querySelector('.dbb-tl-label').getBoundingClientRect();
		return ((label.right + scroller.getBoundingClientRect().right) / 2 - track.left) / track.width;
	})()`
	const left = `document.querySelector('.dbb-tl-scroll').scrollLeft`

	f.zoom(t, 4)
	f.mutate(t, `document.querySelector('.dbb-tl-scroll').scrollLeft = 700`)
	before := eval[float64](t, f, center)
	f.zoom(t, 8)
	if after := eval[float64](t, f, center); math.Abs(before-after) >= 0.005 {
		t.Errorf("got the center at %v of the track after zooming, want %v", after, before)
	}

	scrolled := eval[float64](t, f, left)
	f.renderAgain(t)
	if restored := eval[float64](t, f, left); scrolled <= 700 || math.Abs(scrolled-restored) > 1 {
		t.Errorf("got a scroll of %v after a re-render, want %v", restored, scrolled)
	}
}

func TestADurationSitsRightOfItsBarFlipsLeftNearTheEndAndJoinsTheNameWithoutRoom(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)

	rows := f.durations(t)

	sides := map[string]string{}
	for _, row := range rows {
		sides[row.Name] = row.Side
		if row.Cut || row.Side == "on the bar" {
			t.Errorf("got %+v, want a whole duration off its bar", row)
		}
	}
	for name, want := range map[string]string{"boot step": "right", "last step": "left", "Request": "name"} {
		if sides[name] != want {
			t.Errorf("got the duration of %s on the %s, want %s in %+v", name, sides[name], want, rows)
		}
	}
}

func TestADurationNeverSitsOnItsBarOrUnderTheNameColumnAtAnyZoomDockOrScroll(t *testing.T) {
	f := startFixture(t)
	for _, dock := range []struct {
		name  string
		width int
	}{{"bottom", 0}, {"right", 280}} {
		f.showTimeline(t, dock.name, dock.width)
		for _, zoom := range []int{1, 4, 8, 1} {
			f.zoom(t, zoom)
			for _, left := range []int{0, 300, 900} {
				f.mutate(t, fmt.Sprintf(`document.querySelector('.dbb-tl-scroll').scrollLeft = %d`, left))
				f.settle(t)

				rows := f.durations(t)
				edges := f.edges(t)

				for _, row := range rows {
					if row.Cut || row.Side == "on the bar" {
						t.Errorf("got %+v at %dx scrolled %d in %s %d, want a whole duration off its bar", row, zoom, left, dock.name, dock.width)
					}
				}
				if edges.Wrong != 0 || edges.Under != 0 {
					t.Errorf("got %+v at %dx scrolled %d in %s %d, want no wrong or covered mark", edges, zoom, left, dock.name, dock.width)
				}
			}
		}
	}
}

func TestABarFullyOffScreenShowsItsDurationAtThatEdgeAndTheMarksFollowScrollZoomDragAndResize(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)
	if shown := f.edges(t).Shown; shown != 0 {
		t.Fatalf("got %v marks at 1x, want no bar off-screen", shown)
	}
	settled := func(step string, got edgeMarks) {
		t.Helper()
		if got.Shown == 0 || got.Wrong != 0 || got.Under != 0 {
			t.Errorf("got %+v after %s, want marks that are right and in view", got, step)
		}
	}

	f.zoom(t, 4)
	f.mutate(t, `document.querySelector('.dbb-tl-scroll').scrollLeft = 900`)
	f.settle(t)
	marks := eval[[]string](t, f, `[...document.querySelectorAll('.dbb-tl-edge:not([hidden])')].map((mark) => mark.textContent)`)
	if !slices.ContainsFunc(marks, func(mark string) bool { return strings.HasPrefix(mark, "‹ ") && strings.HasSuffix(mark, "ms") }) {
		t.Errorf("got marks %q, want one before the view", marks)
	}
	if !slices.ContainsFunc(marks, func(mark string) bool { return strings.HasSuffix(mark, "ms ›") }) {
		t.Errorf("got marks %q, want one after the view", marks)
	}
	settled("a scroll", f.edges(t))

	f.zoom(t, 8)
	settled("a zoom", f.edges(t))

	f.zoom(t, 1)
	f.mutate(t, `document.querySelector('.dbb-timeline').style.width = '600px'`)
	f.settle(t)
	settled("a resize", f.edges(t))

	f.dragNames(t, 100)
	settled("a drag", f.edges(t))

	f.mutate(t, `document.querySelector('.dbb-timeline').style.width = '500px'`)
	f.settle(t)
	settled("a second resize", f.edges(t))
}

func TestADurationIsPlacedAgainWhenTheDebugbarIsResized(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)

	f.mutate(t, `document.querySelector('.dbb-timeline').style.width = '600px'`)

	f.waitFor(t, 5*time.Second, `[...document.querySelectorAll('.dbb-tl-row[data-tip]')].every((row) => {
		const track = row.querySelector('.dbb-tl-track').getBoundingClientRect();
		const time = row.querySelector('.dbb-tl-track .dbb-tl-time')?.getBoundingClientRect();
		return !time || (time.left >= track.left - 0.5 && time.right <= track.right + 0.5);
	})`)
}

func TestTheSlowestBadgeMarksTheLongestItemOnlyAndCollapsingDoesNotMoveIt(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)
	marked := func() []string {
		var names []string
		for _, row := range f.durations(t) {
			if row.Badge {
				names = append(names, row.Name)
			}
		}

		return names
	}

	if got := marked(); !slices.Equal(got, []string{"slow work"}) {
		t.Fatalf("got the badge on %v, want slow work", got)
	}
	f.toggle(t, "slow work")
	if got := marked(); !slices.Equal(got, []string{"slow work"}) {
		t.Errorf("got the badge on %v after collapsing slow work, want it to stay", got)
	}
	f.toggle(t, "Request")
	if got := marked(); len(got) != 0 {
		t.Errorf("got the badge on %v after collapsing Request, want none", got)
	}
}

func TestACollapsedRowHidesItsDescendantsThroughAReRenderButNotInAnotherRequest(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)
	all := f.rowNames(t)
	slow := slices.Index(all, "slow work")
	if slow < 0 || !slices.Equal(all[slow+1:slow+6], []string{"prepare rows", "render rows", "format a row", "Query", "Query"}) {
		t.Fatalf("got rows %v, want five inside slow work", all)
	}
	outside := slices.Concat(all[:slow+1], all[slow+6:])

	f.toggle(t, "slow work")
	if got := f.rowNames(t); !slices.Equal(got, outside) {
		t.Fatalf("got rows %v, want %v", got, outside)
	}
	if got := eval[string](t, f, `document.activeElement.getAttribute('aria-expanded') + ' ' + document.activeElement.getAttribute('aria-label')`); got != "false Expand slow work" {
		t.Errorf("got the focused button %q, want the collapsed one", got)
	}

	f.renderAgain(t)
	if got := f.rowNames(t); !slices.Equal(got, outside) {
		t.Errorf("got rows %v after a re-render, want %v", got, outside)
	}

	f.mutate(t, `fetch('/timeline')`)
	f.waitFor(t, 5*time.Second, fmt.Sprintf(`document.querySelectorAll('.dbb-tl-row[data-tip]').length === %d`, len(all)))
	if got := f.rowNames(t); !slices.Equal(got, all) {
		t.Errorf("got rows %v for another request, want %v", got, all)
	}
}

func (f *fixture) showConcepts(t *testing.T) {
	t.Helper()
	saved := `{"view":"open","tab":"timeline","dock":"bottom","height":600}`
	f.mutate(t, fmt.Sprintf(`localStorage.setItem('laravel-debugbar', %q)`, saved))
	f.run(t, chromedp.Navigate(f.base+"/concepts"))
	f.waitFor(t, 5*time.Second, `!!document.querySelector('.dbb-tl-row .is-dot') && !!document.querySelector('[data-tab="logs"]') && !!document.querySelector('[data-tab="config"]')`)
}

func TestMailNotificationBroadcastAndCacheRowsShowTheirDriver(t *testing.T) {
	f := startFixture(t)
	f.showConcepts(t)

	rows := eval[[]string](t, f, `[...document.querySelectorAll('.dbb-tl-row[data-tip]')].map((row) => [row.querySelector('.dbb-tl-name').textContent, row.querySelector('.dbb-tl-label .dbb-tl-driver, .dbb-tl-label .dbb-tl-detail')?.textContent].join(': '))`)

	for _, want := range []string{"Mail: log", "Notification: sms · log", "Broadcast: log", "Cache: written · memory"} {
		if !slices.Contains(rows, want) {
			t.Errorf("got %v, want %s", rows, want)
		}
	}
	if !eval[bool](t, f, `!!document.querySelector('[data-tab="notification"]') && !!document.querySelector('[data-tab="broadcast"]')`) {
		t.Error("got no Notifications or Broadcasts tab")
	}
}

func TestAnItemWithoutADurationIsADotWithNoDurationTextPercentBadgeOrRepeatCount(t *testing.T) {
	f := startFixture(t)
	f.showConcepts(t)

	got := eval[struct {
		Names   []string   `json:"names"`
		Extras  int        `json:"extras"`
		Tips    [][]string `json:"tips"`
		Widths  []float64  `json:"widths"`
		Marked  []string   `json:"marked"`
		Repeats []string   `json:"repeats"`
	}](t, f, `(() => {
		const rows = [...document.querySelectorAll('.dbb-tl-row[data-tip]')];
		const dots = rows.filter((row) => row.querySelector('.is-dot'));
		const name = (row) => row.querySelector('.dbb-tl-name').textContent;
		return {
			names: dots.map(name),
			extras: dots.filter((row) => row.querySelector('.dbb-tl-time, .dbb-tl-slowest, .dbb-tl-toggle') || row.querySelector('.dbb-tl-percent').textContent).length,
			tips: dots.map((row) => [...row.querySelectorAll('.dbb-tip-source dt')].map((term) => term.textContent)),
			widths: dots.map((row) => row.querySelector('.is-dot').getBoundingClientRect().width),
			marked: rows.filter((row) => row.querySelector('.dbb-tl-slowest')).map(name),
			repeats: [...document.querySelectorAll('.dbb-tl-repeats .dbb-tl-name')].map((label) => label.textContent),
		};
	})()`)

	for _, want := range []string{"Mail", "Notification", "Broadcast"} {
		if !slices.Contains(got.Names, want) {
			t.Errorf("got dots %v, want %s among them", got.Names, want)
		}
	}
	if got.Extras != 0 {
		t.Errorf("got %d dots with a duration, percent, badge or toggle", got.Extras)
	}
	for i, tip := range got.Tips {
		if tip[0] != "Start" || slices.Contains(tip, "Duration") || got.Widths[i] != 8 {
			t.Errorf("got a dot %v wide with the tooltip %v, want 8 wide with Start and no Duration", got.Widths[i], tip)
		}
	}
	if !slices.Equal(got.Marked, []string{"checkout"}) {
		t.Errorf("got the badge on %v, want checkout", got.Marked)
	}
	if slices.Contains(got.Repeats, "Broadcast") {
		t.Errorf("got dots counted as repeated in %v", got.Repeats)
	}
}

func (f *fixture) showAI(t *testing.T, tab string) {
	t.Helper()
	f.mutate(t, fmt.Sprintf(`localStorage.setItem('laravel-debugbar', JSON.stringify({ view: 'open', tab: '%s', height: 600 }))`, tab))
	f.run(t, chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
		_, err := cdp.Call(ctx, target, cdppage.AddScriptToEvaluateOnNewDocument, cdppage.AddScriptToEvaluateOnNewDocumentParams{Source: pinnedTimes})

		return err
	}),
		chromedp.Navigate(f.base+"/ai"))
	f.waitFor(t, 5*time.Second, `!!document.querySelector('[data-tab="ai"]') && !!document.querySelector('.dbb-timeline, .dbb-ai')`)
}

func TestAIRunsFormATreeByWhoCalledWhomAndOtherWorkSitsUnderTheShortestRowAroundIt(t *testing.T) {
	f := startFixture(t)
	f.showAI(t, "timeline")

	rows := eval[[][]any](t, f, `(() => [...document.querySelectorAll('.dbb-tl-row[data-tip]')].map((row) => [
	row.querySelectorAll('.dbb-tl-guide').length,
	row.querySelector('.dbb-tl-name').textContent,
	row.querySelector('.dbb-tl-ms')?.textContent ?? '',
	[row.classList.contains('is-failed') ? 'failed' : '', row.querySelector('.dbb-tl-slowest') ? 'slowest' : ''].join(''),
]))()`)

	want := `[[0,"Request","5.00s",""],[1,"concierge","3.40s · 1.3K tok",""],[2,"scripted-1","500ms · 450 tok",""],[2,"look_up","900ms",""],[3,"helper","700ms · 45 tok",""],[4,"scripted-1","600ms · 45 tok",""],[3,"load rows","5.00ms",""],[2,"forecast","1.20s","slowest"],[2,"scripted-1","400ms · 850 tok",""],[2,"explode","100ms","failed"],[1,"Embeddings","200ms · 12 tok",""]]`
	if got, err := json.Marshal(rows); err != nil || string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if tip := eval[[]any](t, f, `(() => { const row = [...document.querySelectorAll('.dbb-tl-row.is-failed')][0]; return [row.querySelector('.dbb-tip-source').textContent.includes('closed <img src=x>'), row.querySelectorAll('img').length]; })()`); tip[0] != true || tip[1] != float64(0) {
		t.Fatalf("got %v, want the error as text in the tooltip", tip)
	}
}

func TestTheAITabSumsEachCallOnceAndListsEveryRun(t *testing.T) {
	f := startFixture(t)
	f.showAI(t, "ai")

	for script, want := range map[string]string{
		`[...document.querySelectorAll('.dbb-ai-summary > div')].map((item) => item.querySelector('dt').textContent + ' ' + item.querySelector('dd').textContent)`:         `["Duration 3.60s","Tokens 1.4K","LLM calls 3","Tool calls 3","Errors 1"]`,
		`[...document.querySelectorAll('.dbb-ai-run header .dbb-ai-name')].map((name) => name.textContent)`:                                                                `["concierge","helper","Embeddings"]`,
		`[...document.querySelectorAll('.dbb-ai-run')[1].querySelectorAll(':scope > dl div')].map((fact) => fact.textContent)`:                                             `["Input40","Output5","Called by toollook_up"]`,
		`[...document.querySelectorAll('.dbb-ai-run')[0].querySelectorAll('tbody tr')].map((row) => [...row.cells].slice(1, 5).map((cell) => cell.textContent).join('/'))`: `["400/50//","///","///","600/250/128/40","///"]`,
		`[...document.querySelectorAll('.dbb-ai-run')[0].querySelectorAll(':scope > dl div')].slice(-1).map((fact) => fact.textContent)`:                                   `["Finishstop"]`,
	} {
		if got, err := json.Marshal(eval[[]string](t, f, script)); err != nil || string(got) != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}

const contrastScript = `(() => {
	const canvas = document.createElement('canvas');
	canvas.width = canvas.height = 1;
	const paint = canvas.getContext('2d', { willReadFrequently: true });
	const rgb = (css) => {
		paint.clearRect(0, 0, 1, 1);
		paint.fillStyle = '#000';
		paint.fillStyle = css;
		paint.fillRect(0, 0, 1, 1);
		return [...paint.getImageData(0, 0, 1, 1).data].slice(0, 3);
	};
	const light = ([r, g, b]) => [r, g, b].map((value) => { const v = value / 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }).reduce((sum, v, i) => sum + v * [0.2126, 0.7152, 0.0722][i], 0);
	const ratio = (a, b) => { const [high, low] = [light(rgb(a)), light(rgb(b))].sort((x, y) => y - x); return (high + 0.05) / (low + 0.05); };
	const row = document.querySelector('.dbb-tl-row.is-selected');
	const label = row.querySelector('.dbb-tl-label');
	const bar = row.querySelector('.dbb-tl-bar');
	const plain = getComputedStyle(document.querySelector('.dbb-tl-row:not(.is-selected):not(.dbb-tl-axis) .dbb-tl-label')).backgroundColor;
	return {
		text: ratio(getComputedStyle(label.querySelector('.dbb-tl-name')).color, getComputedStyle(label).backgroundColor),
		muted: ratio(getComputedStyle(label.querySelector('.dbb-tl-icon')).color, getComputedStyle(label).backgroundColor),
		outline: ratio(getComputedStyle(bar).outlineColor, getComputedStyle(row).backgroundColor),
		tinted: getComputedStyle(label).backgroundColor !== plain ? 1 : 0,
		same: getComputedStyle(label).backgroundColor === getComputedStyle(row).backgroundColor ? 1 : 0,
		outlined: getComputedStyle(bar).outlineStyle === 'solid' ? 1 : 0,
	};
})()`

func near(got, want, within float64) bool {
	return math.Abs(got-want) <= within
}

func TestTheNameColumnDefaultsTo40PercentOfTheBarWithin160And292pxAnd400pxWithAgentRows(t *testing.T) {
	f := startFixture(t)
	const sizes = `(() => [document.querySelector('.dbb-tl-axis .dbb-tl-label').getBoundingClientRect().width, document.querySelector('.dbb-timeline').getBoundingClientRect().width])()`
	for _, dock := range []struct {
		name string
		size int
	}{{"bottom", 0}, {"right", 600}, {"right", 440}, {"right", 280}} {
		f.showTimeline(t, dock.name, dock.size)

		got := eval[[]float64](t, f, sizes)

		if want := min(max(got[1]*0.4, 160), 292); !near(got[0], want, 1) {
			t.Errorf("got a name column of %vpx in a %vpx timeline in the %s dock %d, want %v", got[0], got[1], dock.name, dock.size, want)
		}
	}

	f.showAI(t, "timeline")

	got := eval[[]float64](t, f, sizes)

	if want := min(max(got[1]*0.4, 160), 400); !near(got[0], want, 1) || got[0] <= 292 {
		t.Errorf("got %vpx with agent rows, want %v and more than 292", got[0], want)
	}
}

func TestTheNameColumnEdgeIsASeparatorThatDragsWithin160pxAndHalfTheBarAndResetsOnDoubleClick(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)
	container := eval[float64](t, f, `document.querySelector('.dbb-timeline').getBoundingClientRect().width`)
	maxWidth := math.Floor(container / 2)
	savedWidth := func() string {
		return eval[string](t, f, `String(JSON.parse(localStorage.getItem('laravel-debugbar')).timelineNames)`)
	}

	attributes := eval[[]string](t, f, `['role', 'aria-orientation', 'aria-valuemin', 'aria-valuemax', 'aria-valuenow', 'tabindex'].map((name) => document.querySelector('.dbb-tl-handle').getAttribute(name))`)

	if want := []string{"separator", "vertical", "160", fmt.Sprint(maxWidth)}; !slices.Equal(attributes[:4], want) || attributes[5] != "0" {
		t.Fatalf("got %q, want %q and a tabindex of 0", attributes, want)
	}
	if now, _ := strconv.ParseFloat(attributes[4], 64); !near(now, f.namesWidth(t), 1) {
		t.Errorf("got aria-valuenow %s, want %v", attributes[4], f.namesWidth(t))
	}

	f.dragNames(t, -100)
	dragged := f.namesWidth(t)
	if !near(dragged, 192, 2) {
		t.Errorf("got %vpx after dragging 100px left from 292px, want 192", dragged)
	}
	if saved, _ := strconv.ParseFloat(savedWidth(), 64); !near(saved, dragged, 1) {
		t.Errorf("got %v remembered, want %v", saved, dragged)
	}
	now := eval[string](t, f, `document.querySelector('.dbb-tl-handle').getAttribute('aria-valuenow')`)
	if value, _ := strconv.ParseFloat(now, 64); !near(value, dragged, 1) {
		t.Errorf("got aria-valuenow %s after a drag, want %v", now, dragged)
	}

	f.dragNames(t, -500)
	if got := f.namesWidth(t); !near(got, 160, 1) {
		t.Errorf("got %vpx after dragging far left, want 160", got)
	}
	f.dragNames(t, 2000)
	if got := f.namesWidth(t); !near(got, maxWidth, 1) {
		t.Errorf("got %vpx after dragging far right, want %v", got, maxWidth)
	}

	f.mutate(t, `document.querySelector('.dbb-tl-handle').focus()`)
	f.press(t, "Home", 36)
	if got := f.namesWidth(t); !near(got, 160, 1) {
		t.Errorf("got %vpx after Home, want 160", got)
	}
	f.press(t, "ArrowRight", 39)
	if got := f.namesWidth(t); !near(got, 176, 1) {
		t.Errorf("got %vpx after ArrowRight, want 176", got)
	}
	f.press(t, "ArrowLeft", 37)
	f.press(t, "ArrowLeft", 37)
	if got := f.namesWidth(t); !near(got, 160, 1) {
		t.Errorf("got %vpx after ArrowLeft twice, want arrow keys to stop at 160", got)
	}
	f.press(t, "End", 35)
	if got := f.namesWidth(t); !near(got, maxWidth, 1) {
		t.Errorf("got %vpx after End, want %v", got, maxWidth)
	}

	f.doubleClickHandle(t)
	if got := f.namesWidth(t); !near(got, 292, 1) {
		t.Errorf("got %vpx after a double click, want the default 292", got)
	}
	if got := savedWidth(); got != "null" {
		t.Errorf("got %s remembered after a reset, want null", got)
	}
}

func TestADraggedWidthIsRememberedAfterAReloadAndClampedAgainWhenTheBarGetsNarrower(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)
	f.dragNames(t, 100)
	dragged := f.namesWidth(t)
	if !near(dragged, 392, 2) {
		t.Fatalf("got %vpx after dragging 100px right from 292px, want 392", dragged)
	}

	f.run(t, chromedp.Reload())
	f.waitFor(t, 5*time.Second, `!!document.querySelector('.dbb-tl-axis .dbb-tl-label')`)
	f.settle(t)
	if got := f.namesWidth(t); !near(got, dragged, 1) {
		t.Errorf("got %vpx after a reload, want the dragged %v", got, dragged)
	}

	f.mutate(t, `document.querySelector('.dbb-timeline').style.width = '600px'`)
	f.settle(t)
	narrow := f.namesWidth(t)
	attributes := eval[[]string](t, f, `['aria-valuenow', 'aria-valuemax'].map((name) => document.querySelector('.dbb-tl-handle').getAttribute(name))`)

	if !near(narrow, 300, 1) {
		t.Errorf("got %vpx in a 600px timeline, want half of it", narrow)
	}
	if !slices.Equal(attributes, []string{"300", "300"}) {
		t.Errorf("got %q, want the value and the maximum both at 300", attributes)
	}
}

func TestANarrowNameColumnCutsNamesWithAnEllipsisAndNeverReachesTheBars(t *testing.T) {
	f := startFixture(t)
	f.showTimelineWith(t, "bottom", 0, map[string]any{"timelineNames": 160}, "window.__extras = true")

	got := eval[map[string]float64](t, f, `(() => {
		const rows = [...document.querySelectorAll('.dbb-tl-row')];
		const cut = (selector) => [...document.querySelectorAll(selector)].filter((node) => node.scrollWidth > node.clientWidth);
		return {
			reaching: rows.filter((row) => row.querySelector('.dbb-tl-label').getBoundingClientRect().right > row.querySelector('.dbb-tl-track').getBoundingClientRect().left + 0.5).length,
			open: rows.filter((row) => getComputedStyle(row.querySelector('.dbb-tl-label')).overflow !== 'hidden').length,
			details: cut('.dbb-tl-detail').length,
			ellipsis: cut('.dbb-tl-detail').filter((node) => getComputedStyle(node).textOverflow === 'ellipsis').length,
			names: [...document.querySelectorAll('.dbb-tl-name')].filter((node) => getComputedStyle(node).textOverflow !== 'ellipsis').length,
		};
	})()`)

	if got["reaching"] != 0 || got["open"] != 0 || got["names"] != 0 {
		t.Errorf("got %v, want a name column that stays closed, short of the bars, with every name ellipsized", got)
	}
	if got["details"] == 0 || got["details"] != got["ellipsis"] {
		t.Errorf("got %v, want cut details to end with an ellipsis", got)
	}
}

func TestARowWithTimedChildrenShowsSelfTimeAfterItsDurationUnlessItRoundsToZero(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)

	selves := eval[[][]string](t, f, `[...document.querySelectorAll('.dbb-tl-row[data-tip]')].map((row) => [row.querySelector('.dbb-tl-name').textContent, row.querySelector('.dbb-tl-self')?.textContent ?? '']).filter(([, text]) => text)`)
	ordered := eval[bool](t, f, `(() => {
		const time = document.querySelector('.dbb-tl-row[data-tip] .dbb-tl-self').parentElement;
		return time.firstElementChild.classList.contains('dbb-tl-ms') && time.children[1].classList.contains('dbb-tl-self') &&
			getComputedStyle(time.children[1]).color !== getComputedStyle(time.firstElementChild).color;
	})()`)
	tips := eval[[][]any](t, f, `[...document.querySelectorAll('.dbb-tl-row[data-tip]')].map((row) => [row.querySelector('.dbb-tl-name').textContent, [...row.querySelectorAll('.dbb-tip-source dt')].some((term) => term.textContent === 'Self time')]).filter(([name]) => ['Request', 'Handler', 'boot step'].includes(name))`)

	want := [][]string{{"Handler", "self 30ms"}, {"slow work", "self 84ms"}, {"render rows", "self 15ms"}, {"notify", "self 19ms"}}
	if !slices.EqualFunc(selves, want, slices.Equal) {
		t.Errorf("got %q, want %q", selves, want)
	}
	if !ordered {
		t.Error("got a self time that is not after the duration in a lighter color")
	}
	wantTips := [][]any{{"Request", false}, {"Handler", true}, {"boot step", false}}
	if fmt.Sprint(tips) != fmt.Sprint(wantTips) {
		t.Errorf("got %v, want %v", tips, wantTips)
	}
}

func TestTheRequestRowHasAMethodChipAStatusChipBoldRequestAndTheRoute(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)

	got := eval[struct {
		Chips  []string `json:"chips"`
		Name   string   `json:"name"`
		Bold   float64  `json:"bold"`
		Detail string   `json:"detail"`
	}](t, f, `(() => {
		const label = document.querySelector('.dbb-tl-row[data-tip] .dbb-tl-label');
		return {
			chips: [...label.querySelectorAll('.dbb-tl-chip, .dbb-status')].map((chip) => chip.textContent),
			name: label.querySelector('.dbb-tl-name').textContent,
			bold: Number(getComputedStyle(label.querySelector('.dbb-tl-name')).fontWeight),
			detail: label.querySelector('.dbb-tl-detail').textContent,
		};
	})()`)

	if !slices.Equal(got.Chips, []string{"GET", "200"}) || got.Name != "Request" || got.Bold < 600 || got.Detail != "/timeline" {
		t.Errorf("got %+v, want the chips GET and 200, a bold Request and the route /timeline", got)
	}
}

func TestAJobRecordShowsItsKindAndNameWithNoEmptyChips(t *testing.T) {
	f := startFixture(t)
	f.showTimelineWith(t, "bottom", 0, nil, "window.__asJob = true")

	got := eval[struct {
		Chips  int    `json:"chips"`
		Name   string `json:"name"`
		Detail string `json:"detail"`
	}](t, f, `(() => {
		const label = document.querySelector('.dbb-tl-row[data-tip] .dbb-tl-label');
		return {
			chips: label.querySelectorAll('.dbb-tl-chip, .dbb-status').length,
			name: label.querySelector('.dbb-tl-name').textContent,
			detail: label.querySelector('.dbb-tl-detail').textContent,
		};
	})()`)

	if got.Chips != 0 || got.Name != "Job" || got.Detail != `App\Jobs\Ship` {
		t.Errorf("got %+v, want no chips, the name Job and the detail App\\Jobs\\Ship", got)
	}
}

func TestRowsGiveTheirTypeInBoldFirstAndTheDetailMutedAfterIt(t *testing.T) {
	f := startFixture(t)
	f.showTimelineWith(t, "bottom", 0, nil, "window.__extras = true")

	rows := eval[[][]string](t, f, `[...document.querySelectorAll('.dbb-tl-row[data-tip]')].map((row) => [row.querySelector('.dbb-tl-name').textContent, row.querySelector('.dbb-tl-label .dbb-tl-detail')?.textContent ?? ''])`)
	style := eval[struct {
		Bold   float64 `json:"bold"`
		Normal float64 `json:"normal"`
		Mono   bool    `json:"mono"`
		Muted  bool    `json:"muted"`
	}](t, f, `(() => {
		const row = [...document.querySelectorAll('.dbb-tl-row[data-tip]')].find((row) => row.querySelector('.dbb-tl-name').textContent === 'Query');
		const name = getComputedStyle(row.querySelector('.dbb-tl-name'));
		const detail = getComputedStyle(row.querySelector('.dbb-tl-detail'));
		return { bold: Number(name.fontWeight), normal: Number(detail.fontWeight), mono: /mono/i.test(detail.fontFamily), muted: name.color !== detail.color };
	})()`)

	for _, want := range [][]string{
		{"Query", "select 1"},
		{"Query", "pragma user_version"},
		{"HTTP", "GET https://api.example.com/users 200"},
		{"View", "welcome"},
		{"View", "footer"},
		{"Cache", "key written · memory"},
		{"Handler", "app.timeline"},
		{"Middleware", "before"},
		{"Middleware", "after"},
	} {
		if !slices.ContainsFunc(rows, func(row []string) bool { return slices.Equal(row, want) }) {
			t.Errorf("got %q, want %q", rows, want)
		}
	}
	if style.Bold < 600 || style.Normal >= 600 || !style.Mono || !style.Muted {
		t.Errorf("got %+v, want a bold type, a normal monospace detail and two colors", style)
	}
}

func TestTheRepeatedItemsSummaryGroupsByTheFullDetailAndNotByTypeOrPhase(t *testing.T) {
	f := startFixture(t)
	f.showTimelineWith(t, "bottom", 0, nil, "window.__extras = true; window.__repeatedPhases = true")

	repeats := eval[[]string](t, f, `[...document.querySelectorAll('.dbb-tl-repeats .dbb-tl-name')].map((name) => name.textContent)`)

	if !slices.Equal(repeats, []string{"Query select 1"}) {
		t.Errorf("got %q, want only Query select 1", repeats)
	}
}

func TestTheHeaderSaysSpanAndCountsEveryRowEvenWhenARowIsCollapsed(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)
	const header = `[...document.querySelector('.dbb-tl-axis .dbb-tl-label').children].map((part) => part.textContent)`
	want := []string{"Span", "15 rows"}

	if got := eval[[]string](t, f, header); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	f.toggle(t, "slow work")
	if got := len(f.rowNames(t)); got != 10 {
		t.Errorf("got %d rows after collapsing slow work, want 10", got)
	}
	if got := eval[[]string](t, f, header); !slices.Equal(got, want) {
		t.Errorf("got %q after collapsing, want %q", got, want)
	}
	if !eval[bool](t, f, `(() => {
		const label = document.querySelector('.dbb-tl-axis .dbb-tl-label');
		return label.children[0].getBoundingClientRect().left < label.children[1].getBoundingClientRect().left;
	})()`) {
		t.Error("got Span right of the row count, want it on the left")
	}
}

func TestAClickSelectsOneRowAndASecondClickEscapeOrANewRecordClearsIt(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)
	if got := f.selected(t); len(got) != 0 {
		t.Fatalf("got %q selected at the start, want none", got)
	}

	f.clickRow(t, "boot step")
	if got := f.selected(t); !slices.Equal(got, []string{"boot step"}) {
		t.Fatalf("got %q after a click, want boot step", got)
	}
	f.clickRow(t, "notify")
	if got := f.selected(t); !slices.Equal(got, []string{"notify"}) {
		t.Errorf("got %q after a click on another row, want only notify", got)
	}
	f.clickRow(t, "notify")
	if got := f.selected(t); len(got) != 0 {
		t.Errorf("got %q after a second click, want none", got)
	}

	f.clickRow(t, "boot step")
	f.press(t, "Escape", 27)
	if got := f.selected(t); len(got) != 0 {
		t.Errorf("got %q after Escape, want none", got)
	}

	f.toggle(t, "slow work")
	if got := f.selected(t); len(got) != 0 {
		t.Errorf("got %q after a collapse toggle, want none", got)
	}

	key := f.rowKey(t, "last step")
	f.mutate(t, fmt.Sprintf(`document.querySelector('[data-focus-key="%s"]').focus()`, key))
	f.press(t, "Enter", 13)
	if got := f.selected(t); !slices.Equal(got, []string{"last step"}) {
		t.Fatalf("got %q after Enter, want last step", got)
	}

	f.renderAgain(t)
	if got := f.selected(t); !slices.Equal(got, []string{"last step"}) {
		t.Errorf("got %q after a re-render, want last step", got)
	}
	f.zoom(t, 2)
	if got := f.selected(t); !slices.Equal(got, []string{"last step"}) {
		t.Errorf("got %q after a zoom, want last step", got)
	}

	f.mutate(t, `fetch('/timeline')`)
	f.waitFor(t, 5*time.Second, `document.querySelectorAll('.dbb-tl-row[data-tip]').length > 0 && !document.querySelector('.dbb-tl-row.is-selected')`)
	if got := f.selected(t); len(got) != 0 {
		t.Errorf("got %q after another record, want none", got)
	}
}

func TestASelectedRowIsTintedAcrossItsNameAndItsBarIsOutlinedInBothThemes(t *testing.T) {
	f := startFixture(t)
	for _, theme := range []string{"light", "dark"} {
		f.showTimelineWith(t, "bottom", 0, map[string]any{"theme": theme}, "")
		f.clickRow(t, "boot step")

		got := eval[map[string]float64](t, f, contrastScript)

		if got["tinted"] != 1 || got["same"] != 1 || got["outlined"] != 1 {
			t.Errorf("got %v in %s, want a tinted name column that stops there and an outlined bar", got, theme)
		}
		if got["text"] < 7 || got["muted"] < 3 || got["outline"] < 3 {
			t.Errorf("got contrasts %v in %s, want 7 for text and 3 for icon and outline", got, theme)
		}
	}
}

func TestTimeMarksAre1_2Or5TimesAPowerOfTen80pxApartWithGridLinesOnThem(t *testing.T) {
	f := startFixture(t)
	for _, dock := range []struct {
		name  string
		width int
	}{{"bottom", 0}, {"right", 440}} {
		f.showTimeline(t, dock.name, dock.width)
		for _, zoom := range []int{1, 2, 4, 8} {
			f.zoom(t, zoom)
			at := fmt.Sprintf("at %dx in the %s dock %d", zoom, dock.name, dock.width)

			got := eval[struct {
				Values      []float64 `json:"values"`
				Gaps        []float64 `json:"gaps"`
				Overlapping int       `json:"overlapping"`
				Cut         int       `json:"cut"`
				Grid        float64   `json:"grid"`
				Origin      string    `json:"origin"`
			}](t, f, `(() => {
				const track = document.querySelector('.dbb-tl-axis .dbb-tl-track');
				const box = track.getBoundingClientRect();
				const marks = [...track.children].map((mark) => ({ text: mark.textContent, left: parseFloat(mark.style.left) / 100 * box.width, rect: mark.getBoundingClientRect() }));
				const value = (text) => parseFloat(text) * (text.endsWith('ms') ? 1 : 1000);
				const line = getComputedStyle(document.querySelector('.dbb-tl-row:not(.dbb-tl-axis) .dbb-tl-track'));
				return {
					values: marks.map((mark) => value(mark.text)),
					gaps: marks.slice(1).map((mark, index) => mark.left - marks[index].left),
					overlapping: marks.slice(1).filter((mark, index) => mark.rect.left < marks[index].rect.right).length,
					cut: marks.filter((mark) => mark.rect.left < box.left - 0.5 || mark.rect.right > box.right + 0.5).length,
					grid: parseFloat(line.backgroundSize) / 100 * box.width,
					origin: line.backgroundPosition,
				};
			})()`)

			if len(got.Values) < 2 || got.Values[0] != 0 {
				t.Fatalf("got marks %v %s, want at least two starting at 0", got.Values, at)
			}
			step := got.Values[1] - got.Values[0]
			mantissa := step / math.Pow(10, math.Floor(math.Log10(step)))
			if !slices.ContainsFunc([]float64{1, 2, 5, 10}, func(want float64) bool { return near(mantissa, want, 1e-6) }) {
				t.Errorf("got marks %v %s, want a step of 1, 2 or 5 times a power of ten", got.Values, at)
			}
			for i := 1; i < len(got.Values); i++ {
				if !near(got.Values[i]-got.Values[i-1], step, 1e-6) {
					t.Errorf("got marks %v %s, want an even step", got.Values, at)
				}
			}
			for _, gap := range got.Gaps {
				if gap < 79.5 {
					t.Errorf("got marks %vpx apart %s, want 80 at least", gap, at)
				}
				if !near(gap, got.Grid, 0.5) {
					t.Errorf("got grid lines %vpx apart and marks %vpx apart %s, want them on the marks", got.Grid, gap, at)
				}
			}
			if got.Overlapping != 0 || got.Cut != 0 {
				t.Errorf("got %d overlapping and %d cut labels %s, want none", got.Overlapping, got.Cut, at)
			}
			if !strings.HasPrefix(got.Origin, "0%") && !strings.HasPrefix(got.Origin, "0px") {
				t.Errorf("got a grid origin of %q %s, want 0", got.Origin, at)
			}
		}
	}
}

func TestMiddlewareAndHandlerRowsNestTheWorkTheyContainAndNeverGetSlowestOrARepeatLine(t *testing.T) {
	f := startFixture(t)
	f.showTimelineWith(t, "bottom", 0, nil, "window.__repeatedPhases = true")

	rows := eval[[][]any](t, f, `[...document.querySelectorAll('.dbb-tl-row[data-tip]')].map((row) => [row.querySelectorAll('.dbb-tl-guide').length, row.querySelector('.dbb-tl-name').textContent, row.querySelector('.dbb-tl-label .dbb-tl-detail')?.textContent ?? '', row.querySelector('.dbb-tl-icon').className])`)
	badges := eval[[]string](t, f, `[...document.querySelectorAll('.dbb-tl-row:has(.dbb-tl-slowest) .dbb-tl-name')].map((name) => name.textContent)`)
	repeats := eval[[]string](t, f, `[...document.querySelectorAll('.dbb-tl-repeats .dbb-tl-name')].map((name) => name.textContent)`)
	legend := eval[[]string](t, f, `[...document.querySelectorAll('.dbb-tl-legend span')].map((item) => item.textContent)`)
	find := func(name string) [][]any {
		return slices.DeleteFunc(slices.Clone(rows), func(row []any) bool { return row[1] != name })
	}

	middleware := find("Middleware")
	if len(middleware) != 2 {
		t.Fatalf("got %d Middleware rows, want 2", len(middleware))
	}
	for _, row := range middleware {
		if row[0] != 1.0 || row[2] != "before" || !strings.Contains(row[3].(string), "is-middleware") {
			t.Errorf("got %v, want a Middleware row one level deep, detailed before, with the middleware icon", row)
		}
	}
	handler := find("Handler")[0]
	if handler[0] != 1.0 || handler[2] != "app.timeline" || !strings.Contains(handler[3].(string), "is-handler") {
		t.Errorf("got %v, want a Handler row one level deep for app.timeline with the handler icon", handler)
	}
	for name, depth := range map[string]float64{"boot step": 2, "slow work": 2, "prepare rows": 3} {
		if got := find(name)[0][0]; got != depth {
			t.Errorf("got %s %v levels deep, want %v", name, got, depth)
		}
	}
	if !slices.Equal(badges, []string{"slow work"}) {
		t.Errorf("got the slowest badge on %q, want slow work", badges)
	}
	if !slices.Equal(repeats, []string{"Query select 1"}) {
		t.Errorf("got repeats %q, want only Query select 1", repeats)
	}
	if !slices.Contains(legend, "Middleware") || !slices.Contains(legend, "Handler") {
		t.Errorf("got a legend of %q, want Middleware and Handler in it", legend)
	}
}

func TestTheHandlerTooltipListsTheMiddlewareInsideItEscapedAndAnOldRecordStillRenders(t *testing.T) {
	f := startFixture(t)
	f.showTimeline(t, "bottom", 0)

	tip := eval[struct {
		Includes string `json:"includes"`
		Injected int    `json:"injected"`
		Others   int    `json:"others"`
	}](t, f, `(() => {
		const row = [...document.querySelectorAll('.dbb-tl-row[data-tip]')].find((row) => row.querySelector('.dbb-tl-name').textContent === 'Handler');
		const source = row.querySelector('.dbb-tip-source');
		const terms = [...source.querySelectorAll('dt')].map((term) => term.textContent);
		return {
			includes: source.querySelectorAll('dd')[terms.indexOf('Includes middleware')]?.textContent,
			injected: source.querySelectorAll('throttle').length,
			others: [...document.querySelectorAll('.dbb-tl-row[data-tip]')].filter((other) => other !== row).filter((other) => other.querySelector('.dbb-tip-source').textContent.includes('Includes middleware')).length,
		};
	})()`)

	if tip.Includes != "app.Audit, app.<Throttle>" || tip.Injected != 0 || tip.Others != 0 {
		t.Errorf("got %+v, want the escaped list app.Audit, app.<Throttle> on the handler only", tip)
	}

	f.showTimelineWith(t, "bottom", 0, nil, "window.__noPhases = true")
	names := f.rowNames(t)

	if names[0] != "Request" || slices.Contains(names, "Handler") || slices.Contains(names, "Middleware") || !slices.Contains(names, "boot step") {
		t.Errorf("got rows %q, want an old record to render with no phases", names)
	}
}

func TestADurationInTheNameColumnIsWholeOrAbsentAndNeverClippedOrOverOtherText(t *testing.T) {
	f := startFixture(t)
	for _, size := range []struct {
		dock  string
		width int
		names int
	}{{"bottom", 0, 160}, {"right", 280, 160}, {"right", 420, 160}, {"bottom", 0, 220}} {
		f.showTimelineWith(t, size.dock, size.width, map[string]any{"timelineNames": size.names}, "window.__extras = true")
		f.zoom(t, 1)
		at := fmt.Sprintf("in the %s dock %d with a %dpx column", size.dock, size.width, size.names)

		got := eval[struct {
			Clipped     []string `json:"clipped"`
			Half        int      `json:"half"`
			Overlapping int      `json:"overlapping"`
			Request     struct {
				Shown bool   `json:"shown"`
				Text  string `json:"text"`
				Name  int    `json:"name"`
			} `json:"request"`
		}](t, f, `(() => {
			const inside = (inner, outer) => inner.left >= outer.left - 0.5 && inner.right <= outer.right + 0.5;
			const apart = (a, b) => a.right <= b.left + 0.5 || b.right <= a.left + 0.5;
			const rows = [...document.querySelectorAll('.dbb-tl-row[data-tip]')].filter((row) => row.querySelector('.dbb-tl-label .dbb-tl-time'));
			const shown = (node) => node && getComputedStyle(node).display !== 'none';
			return {
				clipped: rows.filter((row) => { const label = row.querySelector('.dbb-tl-label'); const time = row.querySelector('.dbb-tl-time');
					return shown(time) && !inside(time.getBoundingClientRect(), label.getBoundingClientRect()); }).map((row) => row.querySelector('.dbb-tl-name').textContent),
				half: rows.filter((row) => { const ms = row.querySelector('.dbb-tl-ms');
					return shown(row.querySelector('.dbb-tl-time')) && ms.scrollWidth > ms.clientWidth; }).length,
				overlapping: rows.filter((row) => { const time = row.querySelector('.dbb-tl-time');
					return shown(time) && [...row.querySelectorAll('.dbb-tl-label > :is(.dbb-tl-name, .dbb-tl-detail, .dbb-tl-driver, .dbb-tl-chip, .dbb-status)')]
						.filter(shown).some((part) => !apart(part.getBoundingClientRect(), time.getBoundingClientRect())); }).length,
				request: (() => { const row = document.querySelector('.dbb-tl-row[data-tip]'); const time = row.querySelector('.dbb-tl-time');
					return { shown: shown(time), text: time.querySelector('.dbb-tl-ms').textContent, name: row.querySelector('.dbb-tl-name').textContent.length }; })(),
			};
		})()`)

		if len(got.Clipped) != 0 || got.Half != 0 || got.Overlapping != 0 {
			t.Errorf("got %+v %s, want every duration whole and apart from other text", got, at)
		}
		if !got.Request.Shown || got.Request.Text != "200ms" || got.Request.Name < 4 {
			t.Errorf("got %+v %s, want the Request duration 200ms shown beside its name", got.Request, at)
		}
	}
}

func TestALongDetailIsCutBeforeItsTypeLabelAtAnyColumnWidthAndDepth(t *testing.T) {
	f := startFixture(t)
	for _, names := range []int{292, 160} {
		f.showTimelineWith(t, "bottom", 0, map[string]any{"timelineNames": names}, "window.__longSql = true")

		got := eval[struct {
			Rows       int   `json:"rows"`
			Depths     []int `json:"depths"`
			LabelsCut  int   `json:"labelsCut"`
			DetailsCut int   `json:"detailsCut"`
		}](t, f, `(() => {
			const rows = [...document.querySelectorAll('.dbb-tl-row[data-tip]')].filter((row) => row.querySelector('.dbb-tl-name').textContent === 'Query');
			const cut = (node) => node.scrollWidth > node.clientWidth;
			const short = (node) => { const range = document.createRange(); range.selectNodeContents(node); return range.getBoundingClientRect().width > node.getBoundingClientRect().width + 0.01; };
			return {
				rows: rows.length,
				depths: rows.map((row) => row.querySelectorAll('.dbb-tl-guide').length),
				labelsCut: rows.filter((row) => cut(row.querySelector('.dbb-tl-name')) || short(row.querySelector('.dbb-tl-name'))).length,
				detailsCut: rows.filter((row) => cut(row.querySelector('.dbb-tl-detail'))).length,
			};
		})()`)

		if got.Rows != 3 || !slices.ContainsFunc(got.Depths, func(depth int) bool { return depth >= 3 }) {
			t.Fatalf("got %+v with a %dpx column, want 3 Query rows and one at depth 3", got, names)
		}
		if got.LabelsCut != 0 {
			t.Errorf("got %d Query labels cut with a %dpx column, want none", got.LabelsCut, names)
		}
		if got.DetailsCut != 3 {
			t.Errorf("got %d details cut with a %dpx column, want all 3 to take the ellipsis", got.DetailsCut, names)
		}
	}
}

func TestARowWithALongLabelAndALongDetailStaysInsideA160pxColumnAndKeepsSomeLabel(t *testing.T) {
	f := startFixture(t)
	f.showTimelineWith(t, "bottom", 0, map[string]any{"timelineNames": 160}, "window.__longAi = true; window.__longSql = true")

	got := eval[struct {
		Long      int      `json:"long"`
		Spilling  []string `json:"spilling"`
		Shortened int      `json:"shortened"`
		Kept      float64  `json:"kept"`
		Ellipsis  int      `json:"ellipsis"`
	}](t, f, `(() => {
		const rows = [...document.querySelectorAll('.dbb-tl-row[data-tip]')];
		const label = (row) => row.querySelector('.dbb-tl-label');
		const spill = (row) => [...label(row).children].filter((part) => getComputedStyle(part).display !== 'none' && part.getBoundingClientRect().right > label(row).getBoundingClientRect().right + 0.5);
		const long = rows.filter((row) => row.querySelector('.dbb-tl-name').textContent.length > 20);
		return {
			long: long.length,
			spilling: rows.filter((row) => spill(row).length).map((row) => row.querySelector('.dbb-tl-name').textContent),
			shortened: long.filter((row) => row.querySelector('.dbb-tl-name').scrollWidth > row.querySelector('.dbb-tl-name').clientWidth).length,
			kept: Math.min(...long.map((row) => row.querySelector('.dbb-tl-name').getBoundingClientRect().width)),
			ellipsis: long.filter((row) => getComputedStyle(row.querySelector('.dbb-tl-name')).textOverflow === 'ellipsis').length,
		};
	})()`)

	if got.Long != 2 {
		t.Fatalf("got %+v, want 2 rows with a long label", got)
	}
	if len(got.Spilling) != 0 {
		t.Errorf("got content leaving the 160px column in %q", got.Spilling)
	}
	if got.Shortened != 2 || got.Ellipsis != 2 {
		t.Errorf("got %d shortened and %d with an ellipsis, want both long labels", got.Shortened, got.Ellipsis)
	}
	if got.Kept < 20 {
		t.Errorf("got a label of %vpx, want it to keep 20 at least", got.Kept)
	}
}

func TestASubViewWithThePageViewsNameStillShowsThePageViewsParamsAndData(t *testing.T) {
	f := startFixture(t)
	f.mutate(t, `localStorage.setItem('laravel-debugbar', '{"view":"open","tab":"views","dock":"bottom","height":600}')`)
	f.run(t, chromedp.Navigate(f.base+"/subview"))
	f.waitFor(t, 5*time.Second, `!!document.querySelector('.dbb-table .dbb-pill')`)

	got := eval[struct {
		Rows  int      `json:"rows"`
		Pills []string `json:"pills"`
		Data  bool     `json:"data"`
	}](t, f, `({
		rows: document.querySelectorAll('.dbb-table tr').length,
		pills: [...document.querySelectorAll('.dbb-table tr:first-child .dbb-pill')].map((pill) => pill.textContent.trim()),
		data: !!document.querySelector('.dbb-table .dbb-json'),
	})`)

	if got.Rows != 1 || !slices.Equal(got.Pills, []string{"×2", "2 params"}) || !got.Data {
		t.Fatalf("got %+v, want one fixture row rendered twice with the page view's 2 params and its data", got)
	}
}
