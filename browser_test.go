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
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chromedp/cdproto/cdp"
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
		'format a row': [41, 10], 'notify': [160, 20], 'last step': [190, 10],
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
		for (const entry of record.activity) entry.at_ms = 199;
		for (const measure of record.measures) [measure.start_ms, measure.duration_ms] = times[measure.label];
		record.queries.forEach((query, index) => ([query.start_ms, query.duration_ms] = queries[index]));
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
	if err := chromedp.Do(browser); err != nil {
		t.Fatal(err)
	}
	ctx, cancelTimeout := context.WithTimeout(browser, 40*time.Second)
	t.Cleanup(cancelTimeout)

	if err := chromedp.Do(ctx,
		chromedp.Navigate(server.URL+"/fixture"),
		chromedp.WaitVisible(chromedp.CSS(`[data-action="annotate"]`))); err != nil {
		t.Fatal(err)
	}

	return &fixture{base: server.URL, ctx: ctx}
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
	ctx, cancel := context.WithTimeout(f.ctx, within)
	defer cancel()
	_, err := chromedp.Run(ctx, chromedp.Poll[chromedp.Void](script, chromedp.WithPollingInterval(50*time.Millisecond), chromedp.WithPollingTimeout(within)))
	if err != nil {
		t.Fatalf("the page never satisfied %s: %v", script, err)
	}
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
	saved := fmt.Sprintf(`{"view":"open","tab":"timeline","dock":%q,"width":%d,"height":600}`, dock, width)
	f.mutate(t, fmt.Sprintf(`localStorage.setItem('laravel-debugbar', %q)`, saved))
	f.run(t,
		chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
			_, err := cdp.Call(ctx, target, cdppage.AddScriptToEvaluateOnNewDocument, cdppage.AddScriptToEvaluateOnNewDocumentParams{Source: pinnedTimes})

			return err
		}),
		chromedp.Navigate(f.base+"/timeline"))
	f.waitFor(t, 5*time.Second, `!!document.querySelector('.dbb-tl-label') && getComputedStyle(document.querySelector('.dbb-tl-label')).position === 'sticky' && !!document.querySelector('[data-tab="logs"]') && !!document.querySelector('[data-tab="config"]')`)
	f.mutate(t, `window.__settled = false, requestAnimationFrame(() => requestAnimationFrame(() => window.__settled = true))`)
	f.waitFor(t, 5*time.Second, `window.__settled`)
}

func (f *fixture) zoom(t *testing.T, level int) {
	t.Helper()
	f.run(t, chromedp.Click(chromedp.CSS(fmt.Sprintf(`[data-zoom="%d"]`, level))))
	f.waitFor(t, 5*time.Second, fmt.Sprintf(`document.querySelector('[data-zoom="%d"]').getAttribute('aria-pressed') === 'true'`, level))
}

func (f *fixture) renderAgain(t *testing.T) {
	t.Helper()
	f.run(t, chromedp.Click(chromedp.CSS(`[data-action="settings"]`)))
	f.waitFor(t, 5*time.Second, `!document.querySelector('.dbb-timeline')`)
	f.run(t, chromedp.Click(chromedp.CSS(`[data-action="settings"]`)))
	f.waitFor(t, 5*time.Second, `!!document.querySelector('.dbb-timeline')`)
}

func (f *fixture) rowNames(t *testing.T) []string {
	t.Helper()

	return eval[[]string](t, f, `[...document.querySelectorAll('.dbb-tl-row[data-tip] .dbb-tl-name')].map((name) => name.textContent)`)
}

