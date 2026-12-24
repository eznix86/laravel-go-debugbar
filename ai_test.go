package debugbar_test

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"iter"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/event"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

const (
	secretPrompt   = "PROMPT-SECRET"
	secretArgument = "ARGUMENT-SECRET"
	secretResult   = "RESULT-SECRET"
	secretOutput   = "OUTPUT-SECRET"
	configuredKey  = "configured-key-12345"
	secretQuestion = "QUESTION-SECRET"
	secretVoice    = "VOICE-SECRET"
	secretAudio    = "AUDIO-SECRET"
	secretAnswer   = "TRANSCRIPT-SECRET"
)

type scripted struct{}

func (scripted) Name() string                 { return "scripted" }
func (scripted) DefaultModel(ai.Model) string { return "scripted-1" }

func (scripted) GenerateText(_ context.Context, req ai.TextRequest) (ai.TextStep, error) {
	time.Sleep(15 * time.Millisecond)
	if req.Instructions == "broken" {
		return ai.TextStep{}, errors.New("401 unauthorized, key " + configuredKey + " and sk-live-abcdefgh1234 rejected")
	}
	tools := map[string][]string{"concierge": {"look_up", "forecast"}, "clumsy": {"explode"}, "boss": {"helper"}}[req.Instructions]
	for _, message := range req.Messages {
		if message.Role == ai.RoleTool {
			tools = nil
		}
	}
	step := ai.TextStep{
		Usage:        ai.Usage{InputTokens: 100, OutputTokens: 20, CacheReadTokens: 7, ReasoningTokens: 3},
		FinishReason: ai.FinishStop,
		Text:         secretOutput,
	}
	for _, name := range tools {
		step.Text, step.FinishReason = "", ai.FinishToolCalls
		step.ToolCalls = append(step.ToolCalls, ai.ToolCall{
			ID: "call_" + name, Name: name,
			Arguments: jsontext.Value(`{"prompt":"` + secretArgument + `"}`),
		})
	}

	return step, nil
}

func (s scripted) StreamText(ctx context.Context, req ai.TextRequest) iter.Seq2[ai.StreamChunk, error] {
	return func(yield func(ai.StreamChunk, error) bool) {
		step, err := s.GenerateText(ctx, req)
		if err != nil {
			yield(ai.StreamChunk{}, err)
			return
		}
		for _, call := range step.ToolCalls {
			if !yield(ai.StreamChunk{Kind: ai.ChunkToolCall, ToolCall: &call}, nil) {
				return
			}
		}
		yield(ai.StreamChunk{Kind: ai.ChunkFinish, Usage: &step.Usage, FinishReason: step.FinishReason}, nil)
	}
}

type subject struct {
	Prompt string `json:"prompt"`
}

var (
	lookUp = ai.Function("look_up", "Look something up.", func(ctx context.Context, in subject) (string, error) {
		time.Sleep(10 * time.Millisecond)
		rows, err := db.From(ctx).QueryContext(ctx, "select 1")
		if err != nil {
			return "", err
		}
		return secretResult + in.Prompt, rows.Close()
	})
	forecast = ai.Function("forecast", "Tell the weather.", func(context.Context, subject) (string, error) {
		time.Sleep(30 * time.Millisecond)
		return secretResult, nil
	})
	explode = ai.Function("explode", "Always fails.", func(context.Context, subject) (string, error) {
		return "", errors.New("the warehouse is closed")
	})
)

func advise(ctx context.Context, name string, tools ...ai.Tool) error {
	_, err := ai.Agent(name).Instructions(name).Tools(tools...).Prompt(secretPrompt).ToolConcurrency(2).Run(ctx)

	return err
}

func streamAdvice(ctx context.Context) error {
	stream := ai.Agent("concierge").Instructions("concierge").Tools(lookUp, forecast).Prompt(secretPrompt).Stream(ctx)
	for _, err := range stream.Events() {
		if err != nil {
			return err
		}
	}

	return nil
}

