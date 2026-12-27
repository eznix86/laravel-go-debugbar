package debugbar_test

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	laravel "go.laravel.com"
	"go.laravel.com/ai"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

const (
	orderQuestion = "Where is my order?"
	orderAnswer   = "It is on its way."
	maskedValue   = "••••••"
)

type chatty struct{}

func (chatty) Name() string                 { return "chatty" }
func (chatty) DefaultModel(ai.Model) string { return "chatty-1" }

func (chatty) GenerateText(_ context.Context, req ai.TextRequest) (ai.TextStep, error) {
	step := ai.TextStep{
		Usage:        ai.Usage{InputTokens: 10, OutputTokens: 2, CacheReadTokens: 3, CacheWriteTokens: 4},
		FinishReason: ai.FinishStop,
		Text:         orderAnswer,
	}
	for _, message := range req.Messages {
		if message.Role == ai.RoleTool {
			return step, nil
		}
	}
	calls := map[string]ai.ToolCall{
		"orders": {ID: "call_orders", Name: "fetch_order", Arguments: jsontext.Value(`{"order":7,"api_key":"hunter2","customer":{"profile":[{"token":"abc"}]}}`)},
		"clumsy": {ID: "call_clumsy", Name: "explode", Arguments: jsontext.Value(`{"prompt":"now"}`)},
		"boss":   {ID: "call_boss", Name: "helper", Arguments: jsontext.Value(`{"prompt":"Ask the warehouse"}`)},
	}
	if call, ok := calls[req.Instructions]; ok {
		step.Reasoning, step.Text, step.FinishReason = "Check the order first.", "", ai.FinishToolCalls
		step.ToolCalls = []ai.ToolCall{call}
	}

	return step, nil
}

func (c chatty) StreamText(ctx context.Context, req ai.TextRequest) iter.Seq2[ai.StreamChunk, error] {
	return func(yield func(ai.StreamChunk, error) bool) {
		step, err := c.GenerateText(ctx, req)
		if err != nil {
			yield(ai.StreamChunk{}, err)
			return
		}
		chunks := []ai.StreamChunk{}
		if step.Reasoning != "" {
			chunks = append(chunks, ai.StreamChunk{Kind: ai.ChunkReasoningDelta, Delta: step.Reasoning})
		}
		if step.Text != "" {
			chunks = append(chunks, ai.StreamChunk{Kind: ai.ChunkTextDelta, Delta: step.Text})
		}
		for _, call := range step.ToolCalls {
			chunks = append(chunks, ai.StreamChunk{Kind: ai.ChunkToolCall, ToolCall: &call})
		}
		chunks = append(chunks, ai.StreamChunk{Kind: ai.ChunkFinish, Usage: &step.Usage, FinishReason: step.FinishReason})
		for _, chunk := range chunks {
			if !yield(chunk, nil) {
				return
			}
		}
	}
}

type orderQuery struct {
	Order    int            `json:"order"`
	APIKey   string         `json:"api_key"`
	Customer map[string]any `json:"customer"`
}

type orderStatus struct {
	Status string `json:"status"`
	Token  string `json:"token"`
	Note   string `json:"note"`
}

var fetchOrder = ai.Function("fetch_order", "Fetch an order.", func(context.Context, orderQuery) (orderStatus, error) {
	return orderStatus{Status: "shipped", Token: "tok-secret", Note: "ask sk-live-abcdefgh1234"}, nil
})

func recorded(name string, tools ...ai.Tool) ai.Pending[string] {
	return ai.Agent(name).Instructions(name).Tools(tools...).Use(debugbar.AI()).Prompt(orderQuestion)
}

