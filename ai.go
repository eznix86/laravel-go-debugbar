package debugbar

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/ai"
	"go.laravel.com/config"
)

// AIKind is what one AI entry of a record stands for.
type AIKind string

const (
	AIAgent          AIKind = "agent"
	AIModel          AIKind = "model"
	AITool           AIKind = "tool"
	AIEmbeddings     AIKind = "embeddings"
	AIClassification AIKind = "classification"
	AIImage          AIKind = "image"
	AIAudio          AIKind = "audio"
	AITranscription  AIKind = "transcription"
)

// AIUsage is the tokens a call reported. Cached and reasoning tokens are part
// of the input and output tokens.
type AIUsage struct {
	InputTokens     uint64 `json:"input_tokens"`
	OutputTokens    uint64 `json:"output_tokens"`
	CachedTokens    uint64 `json:"cached_tokens"`
	ReasoningTokens uint64 `json:"reasoning_tokens"`
}

// AISpan is one agent run, model call, tool call or other AI request. Parent
// is the index in Record.AI of the run or tool that started it. No prompt,
// output, tool argument or tool result is kept.
type AISpan struct {
	Kind         AIKind   `json:"kind"`
	Name         string   `json:"name"`
	Provider     string   `json:"provider"`
	Model        string   `json:"model"`
	StartMS      float64  `json:"start_ms"`
	DurationMS   *float64 `json:"duration_ms"`
	Parent       *int     `json:"parent"`
	Usage        *AIUsage `json:"usage"`
	FinishReason *string  `json:"finish_reason"`
	Error        *string  `json:"error"`
	Failovers    []string `json:"failovers"`
	Approvals    []string `json:"approvals"`
}

const (
	longestError  = 500
	unfinishedRun = "The run did not finish"
)

type aiCall struct{ invocation, call string }

type aiTrace struct {
	spans []AISpan
	runs  map[string]int
	steps map[string]int
	tools map[aiCall]int
}

func (t *aiTrace) add(span AISpan, parent int) int {
	if parent >= 0 {
		span.Parent = &parent
	}
	span.Failovers, span.Approvals = orEmpty(span.Failovers), orEmpty(span.Approvals)
	t.spans = append(t.spans, span)

	return len(t.spans) - 1
}

func (t *aiTrace) run(invocation string) int {
	if index, ok := t.runs[invocation]; ok {
		return index
	}

	return -1
}

func (t *aiTrace) step(invocation string) (*AISpan, bool) {
	index, ok := t.steps[invocation]
	if !ok {
		return nil, false
	}

	return &t.spans[index], true
}

func (d *Debugbar) trace(ctx context.Context, add func(r *recorder, t *aiTrace)) error {
	rec := d.recorderFor(ctx)
	if rec == nil || !rec.active.Load() {
		return nil
	}
	rec.collect(func(c *collected) {
		if c.ai.runs == nil {
			c.ai.runs, c.ai.steps, c.ai.tools = map[string]int{}, map[string]int{}, map[aiCall]int{}
		}
		add(rec, &c.ai)
	})

	return nil
}

func aiListener[E any](d *Debugbar, add func(ctx context.Context, r *recorder, t *aiTrace, e E)) laravel.Listener {
	return laravel.ListenAtDispatch(func(ctx context.Context, e E) error {
		return d.trace(ctx, func(r *recorder, t *aiTrace) { add(ctx, r, t, e) })
	})
}

