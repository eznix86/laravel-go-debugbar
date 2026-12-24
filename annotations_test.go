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
	"go.laravel.com/webtest"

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

func annotationPath(id uint64) string {
	return "/_debugbar/annotations/" + strconv.FormatUint(id, 10)
}

func resolveAnnotation(t testing.TB, client *laraveltest.Client, id uint64) {
	t.Helper()
	local(client).PatchJSON(annotationPath(id), map[string]any{"status": "resolved"}).AssertOK()
}

func pendingAndResolved(t testing.TB, client *laraveltest.Client) debugbar.Annotation {
	t.Helper()
	pending := createAnnotation(t, client, map[string]any{"note": "Still to do"})
	done := createAnnotation(t, client, map[string]any{"note": "Finished"})
	resolveAnnotation(t, client, done.ID)

	return pending
}

func annotationInTheDatabase(t testing.TB) (*laraveltest.Client, debugbar.Annotation) {
	t.Helper()
	client := newApp(t, withDatabaseStorage(nil)...)

	return client, createAnnotation(t, client, map[string]any{"note": "In the database"})
}

func fileStorageWith(t testing.TB, annotations ...debugbar.Annotation) *debugbar.FileStorage {
	t.Helper()
	storage := &debugbar.FileStorage{Directory: filepath.Join(t.TempDir(), "debugbar")}
	for _, annotation := range annotations {
		if err := storage.SaveAnnotation(context.Background(), &annotation); err != nil {
			t.Fatal(err)
		}
	}

	return storage
}

const damagedAnnotations = `[{"id": 1, "note": "half written`

func damagedStorage(t testing.TB) *debugbar.FileStorage {
	t.Helper()
	storage := &debugbar.FileStorage{Directory: t.TempDir()}
	if err := os.WriteFile(filepath.Join(storage.Directory, "annotations.json"), []byte(damagedAnnotations), 0o644); err != nil {
		t.Fatal(err)
	}

	return storage
}

func appWithoutAnnotations(t testing.TB) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{debugbar.New(func(cfg *debugbar.Config) {
			cfg.Storage = withoutAnnotations{&debugbar.MemoryStorage{}}
		})},
		Drivers: []db.Driver{sqlite.Driver},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			hostRoutes(route, slog.Default)
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "DEBUGBAR_ENABLED": "true"}))
}

func TestAnAnnotationCopiesTheFilesOfItsRecord(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, "resources/views/dashboard.html", "resources/views/orders/index.html", "resources/js/pages/Users/Index.tsx")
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
	writeFiles(t, root, "resources/js/components/Card.vue")
	t.Chdir(root)
	cwd, _ := os.Getwd()
	client := newApp(t, enabled)

	cases := map[string]struct{ file, want string }{
		"an absolute path inside the app":     {filepath.Join(cwd, "resources/js/components/Card.vue"), "resources/js/components/Card.vue"},
		"a dev server path with a query":      {"/resources/js/components/Card.vue?t=17", "resources/js/components/Card.vue"},
		"a dev server path of a missing file": {"/resources/js/components/Missing.vue", "/resources/js/components/Missing.vue"},
		"an absolute path outside the app":    {"/somewhere/else/Card.vue", "/somewhere/else/Card.vue"},
		"a relative path":                     {"resources/js/components/Card.vue", "resources/js/components/Card.vue"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			component := map[string]any{"framework": "vue", "name": "Card", "file": c.file}

			got := createAnnotation(t, client, map[string]any{"component": component})

			if got.Component == nil || got.Component.File != c.want {
				t.Errorf("component file %q became %+v, want %q", c.file, got.Component, c.want)
			}
		})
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
}

func TestARefusedAnnotationIsNotStored(t *testing.T) {
	client := newApp(t, enabled)
	local(client).PostJSON("/_debugbar/annotations", annotationBody(map[string]any{"note": "   "})).AssertUnprocessable()

	local(client).Get("/_debugbar/annotations").AssertOK().AssertJSONCount("", 0)
}

func TestACreationBodyThatIsNotAnAnnotationIsRefused(t *testing.T) {
	client := newApp(t, enabled)

	local(client).PostJSON("/_debugbar/annotations", "Make this button blue").AssertUnprocessable()
}

func TestAPatchBodyThatIsNotAnAnnotationIsRefused(t *testing.T) {
	client := newApp(t, enabled)
	created := createAnnotation(t, client, nil)

	local(client).PatchJSON(annotationPath(created.ID), []string{"resolved"}).AssertUnprocessable()
}

