package debugbar

import "testing"

func TestOnlyAShortCommandOfThisProcessIsRecorded(t *testing.T) {
	cases := map[string][]string{
		"users:import": {"app", "users:import", "--force"},
		"":             {"app"},
	}
	for _, skipped := range []string{"serve", "queue:work", "schedule:work", "debugbar:find", "--help"} {
		if got := commandOf([]string{"app", skipped}); got != "" {
			t.Errorf("commandOf(%q) = %q, want it skipped", skipped, got)
		}
	}
	for want, args := range cases {
		if got := commandOf(args); got != want {
			t.Errorf("commandOf(%q) = %q, want %q", args, got, want)
		}
	}
}
