package debugbar_test

import (
	"context"
	"iter"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/ai"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

type held struct{ entered, release chan struct{} }

func (held) Name() string                 { return "held" }
func (held) DefaultModel(ai.Model) string { return "held-1" }

func (h held) GenerateText(_ context.Context, req ai.TextRequest) (ai.TextStep, error) {
	if req.Instructions == "late" {
		h.entered <- struct{}{}
		<-h.release
	}

	return ai.TextStep{Text: "done", FinishReason: ai.FinishStop}, nil
}

func (held) StreamText(context.Context, ai.TextRequest) iter.Seq2[ai.StreamChunk, error] { return nil }

func TestAnAgentThatOutlivesItsStoredRequestDoesNotPanic(t *testing.T) {
	provider := held{entered: make(chan struct{}), release: make(chan struct{})}
	run := func(ctx context.Context, name string) error {
		_, err := ai.Agent(name).Instructions(name).Use(debugbar.AI()).Prompt("go").Run(ctx)
		return err
	}
	var kept context.Context
	finished := make(chan any)
	client := laraveltest.New(t, laravel.Options{
		Packages:    []laravel.Package{debugbar.New()},
		AIProviders: map[string]ai.TextProvider{"held": provider},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/background", func(r *web.Request) *web.Response {
				kept = context.WithoutCancel(r)
				if err := run(r, "first"); err != nil {
					return web.Fail(err)
				}
				go func() {
					defer func() { finished <- recover() }()
					if err := run(kept, "late"); err != nil {
						t.Error(err)
					}
				}()
				<-provider.entered
				return web.NoContent()
			})
		}},
	}, enabled, laraveltest.Env(map[string]string{"DEBUGBAR_STORAGE": "memory", "AI_PROVIDER": "held"}))

	client.Get("/background").AssertStatus(204)
	if err := run(kept, "after"); err != nil {
		t.Fatal(err)
	}
	close(provider.release)

	if panicked := <-finished; panicked != nil {
		t.Fatalf("the late agent panicked: %v", panicked)
	}
}