func aiRoutes(route *routing.Router, _ *config.Config) {
	handle := func(path string, run func(ctx context.Context) error) {
		route.Get(path, func(r *web.Request) *web.Response {
			if err := run(r); err != nil {
				return web.Fail(err)
			}
			return web.NoContent()
		})
	}
	handle("/concierge", func(ctx context.Context) error { return advise(ctx, "concierge", lookUp, forecast) })
	handle("/clumsy", func(ctx context.Context) error { return advise(ctx, "clumsy", explode) })
	handle("/two-runs", func(ctx context.Context) error {
		done := make(chan error)
		go func() { done <- advise(ctx, "clumsy", explode) }()
		return errors.Join(advise(ctx, "concierge", lookUp, forecast), <-done)
	})
	handle("/broken", func(ctx context.Context) error {
		if advise(ctx, "broken") == nil {
			return errors.New("the broken provider answered")
		}
		return nil
	})
	handle("/boss", func(ctx context.Context) error {
		return advise(ctx, "boss", ai.AgentTool("helper", "Ask a helper.", ai.Agent("helper")))
	})
	handle("/streamed", streamAdvice)
	handle("/embedded", func(ctx context.Context) error {
		_, err := ai.Embeddings(secretPrompt).Run(ctx)
		return err
	})
	handle("/embedded-pair", func(ctx context.Context) error {
		_, err := ai.Embeddings(secretPrompt, secretPrompt+"-2").Dimensions(8).Run(ctx)
		return err
	})
	handle("/classified", func(ctx context.Context) error {
		_, err := ai.Classify(secretPrompt).Boolean("urgent", secretQuestion).Boolean("spam", secretQuestion).Run(ctx)
		return err
	})
	handle("/classified-failing", func(ctx context.Context) error {
		_, _ = ai.Classify(secretPrompt).Boolean("urgent", secretQuestion).Boolean("spam", secretQuestion).Run(ctx)
		return nil
	})
	handle("/imaged-failing", func(ctx context.Context) error {
		_, _ = ai.Image(secretPrompt).Run(ctx)
		return nil
	})
	handle("/imaged", func(ctx context.Context) error {
		_, err := ai.Image(secretPrompt).Run(ctx)
		return err
	})
	handle("/spoken", func(ctx context.Context) error {
		_, err := ai.Audio(secretPrompt).Voice(secretVoice).Run(ctx)
		return err
	})
	handle("/transcribed", func(ctx context.Context) error {
		_, err := ai.Transcribe(ai.FromBytes([]byte(secretAudio), "audio/mpeg")).Run(ctx)
		return err
	})
	handle("/embedded-from-cache", func(ctx context.Context) error {
		return event.Dispatch(ctx, ai.EmbeddingsGenerated{InputCount: 3, CacheHits: 2, CacheMisses: 1})
	})
	handle("/transcribed-with-length", func(ctx context.Context) error {
		length := 65.5
		return event.Dispatch(ctx, ai.TranscriptionGenerated{Usage: ai.TranscriptionUsage{AudioSeconds: &length}})
	})
}

func newAIApp(t testing.TB) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Drivers:     []db.Driver{sqlite.Driver},
		Packages:    []laravel.Package{debugbar.New()},
		AIProviders: map[string]ai.TextProvider{"scripted": scripted{}},
		Routes:      laravel.Routes{Web: aiRoutes},
	}, enabled, laraveltest.Env(map[string]string{
		"DATABASE_URL":      "sqlite::memory:",
		"DEBUGBAR_STORAGE":  "memory",
		"AI_PROVIDER":       "scripted",
		"ANTHROPIC_API_KEY": configuredKey,
	}))
}

func ofKind(spans []debugbar.AISpan, kind debugbar.AIKind) []debugbar.AISpan {
	var found []debugbar.AISpan
	for _, span := range spans {
		if span.Kind == kind {
			found = append(found, span)
		}
	}

	return found
}

func named(t testing.TB, spans []debugbar.AISpan, name string) debugbar.AISpan {
	t.Helper()
	for _, span := range spans {
		if span.Name == name {
			return span
		}
	}
	t.Fatalf("no %s entry in %+v", name, spans)

	return debugbar.AISpan{}
}

func aiOf(t testing.TB, client *laraveltest.Client, path string) debugbar.Record {
	t.Helper()

	return recordOf(t, client, client.Get(path).AssertStatus(204))
}

