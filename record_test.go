package debugbar_test

import (
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/event"
	"go.laravel.com/queue"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

func TestARequestIsRecordedWithItsRouteAndStatus(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/json?page=2").AssertOK())

	if rec.Kind != debugbar.KindRequest || rec.Method != "GET" || rec.URI != "/json?page=2" || rec.Status != 200 {
		t.Fatalf("got %s %s %s %d", rec.Kind, rec.Method, rec.URI, rec.Status)
	}
	if rec.Route == nil || *rec.Route != "/json" {
		t.Fatalf("got route %v, want /json", rec.Route)
	}
}

func TestQueriesAreRecordedWithTheLineThatRanThemAndDuplicatesFlagged(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	selects := slices.DeleteFunc(rec.Queries, func(q debugbar.Query) bool { return q.SQL != "select 1" })
	if len(selects) != 2 {
		t.Fatalf("got %d select 1 queries, want 2: %+v", len(rec.Queries), rec.Queries)
	}
	for _, q := range selects {
		if !q.Duplicate || q.Dialect != "sqlite" || !strings.HasPrefix(q.Location, "helpers_test.go:") {
			t.Fatalf("got %+v, want a duplicate sqlite query located in helpers_test.go", q)
		}
	}
}

func TestCacheReadsAndWritesShowInTheCacheTab(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	var messages []string
	for _, activity := range rec.Activity {
		if activity.Kind == debugbar.ActivityCache && activity.Fields.Value("key") != "" {
			messages = append(messages, activity.Message+" "+activity.Fields.Value("key"))
		}
	}
	want := []string{"cache written greeting", "cache hit greeting", "cache missed missing"}
	if !slices.Equal(messages, want) {
		t.Fatalf("got %q, want %q", messages, want)
	}
}

func TestLogLinesAndHelpersShowInTheMessagesTab(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	byTarget := map[string]debugbar.MessageEntry{}
	for _, m := range rec.Messages {
		byTarget[m.Target+"|"+m.Message] = m
	}
	logged, ok := byTarget["github.com/eznix86/laravel-go-debugbar_test|Work started"]
	if !ok || logged.Level != "INFO" || logged.Fields.Value("step") != "1" {
		t.Fatalf("got %+v, want the slog line with its field", rec.Messages)
	}
	if _, ok := byTarget["billing|Invoice sent"]; !ok {
		t.Fatalf("got %+v, want the billing message", rec.Messages)
	}
	if dump, ok := byTarget["dump|"]; !ok || dump.Value == nil {
		t.Fatalf("got %+v, want the dumped value", rec.Messages)
	}
}

func TestAMeasureIsRecordedWithItsLabelParamsAndDuration(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	if len(rec.Measures) != 1 || rec.Measures[0].Label != "report" || rec.Measures[0].Params.Value("rows") != "42" || rec.Measures[0].DurationMS < 1 {
		t.Fatalf("got %+v, want the report measure", rec.Measures)
	}
}

func TestACustomTabIsRecordedWithItsName(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	if len(rec.Custom) != 1 || rec.Custom[0].Name != "payments" {
		t.Fatalf("got %+v, want the payments tab", rec.Custom)
	}
}

func TestAReportedErrorShowsInTheExceptionsTab(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/fail").AssertStatus(500))

	exceptions := activitiesOf(rec, debugbar.ActivityExceptions)
	if len(exceptions) != 1 || exceptions[0].Message != "the payment gateway timed out" || rec.Status != 500 {
		t.Fatalf("got status %d and %+v, want the reported error", rec.Status, rec.Activity)
	}
}

func TestARedirectStacksItsRecordOntoTheNextPage(t *testing.T) {
	client := newApp(t, enabled)

	redirect := client.WithoutRedirects().Get("/redirect").AssertStatus(302)
	id := redirect.Header.Get("X-Debugbar-Id")

	client.Get("/page").AssertOK().AssertSee(`"stacked":[` + id + `]`)
}

func TestThePublicInternetCannotReadTheHistory(t *testing.T) {
	client := newApp(t, enabled)
	client.Get("/json")

	client.Get("/_debugbar/requests").AssertForbidden()
}

func TestAPrivateAddressCanReadTheHistory(t *testing.T) {
	client := newApp(t, enabled)
	client.Get("/json")

	client.WithIP("10.0.0.7").Get("/_debugbar/requests").AssertOK().AssertJSONPath("0.uri", "/json")
}

func TestTheHistoryCanBeOpenedToEveryone(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_OPEN_STORAGE": "true"}))
	client.Get("/json")

	client.Get("/_debugbar/requests").AssertOK().AssertJSONPath("0.uri", "/json")
}

func TestClosingTheStorageHidesTheListFromAPrivateAddress(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_OPEN_STORAGE": "false"}))
	client.Get("/json")

	client.WithIP("10.0.0.7").Get("/_debugbar/requests").AssertForbidden()
}

func TestClosingTheStorageStillGivesOneRecordToAPrivateAddress(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_OPEN_STORAGE": "false"}))
	rec := recordOf(t, client, client.Get("/json"))

	client.WithIP("10.0.0.7").Get("/_debugbar/requests/"+strconv.FormatUint(rec.ID, 10)).AssertOK().AssertJSONPath("uri", "/json")
}

func TestClosingTheStorageKeepsOneRecordFromThePublicInternet(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_OPEN_STORAGE": "false"}))
	rec := recordOf(t, client, client.Get("/json"))

	client.Get("/_debugbar/requests/" + strconv.FormatUint(rec.ID, 10)).AssertForbidden()
}

func TestOpeningTheStorageGivesOneRecordToThePublicInternet(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_OPEN_STORAGE": "true"}))
	rec := recordOf(t, client, client.Get("/json"))

	client.Get("/_debugbar/requests/"+strconv.FormatUint(rec.ID, 10)).AssertOK().AssertJSONPath("uri", "/json")
}

func TestClearingTheHistoryDeletesEveryRecord(t *testing.T) {
	client := newApp(t, enabled)
	local := client.WithIP("127.0.0.1")
	client.Get("/json")

	local.Delete("/_debugbar/requests").AssertNoContent()
	local.Get("/_debugbar/requests").AssertOK().AssertJSON([]any{})
}

func TestTheHistoryFiltersByURIPattern(t *testing.T) {
	client := newApp(t, enabled)
	client.Get("/json")
	client.Get("/page")

	client.WithIP("127.0.0.1").Get("/_debugbar/requests?uri=/pa*").AssertOK().
		AssertJSONPath("0.uri", "/page").
		AssertJSONCount("", 1)
}

func TestADisabledQueriesCollectorListsNoQueriesAndCountsThemAsExcluded(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_DISABLED_COLLECTORS": "queries"}))

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	if len(rec.Queries) != 0 || rec.QueriesExcluded < 2 {
		t.Fatalf("got %d queries and %d excluded, want none listed", len(rec.Queries), rec.QueriesExcluded)
	}
}

func TestADisabledCacheCollectorLeavesNoCacheActivity(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_DISABLED_COLLECTORS": "cache"}))

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	if got := activitiesOf(rec, debugbar.ActivityCache); len(got) != 0 {
		t.Fatalf("got %+v, want no cache activity", got)
	}
}

func TestExceptPathsAreNeverRecorded(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_EXCEPT": "/js*"}))

	client.Get("/json").AssertOK().AssertHeaderMissing("X-Debugbar-Id")
}

var serverTiming = regexp.MustCompile(`^app;dur=\d+\.\d{2}, db;dur=\d+\.\d{2}$`)

func TestServerTimingSplitsAppAndDatabaseTime(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_SERVER_TIMING": "true"}))

	res := client.Get("/work").AssertOK()

	if timing := res.Header.Get("Server-Timing"); !serverTiming.MatchString(timing) {
		t.Fatalf("got Server-Timing %q, want app and db durations", timing)
	}
}

func TestQueriesInsideATransactionAreRecorded(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/transaction").AssertNoContent())

	var statements []string
	for _, q := range rec.Queries {
		statements = append(statements, q.SQL)
	}
	if !slices.Contains(statements, "select 3") {
		t.Fatalf("got %q, want the query run inside the transaction", statements)
	}
}

func TestAStreamedResponseIsRecordedWithItsFullDuration(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/stream").AssertOK().AssertSee("done"))

	if rec.DurationMS < 20 {
		t.Fatalf("got %.2f ms, want the 20 ms the stream took", rec.DurationMS)
	}
}

func TestARouteNameIsRecorded(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/dashboard").AssertOK())

	if rec.RouteName == nil || *rec.RouteName != "dashboard" {
		t.Fatalf("got route name %v, want dashboard", rec.RouteName)
	}
}

func TestARenderedViewIsRecordedWithItsMaskedData(t *testing.T) {
	client := newApp(t, enabled, hideSecrets)

	rec := recordOf(t, client, client.Get("/dashboard").AssertOK().AssertSee("Hi Taylor"))

	views := activitiesOf(rec, debugbar.ActivityViews)
	if len(views) != 1 {
		t.Fatalf("got %+v, want the dashboard view", rec.Activity)
	}
	data, _ := views[0].Value.(map[string]any)
	if views[0].Message != "dashboard" || views[0].Fields.Value("params") != "2" || data["user"] != "Taylor" || data["password"] != "••••••" {
		t.Fatalf("got %+v, want the view with 2 params and the password masked", views[0])
	}
}

func TestAProcessedJobIsRecordedAsAJobNamedAfterItsClass(t *testing.T) {
	client := newApp(t, enabled)

	err := event.Dispatch(client.Context(), failedShipJob)

	if err != nil {
		t.Fatal(err)
	}
	got := onlyRecord(t, client)
	if got.Kind != debugbar.KindJob || got.Method != "JOB" || got.URI != `App\Jobs\Ship` || got.Status != 1 {
		t.Errorf("got %s %s %s %d, want a failed job record named App\\Jobs\\Ship", got.Kind, got.Method, got.URI, got.Status)
	}
}

func TestAProcessedJobRecordsItsConnectionQueueAttemptAndOutcome(t *testing.T) {
	client := newApp(t, enabled)

	err := event.Dispatch(client.Context(), failedShipJob)

	if err != nil {
		t.Fatal(err)
	}
	want := debugbar.Pairs{{"id", "7"}, {"connection", "redis"}, {"queue", "high"}, {"attempt", "2"}, {"outcome", "failed"}}
	if got := onlyRecord(t, client).Details; !slices.Equal(got, want) {
		t.Errorf("got details %v, want %v", got, want)
	}
}

var failedShipJob = queue.JobProcessed{
	Job:      queue.JobInfo{ID: "7", Name: `App\Jobs\Ship`, Connection: "redis", Queue: "high", Attempt: 2},
	Outcome:  queue.Failed,
	Duration: 40 * time.Millisecond,
}

func TestTheSoftLimitMessageIsRecordedOnceWhenExcludedQueriesComeBeforeKeptOnes(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{
		"DEBUGBAR_QUERY_SOFT_LIMIT":    "0",
		"DEBUGBAR_QUERY_EXCLUDE_PATHS": "noisy_queries_test.go",
	}))

	rec := recordOf(t, client, client.Get("/mixed-queries").AssertNoContent())

	var limits []string
	for _, message := range rec.Messages {
		if strings.Contains(message.Message, "soft limit") {
			limits = append(limits, message.Message)
		}
	}
	if len(limits) != 1 || rec.QueriesExcluded != 3 || len(rec.Queries) != 2 {
		t.Errorf("got %d soft limit messages, %d excluded and %d kept queries, want 1, 3 and 2", len(limits), rec.QueriesExcluded, len(rec.Queries))
	}
}

