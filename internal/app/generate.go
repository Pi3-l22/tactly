package app

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/guard"
	"github.com/Pi3-l22/tactly/internal/id"
	"github.com/Pi3-l22/tactly/internal/learning"
	"github.com/Pi3-l22/tactly/internal/llm"
	"github.com/Pi3-l22/tactly/internal/prompt"
)

// GenerateRequest asks for a generation. Exactly one input form is used:
// Text (a new input message), SourceMessageID (retry from an existing input
// message) or RegenerateMessageID (add candidates to an existing result).
type GenerateRequest struct {
	StreamID            string        `json:"streamID"`
	ContactID           string        `json:"contactID"`
	Mode                domain.Mode   `json:"mode"`
	Text                string        `json:"text"`
	Context             string        `json:"context"`
	StyleID             string        `json:"styleID"`
	Length              domain.Length `json:"length"`
	CustomMin           int           `json:"customMin"`
	CustomMax           int           `json:"customMax"`
	Candidates          int           `json:"candidates"`
	ProviderID          string        `json:"providerID"`
	Model               string        `json:"model"`
	SourceMessageID     string        `json:"sourceMessageID"`
	RegenerateMessageID string        `json:"regenerateMessageID"`
}

// GenerateResult is returned when a generation finishes.
type GenerateResult struct {
	StreamID string          `json:"streamID"`
	Input    *domain.Message `json:"input,omitempty"`
	Output   domain.Message  `json:"output"`
}

// Event is a streaming progress notification.
type Event struct {
	Type     string          `json:"type"` // input, delta, candidate, done, error
	StreamID string          `json:"streamID"`
	Index    int             `json:"index"`
	Delta    string          `json:"delta,omitempty"`
	Text     string          `json:"text,omitempty"`
	Message  *domain.Message `json:"message,omitempty"`
	Result   *GenerateResult `json:"result,omitempty"`
	Error    *apperr.Error   `json:"error,omitempty"`
}

// Sink receives events. It must not block for long.
type Sink func(Event)

func (a *App) registerStream(streamID string, cancel context.CancelFunc) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return apperr.New(apperr.Cancelled)
	}
	if _, exists := a.streams[streamID]; exists {
		return apperr.Newf(apperr.Conflict, "stream id is already in use")
	}
	if len(a.streams) >= MaxConcurrentGenerations {
		return apperr.New(apperr.Busy)
	}
	a.streams[streamID] = cancel
	return nil
}

func (a *App) unregisterStream(streamID string) {
	a.mu.Lock()
	delete(a.streams, streamID)
	a.mu.Unlock()
}

