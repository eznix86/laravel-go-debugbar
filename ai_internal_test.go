package debugbar

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/laraveltest"
)

func TestARunInsideACommandIsPartOfTheCommandRecord(t *testing.T) {
	bar := New(func(cfg *Config) { cfg.Enabled, cfg.StorageDriver = true, "memory" })
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{bar}})
	aitest.New(client).Respond(aitest.Text("Done."))
	bar.command = "orders:advise"

	if _, err := ai.Prompt("Advise").Run(client.Context()); err != nil {
		t.Fatal(err)
	}
	bar.finishCommand(client.Context(), Pairs{{"exit_code", "0"}})

	record, err := bar.history.Latest(client.Context())
	if err != nil || record == nil {
		t.Fatalf("no command record: %v", err)
	}
	if record.URI != "orders:advise" || len(record.AI) != 2 || record.AI[0].Kind != AIAgent {
		t.Fatalf("got %s with %+v", record.URI, record.AI)
	}
}