func TestARunRecordsItsModelAndToolCallsWithTokensAndDurations(t *testing.T) {
	record := aiOf(t, newAIApp(t), "/concierge")
	spans := record.AI

	runs, models, tools := ofKind(spans, debugbar.AIAgent), ofKind(spans, debugbar.AIModel), ofKind(spans, debugbar.AITool)
	if len(runs) != 1 || len(models) != 2 || len(tools) != 2 {
		t.Fatalf("got %d runs, %d model calls, %d tool calls", len(runs), len(models), len(tools))
	}
	run := runs[0]
	if run.Name != "concierge" || run.Provider != "scripted" || run.Model != "scripted-1" || run.Error != nil || *run.FinishReason != "natural" {
		t.Fatalf("got run %+v", run)
	}
	if want := (debugbar.AIUsage{InputTokens: 200, OutputTokens: 40, CachedTokens: 14, ReasoningTokens: 6}); *run.Usage != want {
		t.Fatalf("got run usage %+v, want %+v", *run.Usage, want)
	}
	for _, span := range spans {
		if span.DurationMS == nil || *span.DurationMS < 9 {
			t.Errorf("%s has no measured duration: %+v", span.Name, span)
		}
	}
	for _, child := range append(models, tools...) {
		if child.Parent == nil || spans[*child.Parent].Kind != debugbar.AIAgent {
			t.Errorf("%s is not under the run", child.Name)
		}
	}
	if len(record.Queries) != 1 {
		t.Errorf("got %d queries, want the one the tool made", len(record.Queries))
	}
}

func TestParallelRunsKeepTheirOwnToolsAndAFailedToolIsOneEntry(t *testing.T) {
	spans := aiOf(t, newAIApp(t), "/two-runs").AI

	if runs := ofKind(spans, debugbar.AIAgent); len(runs) != 2 {
		t.Fatalf("got %d runs: %+v", len(runs), spans)
	}
	for name, run := range map[string]string{"look_up": "concierge", "forecast": "concierge", "explode": "clumsy"} {
		if got := spans[*named(t, spans, name).Parent].Name; got != run {
			t.Errorf("%s is under %s, want %s", name, got, run)
		}
	}
	var failed []string
	for _, span := range spans {
		if span.Error != nil {
			failed = append(failed, span.Name+": "+*span.Error)
		}
	}
	if len(failed) != 1 || !strings.HasPrefix(failed[0], "explode: ") || !strings.Contains(failed[0], "the warehouse is closed") {
		t.Fatalf("got failures %v, want only explode", failed)
	}
}

func TestNoPromptOutputArgumentOrResultReachesTheRecord(t *testing.T) {
	client := newAIApp(t)
	aitest.FakeEmbeddings(client)
	for _, path := range []string{"/concierge", "/clumsy", "/boss", "/streamed", "/embedded"} {
		spans := aiOf(t, client, path).AI
		if len(spans) == 0 {
			t.Fatalf("%s recorded no AI activity", path)
		}
		stored, err := json.Marshal(spans)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{secretPrompt, secretArgument, secretResult, secretOutput} {
			if strings.Contains(string(stored), secret) {
				t.Errorf("%s stored %s: %s", path, secret, stored)
			}
		}
	}
}

func TestAFailedRunIsMarkedWithTheProviderErrorWithoutItsAPIKeys(t *testing.T) {
	spans := aiOf(t, newAIApp(t), "/broken").AI

	if len(spans) != 2 {
		t.Fatalf("got %+v, want the run and its model call", spans)
	}
	for _, span := range spans {
		if span.Error == nil || !strings.Contains(*span.Error, "401 unauthorized") || span.DurationMS == nil {
			t.Fatalf("got %+v, want a failed, timed entry", span)
		}
		if strings.Contains(*span.Error, configuredKey) || strings.Contains(*span.Error, "sk-live") {
			t.Errorf("an API key is stored: %s", *span.Error)
		}
	}
}