func contentRoutes(route *routing.Router, _ *config.Config) {
	handle := func(path string, pending func() ai.Pending[string]) {
		route.Get(path, func(r *web.Request) *web.Response {
			if _, err := pending().Run(r); err != nil {
				return web.Fail(err)
			}
			return web.NoContent()
		})
	}
	handle("/orders", func() ai.Pending[string] { return recorded("orders", fetchOrder) })
	handle("/clumsy", func() ai.Pending[string] { return recorded("clumsy", explode) })
	handle("/boss", func() ai.Pending[string] {
		return recorded("boss", ai.AgentTool("helper", "Ask a helper.", ai.Agent("helper").Use(debugbar.AI())))
	})
	handle("/gated", func() ai.Pending[string] {
		helper := ai.Agent("helper").Instructions("orders").Tools(fetchOrder.NeedsApproval()).Use(debugbar.AI())
		return recorded("boss", ai.AgentTool("helper", "Ask a helper.", helper))
	})
	handle("/plain", func() ai.Pending[string] {
		return ai.Agent("orders").Instructions("orders").Tools(fetchOrder).Prompt(orderQuestion)
	})
	handle("/leaky", func() ai.Pending[string] {
		return ai.Agent("leaky").Use(debugbar.AI()).Prompt("use " + configuredKey + " and sk-live-abcdefgh1234")
	})
	handle("/written", func() ai.Pending[string] {
		return ai.Agent("written").Use(debugbar.AI()).Prompt(`{"order":7,"token":"abc"}`)
	})
	handle("/long", func() ai.Pending[string] {
		return ai.Agent("long").Use(debugbar.AI()).Prompt(strings.Repeat("é", 10001))
	})
	handle("/attached", func() ai.Pending[string] {
		return ai.Agent("attached").Use(debugbar.AI()).Prompt(orderQuestion).Attach(ai.FromBytes([]byte("PNG-BYTES"), "image/png"))
	})
	route.Get("/streamed", func(r *web.Request) *web.Response {
		stream := recorded("orders", fetchOrder).Stream(r)
		for _, err := range stream.Events() {
			if err != nil {
				return web.Fail(err)
			}
		}
		return web.NoContent()
	})
}

func newContentApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages:    []laravel.Package{debugbar.New()},
		AIProviders: map[string]ai.TextProvider{"chatty": chatty{}},
		Routes:      laravel.Routes{Web: contentRoutes},
	}, append([]laraveltest.Option{enabled, laraveltest.Env(map[string]string{
		"DEBUGBAR_STORAGE":  "memory",
		"AI_PROVIDER":       "chatty",
		"ANTHROPIC_API_KEY": configuredKey,
	})}, with...)...)
}

func contents(spans []debugbar.AISpan, kind debugbar.AIKind) []debugbar.AIContent {
	var found []debugbar.AIContent
	for _, span := range ofKind(spans, kind) {
		if span.Content != nil {
			found = append(found, *span.Content)
		}
	}

	return found
}

func labels(entries []debugbar.AIEntry) []string {
	found := []string{}
	for _, entry := range entries {
		found = append(found, entry.Label)
	}

	return found
}

func valueOf(t testing.TB, entries []debugbar.AIEntry, label string) any {
	t.Helper()
	for _, entry := range entries {
		if entry.Label == label {
			return entry.Value
		}
	}
	t.Fatalf("no %q in %+v", label, entries)

	return nil
}

func modelsUnder(spans []debugbar.AISpan, run string) []debugbar.AIContent {
	var found []debugbar.AIContent
	for _, span := range ofKind(spans, debugbar.AIModel) {
		if span.Content != nil && spans[*span.Parent].Name == run {
			found = append(found, *span.Content)
		}
	}

	return found
}

func TestAToolRecordsItsArgumentsAndItsResult(t *testing.T) {
	spans := aiOf(t, newContentApp(t, hideSecrets), "/orders").AI

	tool := contents(spans, debugbar.AITool)

	want := map[string]any{"status": "shipped", "token": maskedValue, "note": "ask " + maskedValue}
	if len(tool) != 1 || !slices.Equal(labels(tool[0].Input), []string{"Arguments"}) || !slices.Equal(labels(tool[0].Output), []string{"Result"}) {
		t.Fatalf("got %+v", tool)
	}
	if got := valueOf(t, tool[0].Output, "Result"); !jsonEqual(got, want) {
		t.Fatalf("got result %v, want %v", got, want)
	}
}

func TestTheFirstModelCallShowsTheInstructionsAndThePrompt(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/orders").AI

	models := contents(spans, debugbar.AIModel)

	first := models[0]
	if first.Earlier != 0 || !slices.Equal(labels(first.Input), []string{"Instructions", "User"}) {
		t.Fatalf("got %+v", first)
	}
	if valueOf(t, first.Input, "Instructions") != "orders" || valueOf(t, first.Input, "User") != orderQuestion {
		t.Fatalf("got %+v", first.Input)
	}
}

func TestTheSecondModelCallShowsOnlyWhatIsNewAndHowManyMessagesCameBefore(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/orders").AI

	models := contents(spans, debugbar.AIModel)

	second := models[1]
	if len(models) != 2 || second.Earlier != 2 || !slices.Equal(labels(second.Input), []string{"Tool result: fetch_order"}) {
		t.Fatalf("got %+v", models)
	}
}

func TestAModelCallRecordsItsReasoningToolCallsAndAnswer(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/orders").AI

	models := contents(spans, debugbar.AIModel)

	if !slices.Equal(labels(models[0].Output), []string{"Reasoning", "Tool call: fetch_order"}) {
		t.Fatalf("got %+v", models[0].Output)
	}
	if !slices.Equal(labels(models[1].Output), []string{"Answer"}) || valueOf(t, models[1].Output, "Answer") != orderAnswer {
		t.Fatalf("got %+v", models[1].Output)
	}
}

