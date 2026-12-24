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

func TestQueriesPrintsJSONWithDuplicatesAndRepeatedShapes(t *testing.T) {
	client := newApp(t, enabled)
	client.Get("/work")

	client.Command("debugbar:queries latest --json").AssertSuccessful().
		AssertOutputContains(`"duplicates": 2`).
		AssertOutputContains(`"excluded": 0`).
		AssertOutputContains(`"plans": {}`).
		AssertOutputContains(`"sql": "select 1"`).
		AssertOutputContains(`"explainable": true`).
		AssertOutputContains(`"count": 2`)
}

func TestQueriesExplainsEachSelectUnderItsNumber(t *testing.T) {
	client := newApp(t, enabled)
	client.Get("/work")

	client.Command("debugbar:queries latest --explain").AssertSuccessful().
		AssertOutputContains("Plan for query #0:\n  SCAN CONSTANT ROW\nPlan for query #1:\n  SCAN CONSTANT ROW")
}

func TestQueriesPrintsThePlansInItsJSONWithExplain(t *testing.T) {
	client := newApp(t, enabled)
	client.Get("/work")

	client.Command("debugbar:queries latest --json --explain").AssertSuccessful().
		AssertOutputContains(`"plans": {`).
		AssertOutputContains(`"0": [` + "\n" + `      "SCAN CONSTANT ROW"`)
}

func TestQueriesSkipsThePlanOfAQueryThatCannotBeExplained(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_EXPLAIN": "false"}))
	client.Get("/work")

	client.Command("debugbar:queries latest --explain").AssertSuccessful().AssertOutputMissing("Plan for query")
}
