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
	InputTokens      uint64 `json:"input_tokens"`
	OutputTokens     uint64 `json:"output_tokens"`
	CachedTokens     uint64 `json:"cached_tokens"`
	CacheWriteTokens uint64 `json:"cache_write_tokens"`
	ReasoningTokens  uint64 `json:"reasoning_tokens"`
}

// AIDetails is what a non-agent AI call reports about itself. A field that is
// zero is left out.
type AIDetails struct {
	Inputs       int     `json:"inputs,omitempty"`
	Dimensions   int     `json:"dimensions,omitempty"`
	CacheHits    int     `json:"cache_hits,omitempty"`
	CacheMisses  int     `json:"cache_misses,omitempty"`
	Questions    int     `json:"questions,omitempty"`
	Images       int     `json:"images,omitempty"`
	MimeType     string  `json:"mime_type,omitempty"`
	Bytes        int     `json:"bytes,omitempty"`
	Segments     int     `json:"segments,omitempty"`
	AudioSeconds float64 `json:"audio_seconds,omitempty"`
}

func (d *AIDetails) orNil() *AIDetails {
	if d == nil || *d == (AIDetails{}) {
		return nil
	}

	return d
}

// AISpan is one agent run, model call, tool call or other AI request. Parent
// is the index in Record.AI of the run or tool that started it. Content is only
// kept for agents that use [AI].
type AISpan struct {
	Kind         AIKind     `json:"kind"`
	Name         string     `json:"name"`
	Provider     string     `json:"provider"`
	Model        string     `json:"model"`
	StartMS      float64    `json:"start_ms"`
	DurationMS   *float64   `json:"duration_ms"`
	Parent       *int       `json:"parent"`
	Usage        *AIUsage   `json:"usage"`
	FinishReason *string    `json:"finish_reason"`
	Error        *string    `json:"error"`
	Details      *AIDetails `json:"details,omitempty"`
	Content      *AIContent `json:"content,omitempty"`
	Failovers    []string   `json:"failovers"`
	Approvals    []string   `json:"approvals"`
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
	shown map[string]int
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
			c.ai.shown = map[string]int{}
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
			t.media(r, mediaCall{
				Kind: AIEmbeddings, Name: "Embeddings", Provider: e.Provider, Model: e.Model, Took: e.Duration,
				Usage: usageOf(e.Usage),
				Details: &AIDetails{
					Inputs: e.InputCount, Dimensions: e.Dimensions, CacheHits: e.CacheHits, CacheMisses: e.CacheMisses,
				},
			})
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.EmbeddingsFailed) {
			t.media(r, mediaCall{
				Kind: AIEmbeddings, Name: "Embeddings", Provider: e.Provider, Model: e.Model, Took: e.Duration,
				Failure: aiError(ctx, e.Err), Details: &AIDetails{Inputs: e.InputCount},
			})
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.Classified) {
			t.media(r, mediaCall{
				Kind: AIClassification, Name: "Classification", Provider: e.Provider, Model: e.Model, Took: e.Duration,
				Usage: usageOf(e.Usage), Details: &AIDetails{Questions: e.QuestionCount},
			})
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.ClassificationFailed) {
			t.media(r, mediaCall{
				Kind: AIClassification, Name: "Classification", Provider: e.Provider, Model: e.Model, Took: e.Duration,
				Failure: aiError(ctx, e.Err), Details: &AIDetails{Questions: e.QuestionCount},
			})
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.ImageGenerated) {
			t.media(r, mediaCall{
				Kind: AIImage, Name: "Image", Provider: e.Provider, Model: e.Model, Took: e.Duration,
				Usage: usageOf(e.Usage.Usage), Details: &AIDetails{Images: e.ImageCount},
			})
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.ImageFailed) {
			t.media(r, mediaCall{
				Kind: AIImage, Name: "Image", Provider: e.Provider, Model: e.Model, Took: e.Duration,
				Failure: aiError(ctx, e.Err),
			})
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.AudioGenerated) {
			t.media(r, mediaCall{
				Kind: AIAudio, Name: "Audio", Provider: e.Provider, Model: e.Model, Took: e.Duration,
				Usage: usageOf(e.Usage), Details: &AIDetails{MimeType: e.MimeType, Bytes: e.ByteLen},
			})
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.AudioFailed) {
			t.media(r, mediaCall{
				Kind: AIAudio, Name: "Audio", Provider: e.Provider, Model: e.Model, Took: e.Duration,
				Failure: aiError(ctx, e.Err),
			})
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.TranscriptionGenerated) {
			details := &AIDetails{Segments: e.SegmentCount}
			if e.Usage.AudioSeconds != nil {
				details.AudioSeconds = *e.Usage.AudioSeconds
			}
			t.media(r, mediaCall{
				Kind: AITranscription, Name: "Transcription", Provider: e.Provider, Model: e.Model, Took: e.Duration,
				Usage: usageOf(e.Usage.Usage), Details: details,
			})
		}),
		aiListener(d, func(ctx context.Context, r *recorder, t *aiTrace, e ai.TranscriptionFailed) {
			t.media(r, mediaCall{
				Kind: AITranscription, Name: "Transcription", Provider: e.Provider, Model: e.Model, Took: e.Duration,
				Failure: aiError(ctx, e.Err),
			})
		}),
	}
}

