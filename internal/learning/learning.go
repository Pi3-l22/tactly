// Package learning implements opt-in "voice learning": when the user edits an
// AI draft and explicitly adopts it, the (source, draft, final) triple becomes
// a sample. Similar samples are injected as style examples, and every few
// samples an LLM distils a compact voice profile (preferred words, sentence
// habits, format preferences) for the user globally and per contact.
package learning

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/llm"
	"github.com/Pi3-l22/tactly/internal/prompt"
	"github.com/Pi3-l22/tactly/internal/store"
)

// Completer runs a non-streamed JSON completion with the active provider.
type Completer func(ctx context.Context, messages []llm.Message) (string, error)

// Service coordinates samples, retrieval and background distillation.
type Service struct {
	store    *store.Store
	complete Completer
	logger   *slog.Logger

	mu         sync.Mutex
	distilling bool
	rerun      bool
	lastError  string
	closed     bool
	wg         sync.WaitGroup
	ctx        context.Context
	cancel     context.CancelFunc
}

// New creates the service.
func New(s *store.Store, complete Completer, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{store: s, complete: complete, logger: logger, ctx: ctx, cancel: cancel}
}

// Close cancels background work and waits for it.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	s.wg.Wait()
}

func (s *Service) enabled(ctx context.Context) bool {
	settings, err := s.store.Settings(ctx)
	return err == nil && settings.LearningEnabled
}

// Query describes the generation that needs voice context.
type Query struct {
	ContactID    string
	Mode         domain.Mode
	StyleID      string
	Relationship domain.Relationship
	Source       string
}

// Context returns the learned voice for a generation, or an empty context
// when learning is disabled.
func (s *Service) Context(ctx context.Context, query Query) domain.VoiceContext {
	if s == nil || !s.enabled(ctx) {
		return domain.VoiceContext{}
	}
	voice := domain.VoiceContext{}
	if profile, _ := s.store.VoiceProfile(ctx, "global"); usable(profile) {
		voice.Global = profile
	}
	if query.ContactID != "" {
		if profile, _ := s.store.VoiceProfile(ctx, "contact:"+query.ContactID); usable(profile) {
			voice.Contact = profile
		}
	}
	samples, err := s.store.Samples(ctx, "*", domain.MaxLearningSamples, 0)
	if err == nil {
		ranked := Rank(query, samples, domain.MaxPromptVoiceExamples)
		if len(ranked) >= domain.MaxPromptVoiceExamples {
			for _, sample := range ranked {
				voice.Examples = append(voice.Examples, domain.VoiceExample{SourceText: sample.SourceText, DraftText: sample.DraftText, FinalText: sample.FinalText})
			}
		}
	}
	return voice
}

func usable(profile *domain.VoiceProfile) bool {
	return profile != nil && profile.SampleCount >= domain.MinVoiceProfileSamples
}

// Adopt stores a sample created from an edited draft.
func (s *Service) Adopt(ctx context.Context, sample domain.LearningSample) (domain.LearningStatus, error) {
	if !s.enabled(ctx) {
		return domain.LearningStatus{}, apperr.Newf(apperr.Forbidden, "voice learning is turned off")
	}
	sample.SourceText = domain.TrimRunes(strings.TrimSpace(sample.SourceText), domain.MaxInputRunes)
	sample.DraftText = strings.TrimSpace(sample.DraftText)
	sample.FinalText = strings.TrimSpace(sample.FinalText)
	if sample.FinalText == "" || sample.DraftText == "" {
		return domain.LearningStatus{}, apperr.Invalid("text", "both the draft and the edited text are required")
	}
	if sample.FinalText == sample.DraftText {
		return domain.LearningStatus{}, apperr.Invalid("text", "edit the message before adopting it")
	}
	if _, err := s.store.InsertSample(ctx, sample, domain.MaxLearningSamples); err != nil {
		return domain.LearningStatus{}, err
	}
	s.scheduleDistill(false)
	return s.Status(ctx), nil
}