func TestADisabledRouteCollectorDropsTheRouteAndItsName(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_DISABLED_COLLECTORS": "route"}))

	rec := recordOf(t, client, client.Get("/dashboard").AssertOK())

	if rec.Route != nil || rec.RouteName != nil {
		t.Errorf("got route %v and name %v, want neither", rec.Route, rec.RouteName)
	}
}

func TestTwoRequestsReadingTheSameRecordDoNotRace(t *testing.T) {
	client := newApp(t, enabled)
	client.Get("/page").AssertOK()
	local := client.WithIP("127.0.0.1")
	path := "/_debugbar/requests/" + strconv.FormatUint(onlyRecord(t, client).ID, 10)
	before := local.Get(path).AssertOK().JSON[debugbar.Record]()

	var group sync.WaitGroup
	for range 2 {
		group.Go(func() {
			for range 50 {
				local.Get(path).AssertOK()
			}
		})
	}
	group.Wait()

	if after := local.Get(path).AssertOK().JSON[debugbar.Record](); !reflect.DeepEqual(after, before) {
		t.Fatalf("got %+v, want the stored record unchanged by the reads: %+v", after, before)
	}
}

func TestTheExplainEndpointReturnsThePlanOfASQLiteQuery(t *testing.T) {
	client := newApp(t, enabled)
	rec := recordOf(t, client, client.Get("/work").AssertOK())

	local(client).Get("/_debugbar/requests/" + strconv.FormatUint(rec.ID, 10) + "/queries/0/explain").AssertOK().
		AssertJSON(map[string]any{"plan": []any{"SCAN CONSTANT ROW"}})
}

func TestTheExplainEndpointRefusesAQueryOfARecordWithExplainOff(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_EXPLAIN": "false"}))
	rec := recordOf(t, client, client.Get("/work").AssertOK())

	local(client).Get("/_debugbar/requests/"+strconv.FormatUint(rec.ID, 10)+"/queries/0/explain").AssertUnprocessable().
		AssertJSONPath("message", "This query can't be explained.")
}

func TestTheExplainEndpointDoesNotFindAnUnknownQuery(t *testing.T) {
	client := newApp(t, enabled)
	rec := recordOf(t, client, client.Get("/work").AssertOK())

	local(client).Get("/_debugbar/requests/" + strconv.FormatUint(rec.ID, 10) + "/queries/9/explain").AssertNotFound()
}