// Cancel stops a running generation. Unknown IDs are ignored.
func (a *App) Cancel(streamID string) {
	a.mu.Lock()
	cancel := a.streams[streamID]
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

type plan struct {
	request  GenerateRequest
	settings domain.Settings
	contact  *domain.Contact
	style    domain.Style
	source   string // text the model works on
	context  string
	input    *domain.Message // input message (new or existing)
	existing *domain.Message // output being regenerated
	history  []domain.Message
	language domain.OutputLanguage
}

// Generate runs a full generation. sink may be nil.
func (a *App) Generate(ctx context.Context, request GenerateRequest, sink Sink) (GenerateResult, error) {
	if sink == nil {
		sink = func(Event) {}
	}
	if strings.TrimSpace(request.StreamID) == "" {
		request.StreamID = id.New()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := a.registerStream(request.StreamID, cancel); err != nil {
		return GenerateResult{}, err
	}
	defer a.unregisterStream(request.StreamID)

	started := time.Now()
	result, err := a.generate(ctx, request, sink)
	if err != nil {
		if ctx.Err() != nil {
			err = apperr.New(apperr.Cancelled)
		}
		appErr := apperr.As(err)
		a.logger.Info("generation failed", "mode", request.Mode, "error_code", appErr.Code, "elapsed_ms", time.Since(started).Milliseconds())
		sink(Event{Type: "error", StreamID: request.StreamID, Error: appErr})
		return result, appErr
	}
	a.logger.Info("generation finished", "mode", request.Mode, "candidates", len(result.Output.Candidates), "elapsed_ms", time.Since(started).Milliseconds())
	sink(Event{Type: "done", StreamID: request.StreamID, Result: &result})
	return result, nil
}

func (a *App) generate(ctx context.Context, request GenerateRequest, sink Sink) (GenerateResult, error) {
	p, err := a.prepare(ctx, request)
	if err != nil {
		return GenerateResult{StreamID: request.StreamID}, err
	}
	request = p.request
	r, err := a.resolveProvider(ctx, request.ProviderID, request.Model)
	if err != nil {
		return GenerateResult{StreamID: request.StreamID, Input: p.input}, err
	}
	// Persist a new input before calling the model so it survives failures and
	// can be retried with SourceMessageID.
	if p.input != nil && p.input.ID == "" {
		saved, err := a.store.InsertMessage(ctx, *p.input)
		if err != nil {
			return GenerateResult{StreamID: request.StreamID}, err
		}
		p.input = &saved
		if p.history, err = a.store.ContextMessages(ctx, p.contactID(), saved.ID, p.settings.ContextBudget); err != nil {
			return GenerateResult{StreamID: request.StreamID, Input: p.input}, err
		}
		sink(Event{Type: "input", StreamID: request.StreamID, Message: p.input})
	}
	result := GenerateResult{StreamID: request.StreamID, Input: p.input}

	voice := a.learning.Context(ctx, learning.Query{
		ContactID: p.contactID(), Mode: request.Mode, StyleID: p.style.ID, Relationship: p.relationship(), Source: p.source,
	})
	profile, err := a.store.Profile(ctx)
	if err != nil {
		return result, err
	}
	input := prompt.Input{
		Mode: request.Mode, Source: p.source, Context: p.context, History: p.history, Profile: profile, Contact: p.contact,
		Style: p.style, Length: request.Length, CustomMin: request.CustomMin, CustomMax: request.CustomMax,
		Language: p.language, Voice: voice, AllowEmoji: p.settings.AllowEmoji, Now: time.Now(),
	}
	started := time.Now()
	if request.Mode == domain.ModeAnalyze {
		output, err := a.runAnalysis(ctx, p, r, input)
		if err != nil {
			return result, err
		}
		output.Generation.ElapsedMs = time.Since(started).Milliseconds()
		saved, err := a.persistOutput(ctx, p, output)
		if err != nil {
			return result, err
		}
		result.Output = saved
		return result, nil
	}

	candidates, usage, advisories, err := a.runCandidates(ctx, p, r, input, sink)
	if err != nil {
		return result, err
	}
	generation := &domain.Generation{
		Mode: request.Mode, StyleID: p.style.ID, Length: request.Length, Provider: r.provider.Name, Model: r.model,
		ElapsedMs: time.Since(started).Milliseconds(), InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
		SourceText: p.source, Context: p.context, Advisories: advisories,
	}
	output := domain.Message{ContactID: p.contactID(), Role: domain.RoleMe, Source: domain.SourceGenerated, Candidates: candidates, Generation: generation}
	saved, err := a.persistOutput(ctx, p, output)
	if err != nil {
		return result, err
	}
	result.Output = saved
	return result, nil
}

func (p plan) contactID() string {
	if p.contact == nil {
		return domain.QuickChatContactID
	}
	return p.contact.ID
}

func (p plan) relationship() domain.Relationship {
	if p.contact == nil {
		return domain.RelationshipUnspecified
	}
	return p.contact.Relationship
}

func (a *App) prepare(ctx context.Context, request GenerateRequest) (plan, error) {
	p := plan{request: request}
	var err error
	if p.settings, err = a.store.Settings(ctx); err != nil {
		return p, err
	}
	request.Text = strings.TrimSpace(request.Text)
	request.Context = strings.TrimSpace(request.Context)
	if domain.Runes(request.Text) > domain.MaxInputRunes {
		return p, apperr.Invalid("text", "the text is too long")
	}
	if domain.Runes(request.Context) > domain.MaxContextRunes {
		return p, apperr.Invalid("context", "the background note is too long")
	}

	// Regeneration inherits mode, source and context from the stored result.
	if request.RegenerateMessageID != "" {
		existing, err := a.store.Message(ctx, request.RegenerateMessageID)
		if err != nil {
			return p, err
		}
		if existing.Generation == nil || (existing.Role != domain.RoleMe && existing.Role != domain.RoleAnalysis) {
			return p, apperr.Invalid("regenerateMessageID", "only generated messages can be regenerated")
		}
		p.existing = &existing
		request.ContactID = existing.ContactID
		request.Mode = existing.Generation.Mode
		request.Text = existing.Generation.SourceText
		if request.Context == "" {
			request.Context = existing.Generation.Context
		}
		if request.StyleID == "" {
			request.StyleID = existing.Generation.StyleID
		}
		if request.Length == "" {
			request.Length = existing.Generation.Length
		}
	}
	if !request.Mode.Valid() {
		return p, apperr.Invalid("mode", "invalid mode")
	}
	if request.ContactID != "" {
		contact, err := a.store.Contact(ctx, request.ContactID)
		if err != nil {
			return p, err
		}
		p.contact = &contact
	}
	if request.StyleID == "" && p.contact != nil {
		request.StyleID = p.contact.DefaultStyleID
	}
	if request.StyleID == "" {
		request.StyleID = p.settings.Defaults.StyleID
	}
	if p.style, err = a.resolveStyle(ctx, request.StyleID); err != nil {
		return p, err
	}
	if request.Length == "" {
		request.Length = p.settings.Defaults.Length
		request.CustomMin, request.CustomMax = p.settings.Defaults.CustomMin, p.settings.Defaults.CustomMax
	}
	if !request.Length.Valid() {
		return p, apperr.Invalid("length", "invalid length")
	}
	if request.Length == domain.LengthCustom {
		if request.CustomMin < 1 || request.CustomMax > domain.MaxCustomLength || request.CustomMin > request.CustomMax {
			return p, apperr.Invalid("length", "custom length must be between 1 and 500")
		}
	}
	if request.Candidates <= 0 {
		request.Candidates = p.settings.Defaults.Candidates
	}
	request.Candidates = min(max(request.Candidates, 1), domain.MaxCandidates)
	if request.Mode == domain.ModeAnalyze {
		request.Candidates = 1
	}
	contactID := request.ContactID

	switch {
	case p.existing != nil:
		p.source = request.Text
		p.history, err = a.store.ContextMessages(ctx, contactID, p.existing.ID, p.settings.ContextBudget)
		if err != nil {
			return p, err
		}
		// The history before a regenerated reply ends with the message being
		// answered; drop it so it is not duplicated.
		if n := len(p.history); n > 0 && p.history[n-1].Role == domain.RoleThem && strings.TrimSpace(p.history[n-1].Content) == p.source {
			p.history = p.history[:n-1]
		}
	case request.SourceMessageID != "":
		source, err := a.store.Message(ctx, request.SourceMessageID)
		if err != nil {
			return p, err
		}
		if source.ContactID != contactID {
			return p, apperr.Invalid("sourceMessageID", "the message belongs to another conversation")
		}
		if !inputRoleMatches(request.Mode, source.Role) {
			return p, apperr.Invalid("sourceMessageID", "this message cannot be used for the selected mode")
		}
		p.input = &source
		p.source = source.Content
		if p.history, err = a.store.ContextMessages(ctx, contactID, source.ID, p.settings.ContextBudget); err != nil {
			return p, err
		}
	case request.Text != "":
		role := domain.RoleThem
		switch request.Mode {
		case domain.ModePolish:
			role = domain.RoleDraft
		case domain.ModeOpener:
			role = domain.RoleIntent
		}
		p.input = &domain.Message{ContactID: contactID, Role: role, Content: request.Text, Source: domain.SourceManual}
		p.source = request.Text
	default:
		switch request.Mode {
		case domain.ModeOpener:
			if p.history, err = a.store.ContextMessages(ctx, contactID, "", p.settings.ContextBudget); err != nil {
				return p, err
			}
		case domain.ModeReply, domain.ModeAnalyze:
			// Answer (or analyse) the latest message from the other person.
			history, err := a.store.ContextMessages(ctx, contactID, "", p.settings.ContextBudget)
			if err != nil {
				return p, err
			}
			// Replies answer an unanswered message; analysis may look at the latest
			// incoming message even after it was answered.
			index := -1
			for i := len(history) - 1; i >= 0; i-- {
				if history[i].Role == domain.RoleThem {
					index = i
					break
				}
				if request.Mode == domain.ModeReply {
					break
				}
			}
			if index < 0 {
				return p, &apperr.Error{Code: apperr.NoIncomingMessage, Message: "enter or import the message you received first", Field: "text"}
			}
			last := history[index]
			p.input, p.source, p.history = &last, last.Content, history[:index]
		default:
			return p, apperr.Invalid("text", "enter the draft you want to polish")
		}
	}
	p.context = request.Context
	sample := p.source
	if strings.TrimSpace(sample) == "" {
		sample = prompt.DialogueText(p.history)
	}
	p.language = domain.ResolveLanguage(p.settings.OutputLanguage, sample)
	p.request = request
	return p, nil
}

func inputRoleMatches(mode domain.Mode, role domain.Role) bool {
	switch mode {
	case domain.ModeReply, domain.ModeAnalyze:
		return role == domain.RoleThem
	case domain.ModePolish:
		return role == domain.RoleDraft || role == domain.RoleMe
	case domain.ModeOpener:
		return role == domain.RoleIntent
	}
	return false
}

func (a *App) runCandidates(ctx context.Context, p plan, r resolved, input prompt.Input, sink Sink) ([]domain.Candidate, llm.Usage, []string, error) {
	messages, err := prompt.Build(input)
	if err != nil {
		return nil, llm.Usage{}, nil, err
	}
	format := input.Format()
	guardRequest := guard.Request{
		Mode: input.Mode, Source: input.Source, Context: input.Context, Dialogue: prompt.DialogueText(input.History),
		Profile: input.Profile, Contact: input.Contact, Length: input.Length, CustomMin: input.CustomMin, CustomMax: input.CustomMax,
		Language: input.Language, Format: format, Strict: p.settings.StrictGuard, Now: input.Now,
	}
	if input.Style.Category == domain.StyleCustom {
		guardRequest.CustomStyle = input.Style.Prompt
	}
	count := p.request.Candidates
	type outcome struct {
		candidate  domain.Candidate
		usage      llm.Usage
		advisories []string
		err        error
	}
	outcomes := make([]outcome, count)
	var wg sync.WaitGroup
	var sinkMu sync.Mutex
	emit := func(event Event) {
		sinkMu.Lock()
		defer sinkMu.Unlock()
		sink(event)
	}
	for index := 0; index < count; index++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			response, err := r.client.Stream(ctx, requestFor(r, messages), func(delta string) {
				emit(Event{Type: "delta", StreamID: p.request.StreamID, Index: index, Delta: delta})
			})
			if err != nil {
				outcomes[index].err = err
				return
			}
			usage := response.Usage
			checked, err := guard.Check(ctx, guardRequest, response.Text, func(ctx context.Context, draft string, issues []guard.Issue) (string, error) {
				labels := make([]string, 0, len(issues))
				for _, issue := range issues {
					labels = append(labels, issue.Code+": "+issue.Description)
				}
				repairMessages, err := prompt.BuildRepair(input, draft, labels)
				if err != nil {
					return "", err
				}
				repaired, err := r.client.Complete(ctx, requestFor(r, repairMessages))
				usage.InputTokens += repaired.Usage.InputTokens
				usage.OutputTokens += repaired.Usage.OutputTokens
				return repaired.Text, err
			})
			if err != nil {
				outcomes[index].err = err
				return
			}
			outcomes[index] = outcome{candidate: domain.Candidate{Text: checked.Text, Repaired: checked.Repaired}, usage: usage, advisories: checked.Advisories}
			emit(Event{Type: "candidate", StreamID: p.request.StreamID, Index: index, Text: checked.Text})
		}(index)
	}
	wg.Wait()
	candidates := make([]domain.Candidate, 0, count)
	usage := llm.Usage{}
	var advisories []string
	var firstErr error
	seen := map[string]bool{}
	for _, result := range outcomes {
		if result.err != nil {
			if firstErr == nil {
				firstErr = result.err
			}
			continue
		}
		usage.InputTokens += result.usage.InputTokens
		usage.OutputTokens += result.usage.OutputTokens
		if seen[result.candidate.Text] {
			continue
		}
		seen[result.candidate.Text] = true
		candidates = append(candidates, result.candidate)
		if advisories == nil {
			advisories = result.advisories
		}
	}
	if len(candidates) == 0 {
		if firstErr == nil {
			firstErr = apperr.New(apperr.ProviderEmptyOutput)
		}
		return nil, usage, nil, firstErr
	}
	return candidates, usage, advisories, nil
}

