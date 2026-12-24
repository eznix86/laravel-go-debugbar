package debugbar_test

import (
	"context"
	"slices"
	"sync"
	"testing"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

func TestARecordSavedByAnotherProcessWhilePruningStaysInTheIndex(t *testing.T) {
	ctx := context.Background()
	directory := t.TempDir()
	pruner := &debugbar.FileStorage{Directory: directory}
	writer := &debugbar.FileStorage{Directory: directory}
	const saved = 300

	var writing sync.WaitGroup
	stop := make(chan struct{})
	writing.Go(func() {
		for id := uint64(1000); id < 1000+saved; id++ {
			if err := writer.Save(ctx, &debugbar.Record{ID: id}); err != nil {
				t.Error(err)
			}
		}
	})
	var pruning sync.WaitGroup
	pruning.Go(func() {
		for id := uint64(1); ; id++ {
			select {
			case <-stop:
				return
			default:
			}
			if err := pruner.Save(ctx, &debugbar.Record{ID: id}); err != nil {
				t.Error(err)
				return
			}
			if err := pruner.Prune(ctx, 10000, 1000); err != nil {
				t.Error(err)
				return
			}
		}
	})
	writing.Wait()
	close(stop)
	pruning.Wait()

	summaries, err := pruner.Summaries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	listed := slices.DeleteFunc(summaries, func(s debugbar.Summary) bool { return s.ID < 1000 })
	if len(listed) != saved {
		t.Fatalf("got %d records listed, want %d", len(listed), saved)
	}
}