func TestASubAgentPausedForApprovalEndsItsToolCallWithoutAResult(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/gated").AI

	tools := ofKind(spans, debugbar.AITool)
	if len(tools) != 1 || tools[0].DurationMS == nil || tools[0].Error != nil || tools[0].Content == nil {
		t.Fatalf("got %+v, want one ended sub-agent call", spans)
	}
	if got := labels(tools[0].Content.Output); len(got) != 0 {
		t.Fatalf("got output %v, want none", got)
	}
	for _, run := range ofKind(spans, debugbar.AIAgent) {
		if !slices.Equal(run.Approvals, []string{"fetch_order"}) {
			t.Errorf("%s lists approvals %v", run.Name, run.Approvals)
		}
	}
}

func TestANestedAgentKeepsItsContentApartFromItsCaller(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/boss").AI

	boss, helper := modelsUnder(spans, "boss"), modelsUnder(spans, "helper")

	if len(boss) != 2 || len(helper) != 1 {
		t.Fatalf("got %d boss and %d helper model calls", len(boss), len(helper))
	}
	if !slices.Equal(labels(boss[0].Input), []string{"Instructions", "User"}) || !slices.Equal(labels(helper[0].Input), []string{"User"}) {
		t.Fatalf("got boss %+v and helper %+v", boss[0].Input, helper[0].Input)
	}
	if valueOf(t, helper[0].Input, "User") != "Ask the warehouse" || boss[1].Earlier != 2 {
		t.Fatalf("got boss %+v and helper %+v", boss[1], helper[0])
	}
}

func TestAFailedToolKeepsItsArgumentsAndHasNoResult(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/clumsy").AI

	tool := named(t, spans, "explode")

	if tool.Error == nil || tool.Content == nil || !slices.Equal(labels(tool.Content.Input), []string{"Arguments"}) || len(tool.Content.Output) != 0 {
		t.Fatalf("got %+v", tool)
	}
}

func TestAStreamedRunRecordsTheSameContentAsASyncOne(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/streamed").AI

	models, tool := contents(spans, debugbar.AIModel), contents(spans, debugbar.AITool)

	if len(models) != 2 || len(tool) != 1 {
		t.Fatalf("got %d model and %d tool contents", len(models), len(tool))
	}
	if !slices.Equal(labels(models[0].Output), []string{"Reasoning", "Tool call: fetch_order"}) || valueOf(t, models[1].Output, "Answer") != orderAnswer || models[1].Earlier != 2 {
		t.Fatalf("got %+v", models)
	}
}

func TestAKeyThatTheBarMasksIsMaskedAtAnyDepthOfAToolArgument(t *testing.T) {
	spans := aiOf(t, newContentApp(t, hideSecrets), "/orders").AI

	arguments := valueOf(t, contents(spans, debugbar.AITool)[0].Input, "Arguments")

	want := map[string]any{"order": float64(7), "api_key": maskedValue, "customer": map[string]any{"profile": []any{map[string]any{"token": maskedValue}}}}
	if !jsonEqual(arguments, want) {
		t.Fatalf("got %v, want %v", arguments, want)
	}
}

func TestAnAPIKeyInThePromptIsMasked(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/leaky").AI

	prompt := valueOf(t, contents(spans, debugbar.AIModel)[0].Input, "User")

	if prompt != "use "+maskedValue+" and "+maskedValue {
		t.Fatalf("got %q", prompt)
	}
}

func TestAKeyInATextThatIsJSONIsMasked(t *testing.T) {
	spans := aiOf(t, newContentApp(t, hideSecrets), "/written").AI

	prompt := valueOf(t, contents(spans, debugbar.AIModel)[0].Input, "User")

	if want := map[string]any{"order": float64(7), "token": maskedValue}; !jsonEqual(prompt, want) {
		t.Fatalf("got %v, want %v", prompt, want)
	}
}

func TestATextOverTenThousandCharactersIsCutOnCharactersNotBytes(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/long").AI

	prompt := valueOf(t, contents(spans, debugbar.AIModel)[0].Input, "User").(string)

	if want := strings.Repeat("é", 10000) + "…"; prompt != want || !utf8.ValidString(prompt) {
		t.Fatalf("got %d characters", utf8.RuneCountInString(prompt))
	}
}