func (a *App) runAnalysis(ctx context.Context, p plan, r resolved, input prompt.Input) (domain.Message, error) {
	messages, err := prompt.BuildAnalyze(input)
	if err != nil {
		return domain.Message{}, err
	}
	response, err := a.completeJSON(ctx, r, messages, 2048)
	if err != nil {
		return domain.Message{}, err
	}
	analysis, err := prompt.ParseAnalysis(response.Text)
	if err != nil {
		return domain.Message{}, err
	}
	return domain.Message{
		ContactID: p.contactID(), Role: domain.RoleAnalysis, Source: domain.SourceGenerated,
		Content:  analysisText(analysis),
		Analysis: &analysis,
		Generation: &domain.Generation{
			Mode: domain.ModeAnalyze, StyleID: p.style.ID, Length: input.Length, Provider: r.provider.Name, Model: r.model,
			InputTokens: response.Usage.InputTokens, OutputTokens: response.Usage.OutputTokens, SourceText: p.source, Context: p.context,
		},
	}, nil
}

func analysisText(analysis domain.Analysis) string {
	parts := []string{}
	for _, part := range []string{analysis.Emotion, analysis.Intent} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, " · ")
}

// persistOutput stores a new result or merges candidates into a regenerated one.
func (a *App) persistOutput(ctx context.Context, p plan, output domain.Message) (domain.Message, error) {
	if p.existing == nil {
		if len(output.Candidates) > 0 {
			output.Selected = 0
			output.Content = output.Candidates[0].Text
			output.Draft = output.Content
		}
		return a.store.InsertMessage(ctx, output)
	}
	existing := *p.existing
	if output.Role == domain.RoleAnalysis {
		existing.Content, existing.Analysis, existing.Generation = output.Content, output.Analysis, output.Generation
		return a.store.UpdateMessage(ctx, existing)
	}
	existing.Candidates = append(existing.Candidates, output.Candidates...)
	if overflow := len(existing.Candidates) - 12; overflow > 0 {
		existing.Candidates = existing.Candidates[overflow:]
	}
	existing.Selected = len(existing.Candidates) - len(output.Candidates)
	if existing.Selected < 0 {
		existing.Selected = 0
	}
	existing.Content = existing.Candidates[existing.Selected].Text
	existing.Draft = existing.Content
	existing.Edited, existing.Learned = false, false
	existing.Generation = output.Generation
	return a.store.UpdateMessage(ctx, existing)
}
