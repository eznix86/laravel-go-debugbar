package debugbar_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

type withoutAnnotations struct{ debugbar.Storage }

func local(client *laraveltest.Client) *laraveltest.Client {
	return client.WithIP("127.0.0.1")
}

func annotationBody(overrides map[string]any) map[string]any {
	body := map[string]any{
		"note":     "Make this button blue",
		"url":      "http://localhost:8000/users?page=2",
		"path":     "/users",
		"selector": "main > form > button:nth-of-type(2)",
		"element":  map[string]any{"tag": "button", "text": "Save", "id": nil, "classes": []string{"btn"}},
	}
	for key, value := range overrides {
		body[key] = value
	}

	return body
}

func createAnnotation(t testing.TB, client *laraveltest.Client, overrides map[string]any) debugbar.Annotation {
	t.Helper()

	return local(client).PostJSON("/_debugbar/annotations", annotationBody(overrides)).AssertCreated().JSON[debugbar.Annotation]()
}

func TestAnAnnotationCopiesTheFilesOfItsRecord(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"resources/views/dashboard.html", "resources/views/orders/index.html", "resources/js/pages/Users/Index.tsx"} {
		path := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	client := newApp(t, enabled)

	cases := map[string]struct {
		path                        string
		request, viewFile, pageFile string
	}{
		"a rendered view":      {"/dashboard", "GET /dashboard", "resources/views/dashboard.html", ""},
		"a view in a folder":   {"/orders", "GET /orders", "resources/views/orders/index.html", ""},
		"an inertia page":      {"/users", "GET /users", "", "resources/js/pages/Users/Index.tsx"},
		"a page without files": {"/json", "GET /json", "", ""},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			id := client.Get(want.path).Header.Get("X-Debugbar-Id")
			requestID, _ := strconv.ParseUint(id, 10, 64)

			got := createAnnotation(t, client, map[string]any{"request_id": requestID})

			if got.Status != debugbar.AnnotationPending || got.ID == 0 || got.CreatedMS == 0 {
				t.Fatalf("got status %q, id %d, created %d, want a new pending annotation", got.Status, got.ID, got.CreatedMS)
			}
			if got.Request != want.request || got.ViewFile != want.viewFile || got.PageFile != want.pageFile {
				t.Fatalf("got %q, %q, %q, want %q, %q, %q", got.Request, got.ViewFile, got.PageFile, want.request, want.viewFile, want.pageFile)
			}
		})
	}
}

func TestAnAnnotationWithoutARecordKeepsTheFilesEmpty(t *testing.T) {
	client := newApp(t, enabled)

	got := createAnnotation(t, client, map[string]any{"request_id": 42, "view_file": "x", "page_file": "y", "request": "z"})

	if got.Request != "" || got.ViewFile != "" || got.PageFile != "" {
		t.Fatalf("got %+v, want the browser's request, view and page files dropped", got)
	}
}

func TestTheBrowserCannotChooseTheStatusOrTheID(t *testing.T) {
	client := newApp(t, enabled)

	got := createAnnotation(t, client, map[string]any{"id": 7, "status": "resolved", "created_ms": 1})

	if got.ID == 7 || got.Status != debugbar.AnnotationPending || got.CreatedMS == 1 {
		t.Fatalf("got %+v, want an ID, status and time that the server chose", got)
	}
}

