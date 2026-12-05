package debugbar_test

import (
	"testing"

	"go.laravel.com/laraveltest"
)

func withDatabaseStorage(env map[string]string) []laraveltest.Option {
	all := map[string]string{"DEBUGBAR_STORAGE": "database"}
	for name, value := range env {
		all[name] = value
	}

	return []laraveltest.Option{enabledWith(all), laraveltest.RefreshDatabase}
}

func TestTheDatabaseStorageKeepsRecordsInTheAppDatabase(t *testing.T) {
	client := newApp(t, withDatabaseStorage(nil)...)

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	if rec.URI != "/work" || len(rec.Measures) != 1 {
		t.Fatalf("got %s with %d measures, want /work with its measure", rec.URI, len(rec.Measures))
	}
	client.WithIP("127.0.0.1").Get("/_debugbar/requests").AssertOK().AssertJSONPath("0.uri", "/work")
	client.Command("debugbar:find").AssertSuccessful().AssertOutputContains("/work")
}

func TestTheDatabaseStorageKeepsOnlyTheNewestRecords(t *testing.T) {
	client := newApp(t, withDatabaseStorage(map[string]string{"DEBUGBAR_HISTORY": "2"})...)

	for _, path := range []string{"/json", "/page", "/json?again"} {
		client.Get(path)
	}

	client.WithIP("127.0.0.1").Get("/_debugbar/requests").AssertOK().
		AssertJSONCount("", 2).
		AssertJSONPath("0.uri", "/json?again").
		AssertJSONPath("1.uri", "/page")
}

func TestClearingTheDatabaseStorage(t *testing.T) {
	client := newApp(t, withDatabaseStorage(nil)...)
	client.Get("/json")

	client.Command("debugbar:clear").AssertSuccessful()
	client.WithIP("127.0.0.1").Get("/_debugbar/requests").AssertOK().AssertJSONCount("", 0)
}
