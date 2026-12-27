package debugbar

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"

	"go.laravel.com/ai"
)

const longestContent = 10000

// AIEntry is one labelled piece of what an AI call sent or got back.
type AIEntry struct {
	Label string `json:"label"`
	Value any    `json:"value"`
}

// AIContent is what a model or tool call sent and got back. Earlier counts the
// messages of the run that an earlier model call already showed.
type AIContent struct {
	Earlier int       `json:"earlier,omitempty"`
	Input   []AIEntry `json:"input"`
	Output  []AIEntry `json:"output"`
}

// AI returns the middleware that records what each model and tool call of an agent sent and got back.
func AI() ai.Middleware {
	return ai.Middleware{Step: recordStep, Tool: recordTool}
}

type pendingStepKey struct{}

type pendingStep struct {
	instructions []AIEntry
	messages     [][]AIEntry
	invocation   string
	settled      *AIContent
	spans        []int
}

func pendingStepFrom(ctx context.Context) *pendingStep {
	pending, _ := ctx.Value(pendingStepKey{}).(*pendingStep)

	return pending
}

func (p *pendingStep) attach(t *aiTrace, invocation string, span int) {
	if p.invocation != "" && p.invocation != invocation {
		return
	}
	if p.settled == nil {
		p.invocation = invocation
		p.settled = p.firstContent(t, invocation)
	}
	content := *p.settled
	content.Output = []AIEntry{}
	t.spans[span].Content = &content
	p.spans = append(p.spans, span)
}

func (p *pendingStep) firstContent(t *aiTrace, invocation string) *AIContent {
	shown, started := t.shown[invocation]
	earlier := min(shown, len(p.messages))
	input := []AIEntry{}
	if !started {
		input = append(input, p.instructions...)
	}
	for _, entries := range p.messages[earlier:] {
		input = append(input, entries...)
	}
	t.shown[invocation] = len(p.messages)

	return &AIContent{Earlier: earlier, Input: input}
}

func (p *pendingStep) finish(t *aiTrace, output []AIEntry, succeeded bool) {
	if len(p.spans) == 0 {
		return
	}
	t.spans[p.spans[len(p.spans)-1]].Content.Output = output
	if succeeded {
		t.shown[p.invocation] = len(p.messages) + 1
	}
}

func recordStep(ctx context.Context, step *ai.PendingStep, next ai.NextStep) (ai.StepOutcome, error) {
	rec := current(ctx)
	if rec == nil || !rec.active.Load() {
		return next(ctx, step)
	}
	clean := newCleaner(ctx)
	pending := &pendingStep{}
	if step.Instructions != "" {
		pending.instructions = []AIEntry{{Label: "Instructions", Value: clean.text(step.Instructions)}}
	}
	for _, message := range step.Messages {
		pending.messages = append(pending.messages, clean.message(message))
	}

	outcome, err := next(context.WithValue(ctx, pendingStepKey{}, pending), step)

	output := []AIEntry{}
	if err == nil {
		output = clean.answer(outcome.Step)
	}
	rec.collect(func(c *collected) {
		if c.ai.shown != nil {
			pending.finish(&c.ai, output, err == nil)
		}
	})

	return outcome, err
}

func recordTool(ctx context.Context, call ai.ToolCall, next ai.NextTool) (ai.ToolResult, error) {
	rec := current(ctx)
	tool, running := ai.ToolContextFrom(ctx)
	if rec == nil || !rec.active.Load() || !running {
		return next(ctx, call)
	}
	clean := newCleaner(ctx)
	input := []AIEntry{{Label: "Arguments", Value: clean.raw(call.Arguments)}}

	result, err := next(ctx, call)

	output := []AIEntry{}
	if err == nil && result.Output != nil {
		output = append(output, AIEntry{Label: "Result", Value: clean.raw(result.Output)})
	}
	rec.collect(func(c *collected) {
		if index, ok := c.ai.tools[aiCall{tool.InvocationID, tool.CallID}]; ok {
			c.ai.spans[index].Content = &AIContent{Input: input, Output: output}
		}
	})

	return result, err
}

type cleaner struct {
	secret func(key string) bool
	keys   []string
}

func newCleaner(ctx context.Context) cleaner {
	bar := installed(ctx)
	if bar == nil {
		bar = &Debugbar{}
	}

	return cleaner{secret: bar.cfg.masksField, keys: configuredKeys(ctx)}
}

func (c cleaner) text(text string) string {
	return cut(maskText(text, c.keys), longestContent)
}

func (c cleaner) value(value any) any {
	return c.strings(maskWhere(value, c.secret))
}

func (c cleaner) strings(value any) any {
	switch value := value.(type) {
	case string:
		return c.text(value)
	case map[string]any:
		for key, inner := range value {
			value[key] = c.strings(inner)
		}
	case []any:
		for i, inner := range value {
			value[i] = c.strings(inner)
		}
	}

	return value
}

func (c cleaner) raw(encoded jsontext.Value) any {
	var value any
	if json.Unmarshal(encoded, &value) != nil {
		return c.text(string(encoded))
	}
	if text, ok := value.(string); ok {
		return c.written(text)
	}

	return c.value(value)
}

func (c cleaner) written(text string) any {
	var value any
	if json.Unmarshal([]byte(text), &value) == nil {
		switch value.(type) {
		case map[string]any, []any:
			return c.value(value)
		}
	}

	return c.text(text)
}

func (c cleaner) message(message ai.Message) []AIEntry {
	var entries []AIEntry
	for _, part := range message.Parts {
		switch {
		case part.Kind == ai.PartText:
			entries = append(entries, AIEntry{Label: roleLabel(message.Role), Value: c.written(part.Text)})
		case part.Kind == ai.PartAttachment && part.Attachment != nil:
			entries = append(entries, AIEntry{Label: "Attachment", Value: c.text(part.Attachment.MediaType)})
		case part.Kind == ai.PartToolResult && part.ToolResult != nil:
			entries = append(entries, AIEntry{Label: "Tool result: " + part.ToolResult.Name, Value: c.raw(part.ToolResult.Output)})
		}
	}

	return entries
}

func (c cleaner) answer(step ai.Step) []AIEntry {
	entries := []AIEntry{}
	if step.Reasoning != "" {
		entries = append(entries, AIEntry{Label: "Reasoning", Value: c.text(step.Reasoning)})
	}
	if step.Text != "" {
		entries = append(entries, AIEntry{Label: "Answer", Value: c.written(step.Text)})
	}
	for _, call := range step.ToolCalls {
		entries = append(entries, AIEntry{Label: "Tool call: " + call.Name, Value: c.raw(call.Arguments)})
	}

	return entries
}

func roleLabel(role ai.Role) string {
	switch role {
	case ai.RoleAssistant:
		return "Assistant"
	case ai.RoleSystem:
		return "System"
	}

	return "User"
}