func TestASubAgentRunNestsUnderTheToolCallThatStartedIt(t *testing.T) {
	spans := aiOf(t, newAIApp(t), "/boss").AI

	for _, span := range ofKind(spans, debugbar.AIAgent) {
		if span.Name != "helper" {
			continue
		}
		if span.Parent == nil || spans[*span.Parent].Kind != debugbar.AITool {
			t.Fatalf("the helper run is not under a tool call: %+v", spans)
		}
		return
	}
	t.Fatalf("no helper run in %+v", spans)
}

func TestAStreamedRunIsRecordedLikeAnyOther(t *testing.T) {
	spans := aiOf(t, newAIApp(t), "/streamed").AI

	if len(ofKind(spans, debugbar.AIAgent)) != 1 || len(ofKind(spans, debugbar.AIModel)) != 2 || len(ofKind(spans, debugbar.AITool)) != 2 {
		t.Fatalf("got %+v", spans)
	}
	for _, span := range spans {
		if span.DurationMS == nil || span.Error != nil {
			t.Errorf("got %+v, want a timed entry without error", span)
		}
	}
}

func TestEmbeddingsShowAsOneEntryWithTheirProviderAndModel(t *testing.T) {
	client := newAIApp(t)
	aitest.FakeEmbeddings(client)

	spans := aiOf(t, client, "/embedded").AI

	if len(spans) != 1 || spans[0].Kind != debugbar.AIEmbeddings || spans[0].Name != "Embeddings" ||
		spans[0].Provider == "" || spans[0].Model == "" || spans[0].DurationMS == nil {
		t.Fatalf("got %+v", spans)
	}
}

func TestAnEmbeddingsCallRecordsItsInputsAndDimensions(t *testing.T) {
	client := newAIApp(t)
	aitest.FakeEmbeddings(client)

	spans := aiOf(t, client, "/embedded-pair").AI

	if len(spans) != 1 || spans[0].Kind != debugbar.AIEmbeddings || spans[0].Provider == "" || spans[0].Model == "" || spans[0].DurationMS == nil {
		t.Fatalf("got %+v", spans)
	}
	if got, want := spans[0].Details, (&debugbar.AIDetails{Inputs: 2, Dimensions: 8, CacheMisses: 2}); got == nil || *got != *want {
		t.Fatalf("got details %+v, want %+v", got, want)
	}
}

func TestAClassificationRecordsItsQuestionCount(t *testing.T) {
	client := newAIApp(t)
	aitest.FakeClassification(client).Respond(aitest.NewClassificationReply().Boolean("urgent", 0.9).Boolean("spam", 0.1))

	spans := aiOf(t, client, "/classified").AI

	if len(spans) != 1 || spans[0].Kind != debugbar.AIClassification || spans[0].Provider == "" || spans[0].Model == "" || spans[0].DurationMS == nil {
		t.Fatalf("got %+v", spans)
	}
	if got, want := spans[0].Details, (&debugbar.AIDetails{Questions: 2}); got == nil || *got != *want {
		t.Fatalf("got details %+v, want %+v", got, want)
	}
}

func TestAnImageCallRecordsHowManyImagesCameBack(t *testing.T) {
	client := newAIApp(t)
	aitest.FakeImages(client).Respond([]byte("png"))

	spans := aiOf(t, client, "/imaged").AI

	if len(spans) != 1 || spans[0].Kind != debugbar.AIImage || spans[0].Provider == "" || spans[0].Model == "" || spans[0].DurationMS == nil {
		t.Fatalf("got %+v", spans)
	}
	if got, want := spans[0].Details, (&debugbar.AIDetails{Images: 1}); got == nil || *got != *want {
		t.Fatalf("got details %+v, want %+v", got, want)
	}
}

func TestAnAudioCallRecordsItsMimeTypeAndSize(t *testing.T) {
	client := newAIApp(t)
	aitest.FakeAudio(client).RespondWithMime([]byte("12345"), "audio/mpeg")

	spans := aiOf(t, client, "/spoken").AI

	if len(spans) != 1 || spans[0].Kind != debugbar.AIAudio || spans[0].Provider == "" || spans[0].Model == "" || spans[0].DurationMS == nil {
		t.Fatalf("got %+v", spans)
	}
	if got, want := spans[0].Details, (&debugbar.AIDetails{MimeType: "audio/mpeg", Bytes: 5}); got == nil || *got != *want {
		t.Fatalf("got details %+v, want %+v", got, want)
	}
}

