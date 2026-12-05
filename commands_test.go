package debugbar_test

import "testing"

func TestFindListsTheStoredRecords(t *testing.T) {
	client := newApp(t, enabled)
	client.Get("/json")

	client.Command("debugbar:find").AssertSuccessful().AssertOutputContains("/json")
	client.Command("debugbar:find --kind job").AssertSuccessful().AssertErrorOutputContains("no stored records")
}

func TestFindWithIssuesListsOnlyFailures(t *testing.T) {
	client := newApp(t, enabled)
	client.Get("/json")
	client.Get("/fail")

	client.Command("debugbar:find --issues").AssertSuccessful().
		AssertOutputContains("/fail").
		AssertOutputMissing("/json")
}

func TestQueriesShowsTheRepeatedShapesOfTheLatestRecord(t *testing.T) {
	client := newApp(t, enabled)
	client.Get("/work")

	client.Command("debugbar:queries latest").AssertSuccessful().
		AssertErrorOutputContains("2 duplicates").
		AssertErrorOutputContains("Repeated query shapes").
		AssertOutputContains("select 1")
}

func TestGetFailsForAnUnknownRecord(t *testing.T) {
	client := newApp(t, enabled)

	client.Command("debugbar:get 42").AssertExitCode(1)
}

func TestClearDeletesTheHistory(t *testing.T) {
	client := newApp(t, enabled)
	client.Get("/json")

	client.Command("debugbar:clear").AssertSuccessful()
	client.Command("debugbar:find").AssertErrorOutputContains("no stored records")
}
