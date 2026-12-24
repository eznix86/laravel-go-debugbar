package debugbar

import (
	"flag"
	"strings"
	"testing"
)

func TestTheSkillNamesEveryCommandAndFlag(t *testing.T) {
	for _, command := range New().commands() {
		if !strings.Contains(skill, "`"+command.Name()) && !strings.Contains(skill, "laravel "+command.Name()) {
			t.Errorf("the skill does not name %s", command.Name())
		}
		flagged, ok := command.(interface{ Flags(*flag.FlagSet) })
		if !ok {
			continue
		}
		flags := flag.NewFlagSet(command.Name(), flag.ContinueOnError)
		flagged.Flags(flags)
		flags.VisitAll(func(f *flag.Flag) {
			if !strings.Contains(skill, "--"+f.Name) {
				t.Errorf("the skill does not name --%s of %s", f.Name, command.Name())
			}
		})
	}
}

func TestAWatchedAnnotationIsPrintedOnceUntilItIsReopened(t *testing.T) {
	printed := map[uint64]bool{}
	pending := []Annotation{{ID: 1, Status: AnnotationPending}, {ID: 2, Status: AnnotationResolved}}

	first := unseenPending(printed, pending)

	if len(first) != 1 || first[0].ID != 1 {
		t.Fatalf("first read: got %+v, want only the pending annotation 1", first)
	}

	second := unseenPending(printed, pending)

	if len(second) != 0 {
		t.Fatalf("second read: got %+v, want nothing new", second)
	}

	unseenPending(printed, []Annotation{{ID: 1, Status: AnnotationResolved}})
	reopened := unseenPending(printed, []Annotation{{ID: 1, Status: AnnotationPending}})

	if len(reopened) != 1 || reopened[0].ID != 1 {
		t.Fatalf("after a reopen: got %+v, want annotation 1 again", reopened)
	}
}