// Status summarises the learning subsystem.
func (s *Service) Status(ctx context.Context) domain.LearningStatus {
	status := domain.LearningStatus{Enabled: s.enabled(ctx), Profiles: []domain.VoiceProfile{}}
	status.SampleCount, _ = s.store.CountSamples(ctx)
	profiles, _ := s.store.VoiceProfiles(ctx)
	status.Profiles = profiles
	for i := range profiles {
		if profiles[i].Scope == "global" {
			status.GlobalProfile = &profiles[i]
		}
	}
	covered := 0
	if status.GlobalProfile != nil {
		covered = status.GlobalProfile.SampleCount
	}
	status.PendingCount = max(status.SampleCount-covered, 0)
	s.mu.Lock()
	status.Distilling, status.LastError = s.distilling, s.lastError
	s.mu.Unlock()
	return status
}

// Samples lists samples newest first ("*" for all contacts).
func (s *Service) Samples(ctx context.Context, contactID string, limit, offset int) ([]domain.LearningSample, error) {
	return s.store.Samples(ctx, contactID, limit, offset)
}

// DeleteSample removes one sample and refreshes profiles.
func (s *Service) DeleteSample(ctx context.Context, sampleID string) (domain.LearningStatus, error) {
	if err := s.store.DeleteSample(ctx, sampleID); err != nil {
		return domain.LearningStatus{}, err
	}
	s.scheduleDistill(true)
	return s.Status(ctx), nil
}

// Clear deletes all samples and profiles.
func (s *Service) Clear(ctx context.Context) (domain.LearningStatus, error) {
	if err := s.store.ClearLearning(ctx); err != nil {
		return domain.LearningStatus{}, err
	}
	s.mu.Lock()
	s.lastError = ""
	s.mu.Unlock()
	return s.Status(ctx), nil
}

// Rebuild re-distils every profile in the background.
func (s *Service) Rebuild(ctx context.Context) domain.LearningStatus {
	s.scheduleDistill(true)
	return s.Status(ctx)
}

func (s *Service) scheduleDistill(force bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if s.distilling {
		s.rerun = true
		return
	}
	s.distilling = true
	s.wg.Add(1)
	go s.distillLoop(force)
}

func (s *Service) distillLoop(force bool) {
	defer s.wg.Done()
	for {
		err := s.distillAll(s.ctx, force)
		s.mu.Lock()
		if err != nil && s.ctx.Err() == nil {
			s.lastError = apperr.As(err).Message
			s.logger.Warn("voice distillation failed", "error_code", apperr.CodeOf(err))
		} else if err == nil {
			s.lastError = ""
		}
		if !s.rerun || s.closed {
			s.distilling = false
			s.mu.Unlock()
			return
		}
		s.rerun = false
		force = true
		s.mu.Unlock()
	}
}

