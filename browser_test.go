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

	"github.com/chromedp/chromedp"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/routing"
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
		"APP_ENV":           "local",
		"APP_DEBUG":         "true",
		"APP_KEY":           crypt.GenerateKey(crypt.AES256CBC),
		"DEBUGBAR_ENABLED":  "true",
		"DEBUGBAR_STORAGE":  "memory",
		"DATABASE_URL":      "sqlite::memory:",
		"CACHE_STORE":       "memory",
		"SESSION_DRIVER":    "memory",
		"QUEUE_CONNECTION":  "sync",
		"OTEL_SDK_DISABLED": "true",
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
