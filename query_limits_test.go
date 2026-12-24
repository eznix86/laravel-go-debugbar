package debugbar_test

import (
	"strings"
	"testing"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

func limitMessages(rec debugbar.Record) []string {
	var limits []string
	for _, message := range rec.Messages {
		if message.Target == "debugbar" {
			limits = append(limits, message.Message)
		}
	}

	return limits
}

func TestTheHardLimitDropsLaterQueriesAndSaysSoOnce(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_QUERY_HARD_LIMIT": "1"}))

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	limits := limitMessages(rec)
	if len(rec.Queries) != 1 || rec.QueriesExcluded != 1 {
		t.Errorf("got %d kept and %d excluded queries, want 1 and 1", len(rec.Queries), rec.QueriesExcluded)
	}
	if len(limits) != 1 || limits[0] != "The query hard limit of 1 was reached. Later queries are not recorded." {
		t.Errorf("got messages %q, want the hard limit message once", limits)
	}
}

func TestTheSoftLimitKeepsLaterQueriesWithoutABacktrace(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_QUERY_SOFT_LIMIT": "1"}))

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	limits := limitMessages(rec)
	if len(rec.Queries) != 2 || rec.QueriesExcluded != 0 {
		t.Fatalf("got %d kept and %d excluded queries, want 2 and 0", len(rec.Queries), rec.QueriesExcluded)
	}
	if first, second := rec.Queries[0], rec.Queries[1]; len(first.Backtrace) == 0 || first.Origin == nil || len(second.Backtrace) != 0 || second.Origin != nil {
		t.Errorf("got backtraces %q and %q, want one on the first query only", first.Backtrace, second.Backtrace)
	}
	if len(limits) != 1 || limits[0] != "The query soft limit of 1 was reached. Later queries have no backtrace." {
		t.Errorf("got messages %q, want the soft limit message once", limits)
	}
}

func TestAnExcludedPathCountsItsQueriesWithoutListingThem(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_QUERY_EXCLUDE_PATHS": "helpers_test.go"}))

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	if len(rec.Queries) != 0 || rec.QueriesExcluded != 2 || len(limitMessages(rec)) != 0 {
		t.Errorf("got %d kept and %d excluded queries and messages %q, want 0, 2 and none", len(rec.Queries), rec.QueriesExcluded, limitMessages(rec))
	}
}

func TestAQueryWithPlaceholdersHidesItsBindingsAndCannotBeRunAgain(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/bound").AssertNoContent())

	query := rec.Queries[0]
	if query.SQL != "select ?" || !query.BindingsHidden || len(query.Bindings) != 0 || query.Runnable || !query.Explainable {
		t.Errorf("got %+v, want hidden bindings, not runnable, explainable", query)
	}
}

func TestAQueryWithoutPlaceholdersCanBeRunAgain(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	if query := rec.Queries[0]; query.BindingsHidden || !query.Runnable {
		t.Errorf("got %+v, want visible bindings and runnable", query)
	}
}

func TestTurningTheBacktraceOffLeavesQueriesWithoutOneOrAnOrigin(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_BACKTRACE": "false"}))

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	if query := rec.Queries[0]; len(query.Backtrace) != 0 || query.Origin != nil || !strings.HasPrefix(query.Location, "helpers_test.go:") {
		t.Errorf("got %+v, want no backtrace, no origin and a location", query)
	}
}

func TestTheBacktraceKeepsOnlyTheConfiguredNumberOfFrames(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_BACKTRACE_FRAMES": "1"}))

	rec := recordOf(t, client, client.Get("/work").AssertOK())

	if got := rec.Queries[0].Backtrace; len(got) != 1 || !strings.HasPrefix(got[0], "helpers_test.go:") {
		t.Errorf("got backtrace %q, want one frame in helpers_test.go", got)
	}
}