func TestTheComponentFileIsRelativeToTheAppRoot(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll(filepath.Join(root, "resources/js/components"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "resources/js/components/Card.vue"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	client := newApp(t, enabled)

	cases := map[string]string{
		filepath.Join(cwd, "resources/js/components/Card.vue"): "resources/js/components/Card.vue",
		"/resources/js/components/Card.vue?t=17":               "resources/js/components/Card.vue",
		"/resources/js/components/Missing.vue":                 "/resources/js/components/Missing.vue",
		"/somewhere/else/Card.vue":                             "/somewhere/else/Card.vue",
		"resources/js/components/Card.vue":                     "resources/js/components/Card.vue",
	}
	for file, want := range cases {
		got := createAnnotation(t, client, map[string]any{
			"component": map[string]any{"framework": "vue", "name": "Card", "file": file},
		})
		if got.Component == nil || got.Component.File != want {
			t.Errorf("component file %q became %+v, want %q", file, got.Component, want)
		}
	}
}

func TestAnAnnotationNeedsANoteAndASelector(t *testing.T) {
	client := local(newApp(t, enabled))

	for name, overrides := range map[string]map[string]any{
		"a blank note":     {"note": "   "},
		"no selector":      {"selector": ""},
		"a missing note":   {"note": nil},
		"a blank selector": {"selector": " "},
	} {
		t.Run(name, func(t *testing.T) {
			client.PostJSON("/_debugbar/annotations", annotationBody(overrides)).AssertUnprocessable().AssertJSONPathWhere("message", func(m string) bool { return m != "" })
		})
	}
	client.Get("/_debugbar/annotations").AssertOK().AssertJSONCount("", 0)
}

func TestABodyThatIsNotAnAnnotationIsRefused(t *testing.T) {
	client := local(newApp(t, enabled))
	created := createAnnotation(t, client, nil)

	client.PostJSON("/_debugbar/annotations", "Make this button blue").AssertUnprocessable()
	client.PatchJSON("/_debugbar/annotations/"+strconv.FormatUint(created.ID, 10), []string{"resolved"}).AssertUnprocessable()
}

func TestADamagedAnnotationsFileIsNeverOverwritten(t *testing.T) {
	ctx := context.Background()
	storage := &debugbar.FileStorage{Directory: t.TempDir()}
	file := filepath.Join(storage.Directory, "annotations.json")
	damaged := []byte(`[{"id": 1, "note": "half written`)
	if err := os.WriteFile(file, damaged, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := storage.Annotations(ctx); err == nil {
		t.Fatal("got no error reading a damaged file, want one")
	}
	if err := storage.SaveAnnotation(ctx, &debugbar.Annotation{ID: 2, Note: "new"}); err == nil {
		t.Fatal("got no error saving over a damaged file, want one")
	}
	if got, _ := os.ReadFile(file); string(got) != string(damaged) {
		t.Fatalf("got %q, want the damaged file left as it was", got)
	}
}

func TestAnnotationsAreListedOldestFirst(t *testing.T) {
	client := newApp(t, enabled)
	first := createAnnotation(t, client, map[string]any{"note": "first"})
	second := createAnnotation(t, client, map[string]any{"note": "second"})

	local(client).Get("/_debugbar/annotations").AssertOK().
		AssertJSONPath("0.id", float64(first.ID)).
		AssertJSONPath("1.id", float64(second.ID))
}

func TestPatchingAnAnnotation(t *testing.T) {
	client := newApp(t, enabled)
	created := createAnnotation(t, client, nil)
	path := "/_debugbar/annotations/" + strconv.FormatUint(created.ID, 10)

	local(client).PatchJSON(path, map[string]any{"note": " Make it green "}).AssertOK().
		AssertJSONPath("note", "Make it green").
		AssertJSONPath("status", "pending")
	resolved := local(client).PatchJSON(path, map[string]any{"status": "resolved"}).AssertOK().JSON[debugbar.Annotation]()
	if resolved.ResolvedMS == nil || resolved.Note != "Make it green" {
		t.Fatalf("got %+v, want it resolved with the new note", resolved)
	}
	local(client).PatchJSON(path, map[string]any{"status": "pending"}).AssertOK().AssertJSONPath("resolved_ms", nil)
	local(client).PatchJSON(path, map[string]any{"status": "done"}).AssertUnprocessable()
	local(client).PatchJSON(path, map[string]any{"note": ""}).AssertUnprocessable()
	local(client).PatchJSON("/_debugbar/annotations/1", map[string]any{"note": "x"}).AssertNotFound()
}

func TestDeletingAnAnnotation(t *testing.T) {
	client := newApp(t, enabled)
	created := createAnnotation(t, client, nil)
	path := "/_debugbar/annotations/" + strconv.FormatUint(created.ID, 10)

	local(client).Delete(path).AssertNoContent()
	local(client).Delete(path).AssertNotFound()
	local(client).Get("/_debugbar/annotations").AssertOK().AssertJSONCount("", 0)
}

func TestAnnotationsStayAfterClearingTheHistory(t *testing.T) {
	for _, driver := range []string{"memory", "file"} {
		t.Run(driver, func(t *testing.T) {
			client := newApp(t, enabledWith(map[string]string{
				"DEBUGBAR_STORAGE": driver, "DEBUGBAR_STORAGE_PATH": t.TempDir(),
			}))
			client.Get("/json")
			createAnnotation(t, client, nil)

			client.Command("debugbar:clear").AssertSuccessful()

			local(client).Get("/_debugbar/requests").AssertOK().AssertJSONCount("", 0)
			local(client).Get("/_debugbar/annotations").AssertOK().AssertJSONCount("", 1)
		})
	}
}

func TestOnlyALocalClientCanUseAnnotations(t *testing.T) {
	client := newApp(t, enabled)
	created := createAnnotation(t, client, nil)
	path := "/_debugbar/annotations/" + strconv.FormatUint(created.ID, 10)

	client.Get("/_debugbar/annotations").AssertForbidden()
	client.PostJSON("/_debugbar/annotations", annotationBody(nil)).AssertForbidden()
	client.PatchJSON(path, map[string]any{"status": "resolved"}).AssertForbidden()
	client.Delete(path).AssertForbidden()
	client.WithIP("8.8.8.8").Get("/_debugbar/annotations").AssertForbidden()
}

func TestAStorageWithoutAnnotationsTurnsTheFeatureOff(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{debugbar.New(func(cfg *debugbar.Config) {
			cfg.Storage = withoutAnnotations{&debugbar.MemoryStorage{}}
		})},
		Drivers: []db.Driver{sqlite.Driver},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			hostRoutes(route, slog.Default)
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "DEBUGBAR_ENABLED": "true"}))

	client.Get("/page").AssertSee(`"annotations":false`)
	local(client).Get("/_debugbar/annotations").AssertNotFound()
	local(client).PostJSON("/_debugbar/annotations", annotationBody(nil)).AssertNotFound()
	client.Command("debugbar:annotations").AssertFailed()
}