func TestATranscriptionCallRecordsItsSegmentCount(t *testing.T) {
	client := newAIApp(t)
	aitest.FakeTranscriptions(client).RespondSegments(secretAnswer, ai.TranscriptionSegment{}, ai.TranscriptionSegment{})

	spans := aiOf(t, client, "/transcribed").AI

	if len(spans) != 1 || spans[0].Kind != debugbar.AITranscription || spans[0].Provider == "" || spans[0].Model == "" || spans[0].DurationMS == nil {
		t.Fatalf("got %+v", spans)
	}
	if got, want := spans[0].Details, (&debugbar.AIDetails{Segments: 2}); got == nil || *got != *want {
		t.Fatalf("got details %+v, want %+v", got, want)
	}
}

func TestEmbeddingsRecordHowManyInputsCameFromTheCache(t *testing.T) {
	client := newAIApp(t)

	spans := aiOf(t, client, "/embedded-from-cache").AI

	if len(spans) != 1 || spans[0].Details == nil || *spans[0].Details != (debugbar.AIDetails{Inputs: 3, CacheHits: 2, CacheMisses: 1}) {
		t.Fatalf("got %+v", spans)
	}
}

func TestATranscriptionRecordsTheLengthOfItsAudio(t *testing.T) {
	client := newAIApp(t)

	spans := aiOf(t, client, "/transcribed-with-length").AI

	if len(spans) != 1 || spans[0].Details == nil || *spans[0].Details != (debugbar.AIDetails{AudioSeconds: 65.5}) {
		t.Fatalf("got %+v", spans)
	}
}

func TestAFailedClassificationKeepsItsErrorAndQuestionCount(t *testing.T) {
	client := newAIApp(t)
	aitest.FakeClassification(client).Respond(errors.New("classifier offline"))

	spans := aiOf(t, client, "/classified-failing").AI

	if len(spans) != 1 || spans[0].Error == nil || !strings.Contains(*spans[0].Error, "classifier offline") {
		t.Fatalf("got %+v", spans)
	}
	if got, want := spans[0].Details, (&debugbar.AIDetails{Questions: 2}); got == nil || *got != *want {
		t.Fatalf("got details %+v, want %+v", got, want)
	}
}

func TestAFailedImageKeepsItsErrorAndHasNoDetails(t *testing.T) {
	client := newAIApp(t)
	aitest.FakeImages(client).RespondErr(errors.New("image service offline"))

	spans := aiOf(t, client, "/imaged-failing").AI

	if len(spans) != 1 || spans[0].Error == nil || !strings.Contains(*spans[0].Error, "image service offline") || spans[0].Details != nil {
		t.Fatalf("got %+v", spans)
	}
}

func TestNoPromptQuestionVoiceAudioOrTranscriptOfAMediaCallReachesTheRecord(t *testing.T) {
	client := newAIApp(t)
	aitest.FakeEmbeddings(client)
	aitest.FakeClassification(client).Respond(aitest.NewClassificationReply().Boolean("urgent", 0.9).Boolean("spam", 0.1))
	aitest.FakeImages(client).Respond([]byte("png"))
	aitest.FakeAudio(client).Respond([]byte("mp3"))
	aitest.FakeTranscriptions(client).Respond(secretAnswer)

	for _, path := range []string{"/embedded-pair", "/classified", "/imaged", "/spoken", "/transcribed"} {
		stored, err := json.Marshal(aiOf(t, client, path).AI)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{secretPrompt, secretQuestion, secretVoice, secretAudio, secretAnswer} {
			if strings.Contains(string(stored), secret) {
				t.Errorf("%s stored %s: %s", path, secret, stored)
			}
		}
	}
}

func TestARecordStoredBeforeAIActivityWasCollectedStillLoads(t *testing.T) {
	client := storedRecord(t, 1, `{"id":1,"kind":"request","activity":[]}`)

	client.WithIP("127.0.0.1").Get("/_debugbar/requests/1").AssertOK().AssertJSONCount("ai", 0)
}