func (d *Debugbar) aiListeners() []laravel.Listener {
	return []laravel.Listener{
		aiListener(d, runStarted),
		aiListener(d, runFinished),
		aiListener(d, runFailed),
		aiListener(d, stepStarted),
		aiListener(d, stepFinished),
		aiListener(d, providerFailed),
		aiListener(d, toolStarted),
		aiListener(d, toolFinished),
		aiListener(d, toolFailed),
		aiListener(d, approvalRequested),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.EmbeddingsGenerated) {
			t.media(r, AIEmbeddings, "Embeddings", e.Provider, e.Model, e.Duration, usageOf(e.Usage), nil)
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.EmbeddingsFailed) {
			t.media(r, AIEmbeddings, "Embeddings", e.Provider, e.Model, e.Duration, nil, aiError(ctx, e.Err))
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.Classified) {
			t.media(r, AIClassification, "Classification", e.Provider, e.Model, e.Duration, usageOf(e.Usage), nil)
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.ClassificationFailed) {
			t.media(r, AIClassification, "Classification", e.Provider, e.Model, e.Duration, nil, aiError(ctx, e.Err))
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.ImageGenerated) {
			t.media(r, AIImage, "Image", e.Provider, e.Model, e.Duration, usageOf(e.Usage.Usage), nil)
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.ImageFailed) {
			t.media(r, AIImage, "Image", e.Provider, e.Model, e.Duration, nil, aiError(ctx, e.Err))
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.AudioGenerated) {
			t.media(r, AIAudio, "Audio", e.Provider, e.Model, e.Duration, usageOf(e.Usage), nil)
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.AudioFailed) {
			t.media(r, AIAudio, "Audio", e.Provider, e.Model, e.Duration, nil, aiError(ctx, e.Err))
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.TranscriptionGenerated) {
			t.media(r, AITranscription, "Transcription", e.Provider, e.Model, e.Duration, usageOf(e.Usage.Usage), nil)
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.TranscriptionFailed) {
			t.media(r, AITranscription, "Transcription", e.Provider, e.Model, e.Duration, nil, aiError(ctx, e.Err))
		}),
	}
}

func (t *aiTrace) media(r *recorder, kind AIKind, name, provider, model string, took time.Duration, usage *AIUsage, failure *string) {
	t.add(AISpan{
		Kind: kind, Name: name, Provider: provider, Model: model,
		StartMS: r.since(time.Now().Add(-took)), DurationMS: ptr(milliseconds(took)),
		Usage: usage, Error: failure,
	}, -1)
}

func runStarted(ctx context.Context, r *recorder, t *aiTrace, e ai.Prompting) {
	parent := -1
	if tool, ok := ai.ToolContextFrom(ctx); ok {
		if index, ok := t.tools[aiCall{tool.InvocationID, tool.CallID}]; ok {
			parent = index
		}
	}
	t.runs[e.InvocationID] = t.add(AISpan{
		Kind: AIAgent, Name: shortName(e.Agent), Provider: e.Provider, Model: e.Model,
		StartMS: r.since(time.Now()),
	}, parent)
}

func runFinished(_ context.Context, _ *recorder, t *aiTrace, e ai.Prompted) {
	index := t.run(e.InvocationID)
	if index < 0 {
		return
	}
	run := &t.spans[index]
	run.Provider, run.Model = e.Provider, e.Model
	run.DurationMS = ptr(milliseconds(e.Duration))
	run.Usage = usageOf(e.Usage)
	run.FinishReason = optional(words(string(e.StoppedBy)))
}

func runFailed(ctx context.Context, _ *recorder, t *aiTrace, e ai.PromptFailed) {
	index := t.run(e.InvocationID)
	if index < 0 {
		return
	}
	run := &t.spans[index]
	run.DurationMS = ptr(milliseconds(e.Duration))
	run.Usage = usageOf(e.Usage)
	run.Error = aiError(ctx, e.Err)
}

func stepStarted(_ context.Context, r *recorder, t *aiTrace, e ai.StepStarting) {
	run := t.run(e.InvocationID)
	if run >= 0 {
		if previous, ok := t.step(e.InvocationID); ok && previous.Error != nil && previous.Provider != e.Provider {
			t.spans[run].Failovers = append(t.spans[run].Failovers,
				previous.Provider+" → "+e.Provider+": "+*previous.Error)
		}
	}
	t.steps[e.InvocationID] = t.add(AISpan{
		Kind: AIModel, Name: e.Model, Provider: e.Provider, Model: e.Model,
		StartMS: r.since(time.Now()),
	}, run)
}

func stepFinished(_ context.Context, _ *recorder, t *aiTrace, e ai.StepFinished) {
	step, ok := t.step(e.InvocationID)
	if !ok {
		return
	}
	step.Name, step.Provider, step.Model = e.Model, e.Provider, e.Model
	step.DurationMS = ptr(milliseconds(e.Duration))
	step.Usage = usageOf(e.Usage)
	step.FinishReason = optional(words(string(e.FinishReason)))
}