func TestTheBootJSONTellsTheBrowserThatAnnotationsAreOn(t *testing.T) {
	newApp(t, enabled).Get("/page").AssertSee(`"annotations":true`)
}

func TestTheMarkdownListsOnlyThePendingAnnotations(t *testing.T) {
	client := newApp(t, enabled)
	kept := createAnnotation(t, client, map[string]any{"note": "Make it blue\nAnd bigger", "component": map[string]any{"framework": "vue", "name": "Card", "file": "Card.vue"}})
	done := createAnnotation(t, client, map[string]any{"note": "Already done"})
	local(client).PatchJSON("/_debugbar/annotations/"+strconv.FormatUint(done.ID, 10), map[string]any{"status": "resolved"}).AssertOK()

	body := local(client).Get("/_debugbar/annotations?format=markdown").AssertOK().AssertHeaderContains("Content-Type", "text/plain").Body

	id := strconv.FormatUint(kept.ID, 10)
	want := "# Debugbar annotations\n\n" +
		"## 1. Make it blue\n\n" +
		"And bigger\n\n" +
		"- Page: http://localhost:8000/users?page=2\n" +
		"- Element: `button` \"Save\"\n" +
		"- Selector: `main > form > button:nth-of-type(2)`\n" +
		"- Component: Card (vue), Card.vue\n" +
		"- Annotation: " + id + " (resolve with `debugbar:annotations:resolve " + id + "`)\n"
	if body != want {
		t.Fatalf("got:\n%s\nwant:\n%s", body, want)
	}
}