func (f *fixture) toggle(t *testing.T, name string) {
	t.Helper()
	key := eval[string](t, f, fmt.Sprintf(`[...document.querySelectorAll('.dbb-tl-toggle')].find((button) => button.closest('.dbb-tl-row').querySelector('.dbb-tl-name').textContent === %q).dataset.focusKey`, name))
	f.run(t, chromedp.Click(chromedp.CSS(fmt.Sprintf(`[data-focus-key="%s"]`, key))))
}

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
		return {
			name: row.querySelector('.dbb-tl-name').textContent,
			side: time.parentElement.classList.contains('dbb-tl-label') ? 'name' : text.left >= bar.right ? 'right' : text.right <= bar.left ? 'left' : 'on the bar',
			cut: text.left < holder.left - 0.5 || text.right > holder.right + 0.5,
			badge: !!time.querySelector('.dbb-tl-slowest'),
		};
	})`)
}

func (f *fixture) annotate(t *testing.T, selector, note string) {
	t.Helper()
	f.run(t,
		chromedp.Click(chromedp.CSS(`[data-action="annotate"]`)),
		chromedp.Click(chromedp.CSS(selector)),
		chromedp.WaitVisible(chromedp.CSS(`.dbb-popup-note`)),
		chromedp.SendKeys(chromedp.CSS(`.dbb-popup-note`), note),
		chromedp.Click(chromedp.CSS(`[data-popup="save"]`)))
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

	f.run(t,
		chromedp.Click(chromedp.CSS(`[data-action="annotate"]`)),
		chromedp.Click(chromedp.CSS(`#counter`)),
		chromedp.WaitVisible(chromedp.CSS(`.dbb-popup-note`)))
	counter := eval[string](t, f, `document.getElementById('counter').textContent`)
	if counter != "0" {
		t.Fatalf("got counter %q after a pick, want 0", counter)
	}
	if clicks := eval[float64](t, f, `window.__windowClicks`); clicks != 1 {
		t.Fatalf("got %v clicks on a window listener the page added later, want only the click on the Annotate button", clicks)
	}

	f.run(t,
		chromedp.Click(chromedp.CSS(`[data-popup="cancel"]`)),
		chromedp.Click(chromedp.CSS(`[data-action="annotate"]`)))
	if !eval[bool](t, f, `document.documentElement.classList.contains('dbb-picking')`) {
		t.Fatal("pick mode did not start")
	}
	f.run(t, chromedp.KeyEvent("\x1b"))
	f.waitFor(t, 3*time.Second, `!document.documentElement.classList.contains('dbb-picking')`)

	f.run(t, chromedp.Click(chromedp.CSS(`#counter`)))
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
	f.run(t, chromedp.Click(chromedp.CSS(`[data-tab="annotations"]`)))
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