func TestAnAttachmentIsStoredAsItsTypeOnly(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/attached").AI

	input := contents(spans, debugbar.AIModel)[0].Input

	stored, _ := json.Marshal(spans)
	if !slices.Equal(labels(input), []string{"User", "Attachment"}) || valueOf(t, input, "Attachment") != "image/png" {
		t.Fatalf("got %+v", input)
	}
	if strings.Contains(string(stored), "PNG-BYTES") || strings.Contains(string(stored), "UE5HLUJZVEVT") {
		t.Fatalf("the attachment bytes are stored: %s", stored)
	}
}

func TestWithoutTheMiddlewareNothingIsStoredUnderContent(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/plain").AI

	stored, _ := json.Marshal(spans)

	if len(spans) == 0 || strings.Contains(string(stored), `"content"`) {
		t.Fatalf("got %s", stored)
	}
}

func TestTheToolMiddlewareOutsideARecordedRequestOnlyCallsTheNextLayer(t *testing.T) {
	want := ai.ToolResult{CallID: "call_1", Name: "fetch_order", Output: jsontext.Value(`"done"`)}
	next := func(context.Context, ai.ToolCall) (ai.ToolResult, error) { return want, nil }

	got, err := debugbar.AI().Tool(context.Background(), ai.ToolCall{ID: "call_1", Name: "fetch_order"}, next)

	if err != nil || got.CallID != want.CallID || string(got.Output) != string(want.Output) {
		t.Fatalf("got %+v and %v", got, err)
	}
}

func TestTheStepMiddlewareOutsideARecordedRequestOnlyCallsTheNextLayer(t *testing.T) {
	failure := errors.New("provider down")
	next := func(context.Context, *ai.PendingStep) (ai.StepOutcome, error) { return ai.StepOutcome{}, failure }

	_, err := debugbar.AI().Step(context.Background(), &ai.PendingStep{Instructions: "orders"}, next)

	if !errors.Is(err, failure) {
		t.Fatalf("got %v", err)
	}
}

func TestCacheWriteTokensAreRecordedOnTheModelCallAndTheRun(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/plain").AI

	model, run := ofKind(spans, debugbar.AIModel)[0], ofKind(spans, debugbar.AIAgent)[0]

	if model.Usage.CacheWriteTokens != 4 || run.Usage.CacheWriteTokens != 8 {
		t.Fatalf("got model %+v and run %+v", model.Usage, run.Usage)
	}
}

func jsonEqual(a, b any) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)

	return string(left) == string(right)
}

func TestAToolShowsItsArgumentsAndResultInFullByDefaultButNotAnAPIKeyInAText(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/orders").AI

	tool := contents(spans, debugbar.AITool)[0]

	wantArguments := map[string]any{"order": float64(7), "api_key": "hunter2", "customer": map[string]any{"profile": []any{map[string]any{"token": "abc"}}}}
	wantResult := map[string]any{"status": "shipped", "token": "tok-secret", "note": "ask " + maskedValue}
	if got := valueOf(t, tool.Input, "Arguments"); !jsonEqual(got, wantArguments) {
		t.Fatalf("got arguments %v, want %v", got, wantArguments)
	}
	if got := valueOf(t, tool.Output, "Result"); !jsonEqual(got, wantResult) {
		t.Fatalf("got result %v, want %v", got, wantResult)
	}
}

func TestATextThatIsJSONShowsItsTokenByDefault(t *testing.T) {
	spans := aiOf(t, newContentApp(t), "/written").AI

	prompt := valueOf(t, contents(spans, debugbar.AIModel)[0].Input, "User")

	if want := map[string]any{"order": float64(7), "token": "abc"}; !jsonEqual(prompt, want) {
		t.Fatalf("got %v, want %v", prompt, want)
	}
}

func TestANameInDebugbarMaskedHidesAToolArgumentWhileSecretsAreShown(t *testing.T) {
	masked := laraveltest.Env(map[string]string{"DEBUGBAR_MASKED": "api_key"})
	spans := aiOf(t, newContentApp(t, masked), "/orders").AI

	arguments := valueOf(t, contents(spans, debugbar.AITool)[0].Input, "Arguments")

	want := map[string]any{"order": float64(7), "api_key": maskedValue, "customer": map[string]any{"profile": []any{map[string]any{"token": "abc"}}}}
	if !jsonEqual(arguments, want) {
		t.Fatalf("got %v, want %v", arguments, want)
	}
}

func TestAnAPIKeyInThePromptIsMaskedWhenSecretsAreHidden(t *testing.T) {
	spans := aiOf(t, newContentApp(t, hideSecrets), "/leaky").AI

	prompt := valueOf(t, contents(spans, debugbar.AIModel)[0].Input, "User")

	if prompt != "use "+maskedValue+" and "+maskedValue {
		t.Fatalf("got %q", prompt)
	}
}