func TestTheMarkdownOfOneAnnotationKeepsItsStatusOut(t *testing.T) {
	client := local(newApp(t, enabled))
	resolved := createAnnotation(t, client, map[string]any{"note": "Already done"})
	createAnnotation(t, client, map[string]any{"note": "Still to do"})
	id := strconv.FormatUint(resolved.ID, 10)
	client.PatchJSON("/_debugbar/annotations/"+id, map[string]string{"status": "resolved"}).AssertOK()

	client.Get("/_debugbar/annotations?format=markdown&id=" + id).AssertOK().
		AssertSee("## 1. Already done").
		AssertDontSee("Still to do")
}

func TestTheMarkdownNamesTheRecordAndItsFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "resources/js/pages/Users"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "resources/js/pages/Users/Index.tsx"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	client := newApp(t, enabled)
	requestID, _ := strconv.ParseUint(client.Get("/users").Header.Get("X-Debugbar-Id"), 10, 64)
	created := createAnnotation(t, client, map[string]any{"request_id": requestID})

	body := local(client).Get("/_debugbar/annotations?format=markdown").AssertOK().Body

	for _, line := range []string{
		"- Page: GET /users (http://localhost:8000/users?page=2)\n",
		"- Page file: resources/js/pages/Users/Index.tsx\n",
		"- Debugbar record: " + strconv.FormatUint(requestID, 10) + " (`debugbar:get " + strconv.FormatUint(requestID, 10) + "`)\n",
	} {
		if !strings.Contains(body, line) {
			t.Errorf("the markdown for annotation %d misses %q:\n%s", created.ID, line, body)
		}
	}
}

func TestTheAnnotationsCommandPrintsThePendingOnes(t *testing.T) {
	client := newApp(t, enabled)

	client.Command("debugbar:annotations").AssertSuccessful().AssertErrorOutputContains("There are no pending annotations.")
	client.Command("debugbar:annotations --json").AssertSuccessful().AssertOutputContains("[]")

	pending := createAnnotation(t, client, map[string]any{"note": "Still to do"})
	done := createAnnotation(t, client, map[string]any{"note": "Finished"})
	client.Command("debugbar:annotations:resolve " + strconv.FormatUint(done.ID, 10)).AssertSuccessful()

	client.Command("debugbar:annotations").AssertSuccessful().
		AssertOutputContains("## 1. Still to do").
		AssertOutputContains("debugbar:annotations:resolve " + strconv.FormatUint(pending.ID, 10)).
		AssertOutputMissing("Finished")
	client.Command("debugbar:annotations --all").AssertSuccessful().
		AssertOutputContains("Still to do").
		AssertOutputContains("Finished")
	client.Command("debugbar:annotations --json").AssertSuccessful().
		AssertOutputContains(`"note": "Still to do"`).
		AssertOutputMissing("Finished")
}

func TestResolvingAnnotationsFromTheCommandLine(t *testing.T) {
	client := newApp(t, enabled)
	first := createAnnotation(t, client, nil)
	createAnnotation(t, client, nil)

	client.Command("debugbar:annotations:resolve " + strconv.FormatUint(first.ID, 10)).AssertSuccessful().AssertErrorOutputContains("1 annotation resolved.")
	client.Command("debugbar:annotations:resolve 1").AssertExitCode(1)
	client.Command("debugbar:annotations:resolve all").AssertSuccessful().AssertErrorOutputContains("1 annotation resolved.")

	client.Command("debugbar:annotations").AssertSuccessful().AssertErrorOutputContains("There are no pending annotations.")
	local(client).Get("/_debugbar/annotations").AssertOK().
		AssertJSONPathWhere("0.resolved_ms", func(ms float64) bool { return ms > 0 }).
		AssertJSONPathWhere("1.resolved_ms", func(ms float64) bool { return ms > 0 })
}