type mediaCall struct {
	Kind     AIKind
	Name     string
	Provider string
	Model    string
	Took     time.Duration
	Usage    *AIUsage
	Failure  *string
	Details  *AIDetails
}

func (t *aiTrace) media(r *recorder, call mediaCall) {
	t.add(AISpan{
		Kind: call.Kind, Name: call.Name, Provider: call.Provider, Model: call.Model,
		StartMS: r.since(time.Now().Add(-call.Took)), DurationMS: ptr(milliseconds(call.Took)),
		Usage: call.Usage, Error: call.Failure, Details: call.Details.orNil(),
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

func runFinished(_ context.Context, r *recorder, t *aiTrace, e ai.Prompted) {
	index := t.run(e.InvocationID)
	if index < 0 {
		return
	}
	run := &t.spans[index]
	run.Provider, run.Model = e.Provider, e.Model
	run.DurationMS = ptr(milliseconds(e.Duration))
	run.Usage = usageOf(e.Usage)
	run.FinishReason = optional(words(string(e.StoppedBy)))
	if e.AwaitingApproval && run.Parent != nil {
		tool := &t.spans[*run.Parent]
		tool.DurationMS = ptr(max(r.since(time.Now())-tool.StartMS, 0))
	}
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

func stepStarted(ctx context.Context, r *recorder, t *aiTrace, e ai.StepStarting) {
	run := t.run(e.InvocationID)
	if run >= 0 {
		if previous, ok := t.step(e.InvocationID); ok && previous.Error != nil && previous.Provider != e.Provider {
			t.spans[run].Failovers = append(t.spans[run].Failovers,
				previous.Provider+" → "+e.Provider+": "+*previous.Error)
		}
	}
	index := t.add(AISpan{
		Kind: AIModel, Name: e.Model, Provider: e.Provider, Model: e.Model,
		StartMS: r.since(time.Now()),
	}, run)
	t.steps[e.InvocationID] = index
	if pending := pendingStepFrom(ctx); pending != nil {
		pending.attach(t, e.InvocationID, index)
	}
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
		CachedTokens: u.CacheReadTokens, CacheWriteTokens: u.CacheWriteTokens, ReasoningTokens: u.ReasoningTokens,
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
	return cut(maskText(text, keys), longestError)
}

func cut(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}

	return text
}

func maskText(text string, keys []string) string {
	for _, key := range keys {
		if len(key) >= 4 {
			text = strings.ReplaceAll(text, key, mask)
		}
	}
	text = namedSecret.ReplaceAllString(text, "${1}"+mask)

	return shapedSecret.ReplaceAllString(text, mask)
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
