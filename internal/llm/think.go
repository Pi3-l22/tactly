package llm

import (
	"context"
	"regexp"
	"strings"
)

// Reasoning models served through OpenAI-compatible gateways (DeepSeek R1,
// QwQ, many Ollama models…) often inline their chain of thought as
// <think>…</think>. It must never reach the user or the output guard.
var thinkBlock = regexp.MustCompile(`(?is)<(think|thinking|reasoning)>.*?</(think|thinking|reasoning)>`)

// StripThinking removes inline reasoning blocks, including an unterminated
// leading block.
func StripThinking(text string) string {
	text = thinkBlock.ReplaceAllString(text, "")
	trimmed := strings.TrimSpace(text)
	lower := strings.ToLower(trimmed)
	for _, open := range []string{"<think>", "<thinking>", "<reasoning>"} {
		if strings.HasPrefix(lower, open) {
			return ""
		}
	}
	// A dangling close tag means the gateway dropped the opening tag.
	for _, closing := range []string{"</think>", "</thinking>", "</reasoning>"} {
		if index := strings.LastIndex(strings.ToLower(text), closing); index >= 0 {
			text = text[index+len(closing):]
		}
	}
	return strings.TrimSpace(text)
}

type thinkStripper struct{ inner Client }

func (s *thinkStripper) Complete(ctx context.Context, request Request) (Response, error) {
	response, err := s.inner.Complete(ctx, request)
	response.Text = StripThinking(response.Text)
	return response, err
}

func (s *thinkStripper) ListModels(ctx context.Context) ([]Model, error) {
	return s.inner.ListModels(ctx)
}

func (s *thinkStripper) Stream(ctx context.Context, request Request, onDelta DeltaFunc) (Response, error) {
	filter := &thinkFilter{emit: onDelta}
	response, err := s.inner.Stream(ctx, request, filter.write)
	filter.finish()
	response.Text = StripThinking(response.Text)
	return response, err
}

// thinkFilter hides a leading reasoning block from streamed deltas.
type thinkFilter struct {
	emit    DeltaFunc
	buffer  strings.Builder
	state   int // 0 undecided, 1 inside think, 2 passthrough
	started bool
}

func (f *thinkFilter) write(delta string) {
	switch f.state {
	case 2:
		f.out(delta)
		return
	case 0:
		f.buffer.WriteString(delta)
		head := strings.ToLower(strings.TrimLeft(f.buffer.String(), " \t\r\n"))
		if head == "" {
			return
		}
		for _, open := range []string{"<think>", "<thinking>", "<reasoning>"} {
			if strings.HasPrefix(head, open) {
				f.state = 1
				f.scanThink()
				return
			}
			if strings.HasPrefix(open, head) {
				return // still a possible prefix; keep buffering
			}
		}
		f.state = 2
		pending := f.buffer.String()
		f.buffer.Reset()
		f.out(pending)
	case 1:
		f.buffer.WriteString(delta)
		f.scanThink()
	}
}

func (f *thinkFilter) scanThink() {
	text := f.buffer.String()
	lower := strings.ToLower(text)
	for _, closing := range []string{"</think>", "</thinking>", "</reasoning>"} {
		if index := strings.Index(lower, closing); index >= 0 {
			rest := strings.TrimLeft(text[index+len(closing):], " \t\r\n")
			f.buffer.Reset()
			f.state = 2
			if rest != "" {
				f.out(rest)
			}
			return
		}
	}
}

func (f *thinkFilter) out(text string) {
	if f.emit == nil || text == "" {
		return
	}
	if !f.started {
		text = strings.TrimLeft(text, " \t\r\n")
		if text == "" {
			return
		}
		f.started = true
	}
	f.emit(text)
}

func (f *thinkFilter) finish() {
	if f.state == 0 && f.buffer.Len() > 0 {
		f.out(f.buffer.String())
		f.buffer.Reset()
	}
}