func TestAnnotationsSurviveInTheDatabaseStorage(t *testing.T) {
	client := newApp(t, withDatabaseStorage(nil)...)
	created := createAnnotation(t, client, map[string]any{"note": "In the database"})
	path := "/_debugbar/annotations/" + strconv.FormatUint(created.ID, 10)

	local(client).PatchJSON(path, map[string]any{"status": "resolved"}).AssertOK()
	local(client).Get("/_debugbar/annotations").AssertOK().
		AssertJSONCount("", 1).
		AssertJSONPath("0.note", "In the database").
		AssertJSONPath("0.status", "resolved")
	client.Command("debugbar:clear").AssertSuccessful()
	local(client).Get("/_debugbar/annotations").AssertOK().AssertJSONCount("", 1)
	local(client).Delete(path).AssertNoContent()
	local(client).Get("/_debugbar/annotations").AssertOK().AssertJSONCount("", 0)
}

func TestTheFileStorageKeepsAnnotationsInOneFile(t *testing.T) {
	ctx := context.Background()
	storage := &debugbar.FileStorage{Directory: filepath.Join(t.TempDir(), "debugbar")}

	for _, annotation := range []debugbar.Annotation{{ID: 2, Note: "second"}, {ID: 1, Note: "first"}, {ID: 2, Note: "second, edited"}} {
		if err := storage.SaveAnnotation(ctx, &annotation); err != nil {
			t.Fatal(err)
		}
	}
	if err := storage.Prune(ctx, 1, 0); err != nil {
		t.Fatal(err)
	}
	if err := storage.Clear(ctx); err != nil {
		t.Fatal(err)
	}

	got, err := storage.Annotations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Note != "first" || got[1].Note != "second, edited" {
		t.Fatalf("got %+v, want the two annotations oldest first, the second one edited", got)
	}
	if err := storage.DeleteAnnotation(ctx, 1); err != nil {
		t.Fatal(err)
	}
	got, _ = storage.Annotations(ctx)
	if len(got) != 1 || got[0].ID != 2 {
		t.Fatalf("got %+v, want only annotation 2", got)
	}
	leftovers, _ := filepath.Glob(filepath.Join(storage.Directory, "annotations-*.tmp"))
	if len(leftovers) != 0 {
		t.Fatalf("got temporary files %v, want none", leftovers)
	}
}

func TestWatchingPrintsThePendingAnnotationsUntilInterrupted(t *testing.T) {
	client := newApp(t, enabled)
	resolved := createAnnotation(t, client, map[string]any{"note": "Already done"})
	createAnnotation(t, client, map[string]any{"note": "Still to do"})
	local(client).PatchJSON("/_debugbar/annotations/"+strconv.FormatUint(resolved.ID, 10), map[string]string{"status": "resolved"}).AssertOK()

	client.Command("debugbar:annotations:watch", laraveltest.Signal(os.Interrupt)).AssertSuccessful().
		AssertOutputContains("## 1. Still to do").
		AssertOutputMissing("Already done")
	client.Command("debugbar:annotations:watch --json", laraveltest.Signal(os.Interrupt)).AssertSuccessful().
		AssertOutputContains(`"note":"Still to do"`).
		AssertOutputMissing("Already done")
	client.Command("debugbar:annotations:watch --interval 0").AssertExitCode(1)
}

func TestTheSkillsCommandPrintsASkillFile(t *testing.T) {
	newApp(t, enabled).Command("debugbar:skills").AssertSuccessful().
		AssertOutputContains("name: laravel-go-debugbar").
		AssertOutputContains("debugbar:annotations:watch")
}

func TestTwoProcessesSavingAnnotationsLoseNone(t *testing.T) {
	ctx := context.Background()
	directory := t.TempDir()
	const writers = 40

	var wg sync.WaitGroup
	for id := range uint64(writers) {
		wg.Go(func() {
			storage := &debugbar.FileStorage{Directory: directory}
			if err := storage.SaveAnnotation(ctx, &debugbar.Annotation{ID: id + 1, Note: "note"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	got, err := (&debugbar.FileStorage{Directory: directory}).Annotations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != writers {
		t.Fatalf("got %d annotations, want %d: a save overwrote another", len(got), writers)
	}
}
