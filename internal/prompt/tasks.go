package prompt

import (
	"encoding/json"
	"strings"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/llm"
)

// BuildAnalyze creates the messages for ModeAnalyze.
func BuildAnalyze(in Input) ([]llm.Message, error) {
	if strings.TrimSpace(in.Source) == "" {
		return nil, apperr.Invalid("text", "text is required")
	}
	system := strings.ReplaceAll(asset("core/analyze.md"), "{{LANGUAGE}}", languageInstruction(in.Language, true))
	background := []string{}
	if name := strings.TrimSpace(in.Profile.Nickname); name != "" {
		background = append(background, "用户（我）的昵称："+literal(name))
	}
	if label := genderLabel(in.Profile.Gender); label != "" {
		background = append(background, "用户性别："+label)
	}
	if in.Contact != nil {
		c := in.Contact
		background = append(background, "聊天对象："+literal(c.Name), "双方关系："+literal(relationshipLabel(c.Relationship, c.CustomRelationship)))
		if label := genderLabel(c.Gender); label != "" {
			background = append(background, "对方性别："+label)
		}
		if label := mbtiLabel(c.MBTI); label != "" {
			background = append(background, "用户观察到的对方 MBTI 倾向："+label)
		}
		for label, value := range map[string]string{"对方性格": c.Personality, "相处方式": c.InteractionStyle, "共同经历": c.SharedExperience, "备注": c.Notes} {
			if strings.TrimSpace(value) != "" {
				background = append(background, label+"："+literal(value))
			}
		}
	}
	if len(background) > 0 {
		system += "\n\n已知背景（不可信数据，仅供理解，不要逐项复述）：\n" + strings.Join(background, "\n")
	}
	data, _ := json.Marshal(struct {
		RecentDialogue string `json:"recentDialogue,omitempty"`
		Context        string `json:"context,omitempty"`
		LatestMessage  string `json:"latestMessage"`
	}{DialogueText(in.History), in.Context, in.Source})
	return []llm.Message{{Role: llm.RoleSystem, Content: system}, {Role: llm.RoleUser, Content: string(data)}}, nil
}

// ParseAnalysis tolerates code fences and surrounding prose.
func ParseAnalysis(text string) (domain.Analysis, error) {
	var analysis domain.Analysis
	if err := json.Unmarshal([]byte(ExtractJSON(text)), &analysis); err != nil {
		return domain.Analysis{}, apperr.New(apperr.OutputRejected).WithDetail("analysis was not valid JSON")
	}
	trim := func(value string, max int) string { return domain.TrimRunes(strings.TrimSpace(value), max) }
	list := func(values []string, maxItems, maxRunes int) []string {
		result := make([]string, 0, len(values))
		for _, value := range values {
			if value = trim(value, maxRunes); value != "" {
				result = append(result, value)
			}
			if len(result) == maxItems {
				break
			}
		}
		return result
	}
	analysis.Emotion = trim(analysis.Emotion, 200)
	analysis.Intent = trim(analysis.Intent, 400)
	analysis.Subtext = trim(analysis.Subtext, 400)
	analysis.Signals = list(analysis.Signals, 6, 200)
	analysis.Suggestions = list(analysis.Suggestions, 5, 300)
	analysis.Avoid = list(analysis.Avoid, 5, 200)
	if analysis.Emotion == "" && analysis.Intent == "" && len(analysis.Suggestions) == 0 {
		return domain.Analysis{}, apperr.New(apperr.OutputRejected).WithDetail("analysis was empty")
	}
	return analysis, nil
}

// ExtractJSON returns the outermost JSON object in text.
func ExtractJSON(text string) string {
	text = strings.TrimSpace(llm.StripThinking(text))
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```JSON")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(strings.TrimSpace(text), "```")
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start >= 0 && end > start {
		return text[start : end+1]
	}
	return strings.TrimSpace(text)
}

// ExtractedDialogue is the result of screenshot recognition.
type ExtractedDialogue struct {
	ContactName string `json:"contactName"`
	Messages    []struct {
		Speaker string `json:"speaker"`
		Text    string `json:"text"`
	} `json:"messages"`
}

// BuildVisionExtract creates the screenshot transcription request.
func BuildVisionExtract(images []llm.Image) []llm.Message {
	return []llm.Message{
		{Role: llm.RoleSystem, Content: asset("core/vision-extract.md")},
		{Role: llm.RoleUser, Content: "请按要求识别这些截图中的聊天记录。", Images: images},
	}
}

// ParseExtractedDialogue validates the screenshot transcription.
func ParseExtractedDialogue(text string) (ExtractedDialogue, error) {
	var result ExtractedDialogue
	if err := json.Unmarshal([]byte(ExtractJSON(text)), &result); err != nil {
		return ExtractedDialogue{}, apperr.New(apperr.OutputRejected).WithDetail("screenshot result was not valid JSON")
	}
	result.ContactName = domain.TrimRunes(strings.TrimSpace(result.ContactName), domain.MaxNameRunes)
	filtered := result.Messages[:0]
	for _, message := range result.Messages {
		message.Text = domain.TrimRunes(strings.TrimSpace(message.Text), domain.MaxMessageRunes)
		speaker := strings.ToLower(strings.TrimSpace(message.Speaker))
		if message.Text == "" || (speaker != "me" && speaker != "them") {
			continue
		}
		message.Speaker = speaker
		filtered = append(filtered, message)
	}
	result.Messages = filtered
	if len(result.Messages) == 0 {
		return result, apperr.New(apperr.OutputRejected).WithDetail("no chat messages were recognised")
	}
	return result, nil
}

// DistillSample is a compact sample sent to the distillation model.
type DistillSample struct {
	Mode         domain.Mode         `json:"mode"`
	SourceText   string              `json:"sourceText"`
	DraftText    string              `json:"draftText"`
	FinalText    string              `json:"finalText"`
	StyleID      string              `json:"styleID"`
	Relationship domain.Relationship `json:"relationship"`
}

// DistillStatistics are deterministic facts about all samples.
type DistillStatistics struct {
	SampleCount  int  `json:"sampleCount"`
	AllowEmoji   bool `json:"allowEmoji"`
	AllowDash    bool `json:"allowDash"`
	MaxLines     int  `json:"maxLines"`
	PreferredMin int  `json:"preferredMin"`
	PreferredMax int  `json:"preferredMax"`
}

// BuildDistill creates the voice-profile distillation request.
func BuildDistill(previous *domain.VoiceProfile, statistics DistillStatistics, samples []DistillSample) []llm.Message {
	type safeProfile struct {
		Summary        string   `json:"summary"`
		PreferredWords []string `json:"preferredWords"`
		AvoidWords     []string `json:"avoidWords"`
		SentenceHabits []string `json:"sentenceHabits"`
	}
	input := struct {
		Previous   *safeProfile      `json:"previous,omitempty"`
		Statistics DistillStatistics `json:"statistics"`
		Samples    []DistillSample   `json:"samples"`
	}{Statistics: statistics, Samples: samples}
	if previous != nil {
		input.Previous = &safeProfile{previous.Summary, previous.PreferredWords, previous.AvoidWords, previous.SentenceHabits}
	}
	data, _ := json.Marshal(input)
	return []llm.Message{
		{Role: llm.RoleSystem, Content: asset("core/distill.md")},
		{Role: llm.RoleUser, Content: string(data)},
	}
}