func (s *Service) distillAll(ctx context.Context, force bool) error {
	samples, err := s.store.Samples(ctx, "*", 0, 0)
	if err != nil {
		return err
	}
	scopes := map[string][]domain.LearningSample{"global": samples}
	for _, sample := range samples {
		if sample.ContactID != "" {
			scopes["contact:"+sample.ContactID] = append(scopes["contact:"+sample.ContactID], sample)
		}
	}
	// Remove profiles whose evidence disappeared.
	if profiles, err := s.store.VoiceProfiles(ctx); err == nil {
		for _, profile := range profiles {
			if len(scopes[profile.Scope]) < domain.MinVoiceProfileSamples {
				_ = s.store.DeleteVoiceProfile(ctx, profile.Scope)
			}
		}
	}
	keys := make([]string, 0, len(scopes))
	for scope := range scopes {
		keys = append(keys, scope)
	}
	sort.Strings(keys)
	var firstErr error
	for _, scope := range keys {
		scoped := scopes[scope]
		if len(scoped) < domain.MinVoiceProfileSamples {
			continue
		}
		previous, _ := s.store.VoiceProfile(ctx, scope)
		if !force && previous != nil && len(scoped)-previous.SampleCount < domain.VoiceDistillationInterval {
			continue
		}
		if err := s.distillScope(ctx, scope, scoped, previous); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if previous == nil {
				// Keep format statistics usable even without the model.
				_ = s.store.PutVoiceProfile(ctx, LocalProfile(scope, scoped, time.Now()))
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return firstErr
}

func (s *Service) distillScope(ctx context.Context, scope string, samples []domain.LearningSample, previous *domain.VoiceProfile) error {
	if s.complete == nil {
		return apperr.New(apperr.ProviderNotConfigured)
	}
	ordered := chronological(samples)
	local := LocalProfile(scope, ordered, time.Now())
	statistics := prompt.DistillStatistics{
		SampleCount: len(ordered), AllowEmoji: local.AllowEmoji, AllowDash: local.AllowDash,
		MaxLines: local.MaxLines, PreferredMin: local.PreferredMin, PreferredMax: local.PreferredMax,
	}
	representative := Representative(ordered, domain.MaxDistillationExamples)
	promptSamples := make([]prompt.DistillSample, 0, len(representative))
	for _, sample := range representative {
		promptSamples = append(promptSamples, prompt.DistillSample{
			Mode: sample.Mode, SourceText: domain.TrimRunes(sample.SourceText, 600),
			DraftText: domain.TrimRunes(sample.DraftText, 500), FinalText: domain.TrimRunes(sample.FinalText, 500),
			StyleID: sample.StyleID, Relationship: sample.Relationship,
		})
	}
	callCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	text, err := s.complete(callCtx, prompt.BuildDistill(previous, statistics, promptSamples))
	if err != nil {
		return err
	}
	profile, err := ParseProfile(text)
	if err != nil {
		return err
	}
	profile.Scope = scope
	profile.SampleCount = len(ordered)
	profile.UpdatedAt = time.Now().UTC()
	profile.Revision = 1
	if previous != nil {
		profile.Revision = previous.Revision + 1
	}
	return s.store.PutVoiceProfile(ctx, profile)
}

// ParseProfile validates a distilled profile.
func ParseProfile(text string) (domain.VoiceProfile, error) {
	var profile domain.VoiceProfile
	if err := json.Unmarshal([]byte(prompt.ExtractJSON(text)), &profile); err != nil {
		return domain.VoiceProfile{}, apperr.New(apperr.OutputRejected).WithDetail("voice profile was not valid JSON")
	}
	profile.Summary = domain.TrimRunes(strings.TrimSpace(profile.Summary), 500)
	profile.PreferredWords = normalizeList(profile.PreferredWords)
	profile.AvoidWords = normalizeList(profile.AvoidWords)
	profile.SentenceHabits = normalizeList(profile.SentenceHabits)
	if profile.MaxLines != 2 {
		profile.MaxLines = 1
	}
	if profile.PreferredMin < 1 || profile.PreferredMin > domain.MaxCustomLength {
		profile.PreferredMin = 1
	}
	if profile.PreferredMax < profile.PreferredMin || profile.PreferredMax > domain.MaxCustomLength {
		profile.PreferredMax = domain.MaxCustomLength
	}
	if profile.Summary == "" && len(profile.SentenceHabits) == 0 && len(profile.PreferredWords) == 0 {
		return domain.VoiceProfile{}, apperr.New(apperr.OutputRejected).WithDetail("voice profile was empty")
	}
	return profile, nil
}

func normalizeList(values []string) []string {
	result := make([]string, 0, min(len(values), 12))
	seen := map[string]bool{}
	for _, value := range values {
		value = domain.TrimRunes(strings.TrimSpace(value), 40)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
		if len(result) == 12 {
			break
		}
	}
	return result
}

// Rank returns the most relevant samples for a generation. Samples from other
// contacts are never selected.
func Rank(query Query, samples []domain.LearningSample, limit int) []domain.LearningSample {
	type scored struct {
		sample domain.LearningSample
		score  float64
	}
	ranked := make([]scored, 0, len(samples))
	for _, sample := range samples {
		if sample.ContactID != "" && sample.ContactID != query.ContactID {
			continue
		}
		score := bigramJaccard(query.Source, sample.SourceText) * 5
		if sample.ContactID != "" && sample.ContactID == query.ContactID {
			score += 4
		}
		if sample.Mode == query.Mode {
			score += 2
		}
		if sample.StyleID == query.StyleID {
			score++
		}
		if sample.Relationship == query.Relationship {
			score += 0.5
		}
		ranked = append(ranked, scored{sample, score})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		if !ranked[i].sample.CreatedAt.Equal(ranked[j].sample.CreatedAt) {
			return ranked[i].sample.CreatedAt.After(ranked[j].sample.CreatedAt)
		}
		return ranked[i].sample.ID < ranked[j].sample.ID
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	result := make([]domain.LearningSample, len(ranked))
	for i := range ranked {
		result[i] = ranked[i].sample
	}
	return result
}

func bigramJaccard(a, b string) float64 {
	left, right := bigrams(strings.TrimSpace(a)), bigrams(strings.TrimSpace(b))
	if len(left) == 0 || len(right) == 0 {
		if strings.TrimSpace(a) != "" && strings.TrimSpace(a) == strings.TrimSpace(b) {
			return 1
		}
		return 0
	}
	intersection := 0
	for value := range left {
		if right[value] {
			intersection++
		}
	}
	union := len(left) + len(right) - intersection
	return float64(intersection) / float64(union)
}

func bigrams(value string) map[string]bool {
	runes := []rune(value)
	result := map[string]bool{}
	for i := 0; i+1 < len(runes); i++ {
		result[string(runes[i:i+2])] = true
	}
	return result
}

func chronological(samples []domain.LearningSample) []domain.LearningSample {
	ordered := append([]domain.LearningSample(nil), samples...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if !ordered[i].CreatedAt.Equal(ordered[j].CreatedAt) {
			return ordered[i].CreatedAt.Before(ordered[j].CreatedAt)
		}
		return ordered[i].ID < ordered[j].ID
	})
	return ordered
}

// Representative picks de-duplicated samples balancing history and recency.
func Representative(samples []domain.LearningSample, limit int) []domain.LearningSample {
	ordered := chronological(samples)
	unique := make([]domain.LearningSample, 0, len(ordered))
	seen := map[string]bool{}
	for _, sample := range ordered {
		key := string(sample.Mode) + "\x00" + sample.SourceText + "\x00" + sample.DraftText + "\x00" + sample.FinalText
		if !seen[key] {
			seen[key] = true
			unique = append(unique, sample)
		}
	}
	if len(unique) < domain.MinVoiceProfileSamples {
		unique = ordered
	}
	if len(unique) <= limit {
		return unique
	}
	recent := min(domain.VoiceDistillationInterval, limit)
	historySlots := limit - recent
	historyCount := len(unique) - recent
	selected := make([]domain.LearningSample, 0, limit)
	switch {
	case historySlots == 1:
		selected = append(selected, unique[(historyCount-1)/2])
	case historySlots > 1:
		for i := 0; i < historySlots; i++ {
			selected = append(selected, unique[i*(historyCount-1)/(historySlots-1)])
		}
	}
	return append(selected, unique[len(unique)-recent:]...)
}

// LocalProfile derives deterministic format statistics from samples.
func LocalProfile(scope string, samples []domain.LearningSample, now time.Time) domain.VoiceProfile {
	lengths := make([]int, 0, len(samples))
	emoji, dash, multiline := 0, 0, 0
	for _, sample := range samples {
		lengths = append(lengths, domain.Runes(sample.FinalText))
		if hasEmoji(sample.FinalText) {
			emoji++
		}
		if strings.ContainsAny(sample.FinalText, "—–―") || strings.Contains(sample.FinalText, "--") {
			dash++
		}
		if strings.ContainsAny(sample.FinalText, "\r\n") {
			multiline++
		}
	}
	profile := domain.VoiceProfile{
		Scope: scope, Revision: 1, SampleCount: len(samples), UpdatedAt: now.UTC(), MaxLines: 1,
		PreferredWords: []string{}, AvoidWords: []string{}, SentenceHabits: []string{},
		Summary: "参考用户已明确采纳的表达，保留其口语化程度、句子节奏和克制感，不复用历史事实。",
	}
	if len(lengths) == 0 {
		return profile
	}
	sort.Ints(lengths)
	minimum, maximum := lengths[0], lengths[len(lengths)-1]
	if len(lengths) >= 5 {
		minimum, maximum = lengths[len(lengths)/5], lengths[len(lengths)*4/5]
	}
	consistent := len(samples) >= domain.MinVoiceProfileSamples
	profile.AllowEmoji = consistent && emoji*5 >= len(samples)*3
	profile.AllowDash = consistent && dash*5 >= len(samples)*3
	if consistent && multiline*5 >= len(samples)*3 {
		profile.MaxLines = 2
	}
	profile.PreferredMin = max(1, minimum)
	profile.PreferredMax = min(domain.MaxCustomLength, max(minimum, maximum))
	return profile
}

func hasEmoji(value string) bool {
	for _, r := range value {
		if (r >= 0x1F000 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF) {
			return true
		}
	}
	return false
}