func TestInTheSideDockATimelineLabelSitsAboveItsTrackAndTheTimelineDoesNotScrollSideways(t *testing.T) {
	f := startFixture(t)
	for _, width := range []int{440, 280} {
		f.showBar(t, "timeline", "right", width, ".dbb-tl-row .dbb-tl-bar")

		got := eval[map[string]any](t, f, `(() => {
			const body = document.querySelector('.dbb-body');
			const rows = [...document.querySelectorAll('.dbb-tl-row:not(.dbb-tl-axis)')];
			return {
				dock: document.getElementById('laravel-debugbar').getBoundingClientRect().width,
				scrolls: body.scrollWidth > body.clientWidth,
				overlapping: rows.filter((row) => {
					const label = row.querySelector('.dbb-tl-label').getBoundingClientRect();
					const track = row.querySelector('.dbb-tl-track').getBoundingClientRect();
					return label.bottom > track.top + 0.5;
				}).length,
				rows: rows.length,
			};
		})()`)

		if math.Abs(got["dock"].(float64)-float64(width)) > 1 || got["rows"].(float64) < 3 {
			t.Fatalf("got a dock %v wide with %v rows, want %d wide with timeline rows", got["dock"], got["rows"], width)
		}
		if got["overlapping"] != float64(0) {
			t.Errorf("got %v labels overlapping their track at %dpx, want none", got["overlapping"], width)
		}
		if got["scrolls"] != false {
			t.Errorf("got a timeline that scrolls sideways at %dpx", width)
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
	f.run(t,
		chromedp.Navigate(f.base+"/boom"),
		chromedp.WaitVisible(chromedp.CSS(`.laravel-error`)),
		chromedp.WaitVisible(chromedp.CSS(`#laravel-debugbar [data-tab="exceptions"]`)))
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

	f.run(t, chromedp.Click(chromedp.CSS(`#laravel-debugbar [data-tab="exceptions"]`)))
	f.waitFor(t, 5*time.Second, `document.getElementById('laravel-debugbar').classList.contains('is-open') && !!document.querySelector('.dbb-exception')`)
	if covered := eval[float64](t, f, hiddenBelowTheBar); covered > 0.5 {
		t.Errorf("got the end of the error page %.1fpx under the open panel, want it scrolled above", covered)
	}
}

func TestAnnotationMarkersShowAboveTheErrorPageAndStayUnderTheDebugbar(t *testing.T) {
	f := startFixture(t)
	f.run(t,
		chromedp.Navigate(f.base+"/boom"),
		chromedp.WaitVisible(chromedp.CSS(`.laravel-error`)),
		chromedp.WaitVisible(chromedp.CSS(`#laravel-debugbar [data-action="annotate"]`)))
	if !f.isOnTopOf(t, `#laravel-debugbar [data-action="annotate"]`, "#laravel-debugbar") {
		t.Fatal("got the error overlay on top of the Annotate button, want the debugbar on top")
	}
	f.annotate(t, ".laravel-error h1", "Name the exception")

	if !f.isOnTopOf(t, ".dbb-pin", "#dbb-annotations") {
		t.Error("got the error overlay on top of the annotation marker, want the marker above it")
	}

	f.run(t, chromedp.Click(chromedp.CSS(`.dbb-pin`)), chromedp.WaitVisible(chromedp.CSS(`.dbb-popup`)))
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

func TestTheTimelineFitsItsWidthAt1xAndScrollsSidewaysOnlyWhenZoomed(t *testing.T) {
	f := startFixture(t)
	const overflow = `(() => {
		const scroller = document.querySelector('.dbb-tl-scroll');
		return scroller.scrollWidth - scroller.clientWidth;
	})()`
	for _, dock := range []struct {
		name  string
		width int
	}{{"bottom", 0}, {"right", 440}, {"right", 280}} {
		f.showTimeline(t, dock.name, dock.width)
		if got := eval[float64](t, f, overflow); got > 0 {
			t.Errorf("got %vpx of overflow at 1x in the %s dock %d, want none", got, dock.name, dock.width)
		}

		f.zoom(t, 4)
		if got := eval[float64](t, f, overflow); got <= 300 {
			t.Errorf("got %vpx of overflow at 4x in the %s dock %d, want the tracks to be wider", got, dock.name, dock.width)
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
		const hit = document.elementFromPoint(box.right - 4, box.top + box.height / 2);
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
	for _, dock := range []struct {
		name  string
		width int
	}{{"bottom", 0}, {"right", 280}} {
		f.showTimeline(t, dock.name, dock.width)
		for _, zoom := range []int{1, 4, 1} {
			f.zoom(t, zoom)
			rows := f.durations(t)
			sides := map[string]string{}
			for _, row := range rows {
				sides[row.Name] = row.Side
				if row.Cut || row.Side == "on the bar" {
					t.Errorf("got %+v at %dx in %s, want a whole duration off its bar", row, zoom, dock.name)
				}
			}
			for name, want := range map[string]string{"boot step": "right", "last step": "left", "Request": "name"} {
				if sides[name] != want {
					t.Errorf("got the duration of %s on the %s at %dx in %s, want %s", name, sides[name], zoom, dock.name, want)
				}
			}
		}
	}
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
	inside := []string{"prepare rows", "render rows", "format a row", "select 1"}
	outside := slices.DeleteFunc(slices.Clone(all), func(name string) bool { return slices.Contains(inside, name) })
	if len(all) != len(outside)+5 {
		t.Fatalf("got rows %v, want five inside slow work", all)
	}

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

	rows := eval[[]string](t, f, `[...document.querySelectorAll('.dbb-tl-row[data-tip]')].filter((row) => row.querySelector('.dbb-tl-label .dbb-tl-driver')).map((row) => row.querySelector('.dbb-tl-name').textContent + ': ' + row.querySelector('.dbb-tl-label .dbb-tl-driver').textContent)`)

	for _, want := range []string{"Mail: log", "Notification: sms · log", "Broadcast: log", "cache written: memory"} {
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