func providerFailed(ctx context.Context, r *recorder, t *aiTrace, e ai.ProviderFailed) {
	step, ok := t.step(e.InvocationID)
	if !ok {
		return
	}
	step.DurationMS = ptr(max(r.since(time.Now())-step.StartMS, 0))
	step.Error = aiError(ctx, e.Err)
}

func toolStarted(_ context.Context, r *recorder, t *aiTrace, e ai.ToolCalling) {
	t.tools[aiCall{e.InvocationID, e.CallID}] = t.add(AISpan{
		Kind: AITool, Name: e.Tool, StartMS: r.since(time.Now()),
	}, t.run(e.InvocationID))
}

func toolFinished(_ context.Context, _ *recorder, t *aiTrace, e ai.ToolCalled) {
	if index, ok := t.tools[aiCall{e.InvocationID, e.CallID}]; ok {
		t.spans[index].DurationMS = ptr(milliseconds(e.Duration))
	}
}

func toolFailed(ctx context.Context, _ *recorder, t *aiTrace, e ai.ToolFailed) {
	if index, ok := t.tools[aiCall{e.InvocationID, e.CallID}]; ok {
		t.spans[index].DurationMS = ptr(milliseconds(e.Duration))
		t.spans[index].Error = aiError(ctx, e.Err)
	}
}

func approvalRequested(_ context.Context, _ *recorder, t *aiTrace, e ai.ApprovalRequested) {
	index := t.run(e.InvocationID)
	if index < 0 {
		return
	}
	for _, approval := range e.Approvals {
		t.spans[index].Approvals = append(t.spans[index].Approvals, approval.ToolName)
	}
}

func (t *aiTrace) finish(now float64) []AISpan {
	for i := range t.spans {
		if span := &t.spans[i]; span.Kind == AIAgent && span.DurationMS == nil && span.Error == nil {
			span.DurationMS = ptr(max(now-span.StartMS, 0))
			span.Error = ptr(unfinishedRun)
		}
	}

	return orEmpty(t.spans)
}

func usageOf(u ai.Usage) *AIUsage {
	usage := AIUsage{
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
		CachedTokens: u.CacheReadTokens, ReasoningTokens: u.ReasoningTokens,
	}
	if usage == (AIUsage{}) {
		return nil
	}

	return &usage
}

func words(value string) string {
	return strings.ReplaceAll(value, "_", " ")
}

func shortName(agent string) string {
	return agent[strings.LastIndexByte(agent, '.')+1:]
}

func aiError(ctx context.Context, err error) *string {
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*ai.InvalidOutputError](err); ok {
		return ptr("ai: invalid structured output")
	}

	return ptr(scrub(err.Error(), configuredKeys(ctx)))
}

var (
	namedSecret  = regexp.MustCompile(`(?i)\b(bearer\s+|[a-z_-]*(?:key|token|secret|password)=)[^\s"'&,;]+`)
	shapedSecret = regexp.MustCompile(`\b(?:(?:sk|pk|rk|xai)-[A-Za-z0-9_\-]{8,}|AIza[A-Za-z0-9_\-]{8,})`)
)

func scrub(text string, keys []string) string {
	for _, key := range keys {
		if len(key) >= 4 {
			text = strings.ReplaceAll(text, key, mask)
		}
	}
	text = namedSecret.ReplaceAllString(text, "${1}"+mask)
	text = shapedSecret.ReplaceAllString(text, mask)
	if runes := []rune(text); len(runes) > longestError {
		text = string(runes[:longestError]) + "…"
	}

	return text
}

func configuredKeys(ctx context.Context) []string {
	encoded, err := json.Marshal(config.From(ctx).AI)
	if err != nil {
		return nil
	}
	var values any
	if json.Unmarshal(encoded, &values) != nil {
		return nil
	}

	return secretsOf(values)
}

func secretsOf(value any) []string {
	var found []string
	switch value := value.(type) {
	case map[string]any:
		for name, inner := range value {
			lower := strings.ToLower(name)
			text, isText := inner.(string)
			if isText && slices.ContainsFunc(secretNames, func(secret string) bool { return secret != "url" && strings.Contains(lower, secret) }) {
				found = append(found, text)
				continue
			}
			found = append(found, secretsOf(inner)...)
		}
	case []any:
		for _, inner := range value {
			found = append(found, secretsOf(inner)...)
		}
	}

	return found
}