func TestADamagedAnnotationsFileCannotBeRead(t *testing.T) {
	storage := damagedStorage(t)

	_, err := storage.Annotations(context.Background())

	if err == nil {
		t.Fatal("got no error reading a damaged file, want one")
	}
}

func TestADamagedAnnotationsFileIsNeverOverwritten(t *testing.T) {
	storage := damagedStorage(t)
	file := filepath.Join(storage.Directory, "annotations.json")

	err := storage.SaveAnnotation(context.Background(), &debugbar.Annotation{ID: 2, Note: "new"})

	if err == nil {
		t.Fatal("got no error saving over a damaged file, want one")
	}
	if got, _ := os.ReadFile(file); string(got) != damagedAnnotations {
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

func TestPatchingTheNoteTrimsItAndKeepsTheAnnotationPending(t *testing.T) {
	client := newApp(t, enabled)
	created := createAnnotation(t, client, nil)

	local(client).PatchJSON(annotationPath(created.ID), map[string]any{"note": " Make it green "}).AssertOK().
		AssertJSONPath("note", "Make it green").
		AssertJSONPath("status", "pending")
}

func TestResolvingAnAnnotationStampsTheTimeAndKeepsTheNote(t *testing.T) {
	client := newApp(t, enabled)
	created := createAnnotation(t, client, map[string]any{"note": "Make it green"})

	resolved := local(client).PatchJSON(annotationPath(created.ID), map[string]any{"status": "resolved"}).AssertOK().JSON[debugbar.Annotation]()

	if resolved.ResolvedMS == nil || resolved.Note != "Make it green" {
		t.Fatalf("got %+v, want it resolved with its note", resolved)
	}
}

func TestReopeningAnAnnotationClearsTheTimeItWasResolved(t *testing.T) {
	client := newApp(t, enabled)
	created := createAnnotation(t, client, nil)
	resolveAnnotation(t, client, created.ID)

	local(client).PatchJSON(annotationPath(created.ID), map[string]any{"status": "pending"}).AssertOK().AssertJSONPath("resolved_ms", nil)
}

func TestPatchingAnUnknownStatusIsRefused(t *testing.T) {
	client := newApp(t, enabled)
	created := createAnnotation(t, client, nil)

	local(client).PatchJSON(annotationPath(created.ID), map[string]any{"status": "done"}).AssertUnprocessable()
}

func TestPatchingABlankNoteIsRefused(t *testing.T) {
	client := newApp(t, enabled)
	created := createAnnotation(t, client, nil)

	local(client).PatchJSON(annotationPath(created.ID), map[string]any{"note": ""}).AssertUnprocessable()
}

func TestPatchingAnUnknownAnnotationIsNotFound(t *testing.T) {
	client := newApp(t, enabled)

	local(client).PatchJSON("/_debugbar/annotations/1", map[string]any{"note": "x"}).AssertNotFound()
}

func TestDeletingAnAnnotationRemovesIt(t *testing.T) {
	client := newApp(t, enabled)
	created := createAnnotation(t, client, nil)

	local(client).Delete(annotationPath(created.ID)).AssertNoContent()

	local(client).Get("/_debugbar/annotations").AssertOK().AssertJSONCount("", 0)
}

func TestDeletingAnAnnotationTwiceIsNotFound(t *testing.T) {
	client := newApp(t, enabled)
	created := createAnnotation(t, client, nil)
	local(client).Delete(annotationPath(created.ID)).AssertNoContent()

	local(client).Delete(annotationPath(created.ID)).AssertNotFound()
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

	requests := map[string]func() *webtest.Response{
		"listing":  func() *webtest.Response { return client.Get("/_debugbar/annotations") },
		"creating": func() *webtest.Response { return client.PostJSON("/_debugbar/annotations", annotationBody(nil)) },
		"patching": func() *webtest.Response {
			return client.PatchJSON(annotationPath(created.ID), map[string]any{"status": "resolved"})
		},
		"deleting":                 func() *webtest.Response { return client.Delete(annotationPath(created.ID)) },
		"listing from a public IP": func() *webtest.Response { return client.WithIP("8.8.8.8").Get("/_debugbar/annotations") },
	}
	for name, request := range requests {
		t.Run(name, func(t *testing.T) {
			request().AssertForbidden()
		})
	}
}

func TestAStorageWithoutAnnotationsTellsTheBrowserTheFeatureIsOff(t *testing.T) {
	client := appWithoutAnnotations(t)

	client.Get("/page").AssertSee(`"annotations":false`)
}

func TestAStorageWithoutAnnotationsHasNoAnnotationRoutes(t *testing.T) {
	client := local(appWithoutAnnotations(t))

	client.Get("/_debugbar/annotations").AssertNotFound()
	client.PostJSON("/_debugbar/annotations", annotationBody(nil)).AssertNotFound()
}

func TestAStorageWithoutAnnotationsFailsTheAnnotationsCommand(t *testing.T) {
	client := appWithoutAnnotations(t)

	client.Command("debugbar:annotations").AssertFailed()
}

func TestTheBootJSONTellsTheBrowserThatAnnotationsAreOn(t *testing.T) {
	newApp(t, enabled).Get("/page").AssertSee(`"annotations":true`)
}

func TestTheMarkdownListsOnlyThePendingAnnotations(t *testing.T) {
	client := newApp(t, enabled)
	kept := createAnnotation(t, client, map[string]any{"note": "Make it blue\nAnd bigger", "component": map[string]any{"framework": "vue", "name": "Card", "file": "Card.vue"}})
	done := createAnnotation(t, client, map[string]any{"note": "Already done"})
	resolveAnnotation(t, client, done.ID)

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
	client := newApp(t, enabled)
	resolved := createAnnotation(t, client, map[string]any{"note": "Already done"})
	createAnnotation(t, client, map[string]any{"note": "Still to do"})
	resolveAnnotation(t, client, resolved.ID)

	local(client).Get("/_debugbar/annotations?format=markdown&id=" + strconv.FormatUint(resolved.ID, 10)).AssertOK().
		AssertSee("## 1. Already done").
		AssertDontSee("Still to do")
}

func TestTheMarkdownNamesTheRecordAndItsFiles(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, "resources/js/pages/Users/Index.tsx")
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

func TestTheAnnotationsCommandSaysWhenNothingIsPending(t *testing.T) {
	client := newApp(t, enabled)

	client.Command("debugbar:annotations").AssertSuccessful().AssertErrorOutputContains("There are no pending annotations.")
}

func TestTheAnnotationsCommandPrintsAnEmptyListAsJSON(t *testing.T) {
	client := newApp(t, enabled)

	client.Command("debugbar:annotations --json").AssertSuccessful().AssertOutputContains("[]")
}

func TestTheAnnotationsCommandPrintsOnlyThePendingOnes(t *testing.T) {
	client := newApp(t, enabled)
	pending := pendingAndResolved(t, client)

	client.Command("debugbar:annotations").AssertSuccessful().
		AssertOutputContains("## 1. Still to do").
		AssertOutputContains("debugbar:annotations:resolve " + strconv.FormatUint(pending.ID, 10)).
		AssertOutputMissing("Finished")
}

func TestTheAnnotationsCommandPrintsTheResolvedOnesWithAll(t *testing.T) {
	client := newApp(t, enabled)
	pendingAndResolved(t, client)

	client.Command("debugbar:annotations --all").AssertSuccessful().
		AssertOutputContains("Still to do").
		AssertOutputContains("Finished")
}

func TestTheAnnotationsCommandPrintsThePendingOnesAsJSON(t *testing.T) {
	client := newApp(t, enabled)
	pendingAndResolved(t, client)

	client.Command("debugbar:annotations --json").AssertSuccessful().
		AssertOutputContains(`"note": "Still to do"`).
		AssertOutputMissing("Finished")
}

func TestResolvingOneAnnotationFromTheCommandLineLeavesTheOthersPending(t *testing.T) {
	client := newApp(t, enabled)
	first := createAnnotation(t, client, nil)
	createAnnotation(t, client, nil)

	client.Command("debugbar:annotations:resolve " + strconv.FormatUint(first.ID, 10)).AssertSuccessful().AssertErrorOutputContains("1 annotation resolved.")

	local(client).Get("/_debugbar/annotations").AssertOK().
		AssertJSONPath("0.status", "resolved").
		AssertJSONPath("1.status", "pending")
}

func TestResolvingAnUnknownAnnotationFromTheCommandLineFails(t *testing.T) {
	client := newApp(t, enabled)

	client.Command("debugbar:annotations:resolve 1").AssertExitCode(1)
}

func TestResolvingAllAnnotationsFromTheCommandLineSkipsTheResolvedOnes(t *testing.T) {
	client := newApp(t, enabled)
	first := createAnnotation(t, client, nil)
	createAnnotation(t, client, nil)
	resolveAnnotation(t, client, first.ID)

	client.Command("debugbar:annotations:resolve all").AssertSuccessful().AssertErrorOutputContains("1 annotation resolved.")

	local(client).Get("/_debugbar/annotations").AssertOK().
		AssertJSONPath("0.status", "resolved").
		AssertJSONPath("1.status", "resolved").
		AssertJSONPathWhere("1.resolved_ms", func(ms float64) bool { return ms > 0 })
}

func TestTheDatabaseStorageKeepsAnUpdatedAnnotation(t *testing.T) {
	client, created := annotationInTheDatabase(t)

	resolveAnnotation(t, client, created.ID)

	local(client).Get("/_debugbar/annotations").AssertOK().
		AssertJSONCount("", 1).
		AssertJSONPath("0.note", "In the database").
		AssertJSONPath("0.status", "resolved")
}

func TestClearingTheHistoryKeepsTheAnnotationsOfTheDatabaseStorage(t *testing.T) {
	client, _ := annotationInTheDatabase(t)

	client.Command("debugbar:clear").AssertSuccessful()

	local(client).Get("/_debugbar/annotations").AssertOK().AssertJSONCount("", 1)
}

func TestDeletingAnAnnotationOfTheDatabaseStorageRemovesIt(t *testing.T) {
	client, created := annotationInTheDatabase(t)

	local(client).Delete(annotationPath(created.ID)).AssertNoContent()

	local(client).Get("/_debugbar/annotations").AssertOK().AssertJSONCount("", 0)
}

func TestTheFileStorageEditsAnAnnotationInPlaceAndListsOldestFirst(t *testing.T) {
	ctx := context.Background()
	storage := fileStorageWith(t, debugbar.Annotation{ID: 2, Note: "second"}, debugbar.Annotation{ID: 1, Note: "first"}, debugbar.Annotation{ID: 2, Note: "second, edited"})

	got, err := storage.Annotations(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Note != "first" || got[1].Note != "second, edited" {
		t.Fatalf("got %+v, want the two annotations oldest first, the second one edited", got)
	}
}

func TestPruningAndClearingTheFileStorageKeepTheAnnotations(t *testing.T) {
	ctx := context.Background()
	storage := fileStorageWith(t, debugbar.Annotation{ID: 1, Note: "first"}, debugbar.Annotation{ID: 2, Note: "second"})
	if err := storage.Prune(ctx, 1, 0); err != nil {
		t.Fatal(err)
	}

	err := storage.Clear(ctx)

	got, _ := storage.Annotations(ctx)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v and error %v, want both annotations kept", got, err)
	}
}

func TestDeletingAnAnnotationOfTheFileStorageKeepsTheOthers(t *testing.T) {
	ctx := context.Background()
	storage := fileStorageWith(t, debugbar.Annotation{ID: 1, Note: "first"}, debugbar.Annotation{ID: 2, Note: "second"})

	err := storage.DeleteAnnotation(ctx, 1)

	got, _ := storage.Annotations(ctx)
	if err != nil || len(got) != 1 || got[0].ID != 2 {
		t.Fatalf("got %+v and error %v, want only annotation 2", got, err)
	}
}

func TestTheFileStorageLeavesNoTemporaryFilesBehind(t *testing.T) {
	storage := fileStorageWith(t, debugbar.Annotation{ID: 1, Note: "first"}, debugbar.Annotation{ID: 1, Note: "edited"})

	leftovers, _ := filepath.Glob(filepath.Join(storage.Directory, "annotations-*.tmp"))

	if len(leftovers) != 0 {
		t.Fatalf("got temporary files %v, want none", leftovers)
	}
}

func TestWatchingPrintsThePendingAnnotationsUntilInterrupted(t *testing.T) {
	client := newApp(t, enabled)
	pendingAndResolved(t, client)

	client.Command("debugbar:annotations:watch", laraveltest.Signal(os.Interrupt)).AssertSuccessful().
		AssertOutputContains("## 1. Still to do").
		AssertOutputMissing("Finished")
}

func TestWatchingPrintsThePendingAnnotationsAsJSON(t *testing.T) {
	client := newApp(t, enabled)
	pendingAndResolved(t, client)

	client.Command("debugbar:annotations:watch --json", laraveltest.Signal(os.Interrupt)).AssertSuccessful().
		AssertOutputContains(`"note":"Still to do"`).
		AssertOutputMissing("Finished")
}

func TestWatchingWithAZeroIntervalFails(t *testing.T) {
	client := newApp(t, enabled)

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
