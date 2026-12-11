// Package domain contains the plain data types shared by every layer. It has
// no dependencies besides the standard library and apperr.
package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Pi3-l22/tactly/internal/apperr"
)

// Mode is what the user wants the assistant to do.
type Mode string

const (
	// ModeReply writes my reply to the other person's latest message.
	ModeReply Mode = "reply"
	// ModePolish rewrites a draft I have not sent yet.
	ModePolish Mode = "polish"
	// ModeOpener starts (or restarts) a conversation from an optional intent.
	ModeOpener Mode = "opener"
	// ModeAnalyze explains what the other person probably means.
	ModeAnalyze Mode = "analyze"
)

func (m Mode) Valid() bool {
	switch m {
	case ModeReply, ModePolish, ModeOpener, ModeAnalyze:
		return true
	}
	return false
}

// ProducesMessage reports whether the mode outputs a sendable chat message.
func (m Mode) ProducesMessage() bool { return m != ModeAnalyze }

type Gender string

const (
	GenderUnspecified Gender = ""
	GenderMale        Gender = "male"
	GenderFemale      Gender = "female"
	GenderOther       Gender = "other"
)

func (g Gender) Valid() bool {
	switch g {
	case GenderUnspecified, GenderMale, GenderFemale, GenderOther:
		return true
	}
	return false
}

type Relationship string

const (
	RelationshipUnspecified Relationship = "unspecified"
	RelationshipNew         Relationship = "new"
	RelationshipFriend      Relationship = "friend"
	RelationshipAmbiguous   Relationship = "ambiguous"
	RelationshipPartner     Relationship = "partner"
	RelationshipFamily      Relationship = "family"
	RelationshipColleague   Relationship = "colleague"
	RelationshipCustom      Relationship = "custom"
)

func (r Relationship) Valid() bool {
	switch r {
	case RelationshipUnspecified, RelationshipNew, RelationshipFriend, RelationshipAmbiguous,
		RelationshipPartner, RelationshipFamily, RelationshipColleague, RelationshipCustom:
		return true
	}
	return false
}

type Initiative string

const (
	InitiativeRestrained Initiative = "restrained"
	InitiativeNatural    Initiative = "natural"
	InitiativeActive     Initiative = "active"
)

func (i Initiative) Valid() bool {
	switch i {
	case InitiativeRestrained, InitiativeNatural, InitiativeActive:
		return true
	}
	return false
}

type Length string

const (
	LengthShort  Length = "short"
	LengthMedium Length = "medium"
	LengthLong   Length = "long"
	LengthCustom Length = "custom"
)

func (l Length) Valid() bool {
	switch l {
	case LengthShort, LengthMedium, LengthLong, LengthCustom:
		return true
	}
	return false
}

// OutputLanguage controls the language of generated messages.
type OutputLanguage string

const (
	OutputAuto    OutputLanguage = "auto"
	OutputChinese OutputLanguage = "zh"
	OutputEnglish OutputLanguage = "en"
)

func (l OutputLanguage) Valid() bool {
	switch l {
	case OutputAuto, OutputChinese, OutputEnglish:
		return true
	}
	return false
}

// Limits shared by validation, prompts and the UI.
const (
	MaxInputRunes         = 2000
	MaxContextRunes       = 1000
	MaxProfileFieldRunes  = 500
	MaxNameRunes          = 40
	MaxStylePromptRunes   = 1000
	MaxStyleNameRunes     = 30
	MaxContacts           = 500
	MaxCandidates         = 3
	MaxCustomLength       = 500
	DefaultContextBudget  = 4000
	MaxContextBudget      = 12000
	MaxImportImageBytes   = 8 << 20
	MaxMessageRunes       = 4000
	QuickChatContactID    = ""
	DefaultStyleID        = "high-empathy"
	CustomRelationshipMax = 40
)

// Profile describes the user ("me"). Every field is optional.
type Profile struct {
	Nickname    string `json:"nickname"`
	Gender      Gender `json:"gender"`
	BirthYear   int    `json:"birthYear"`
	Occupation  string `json:"occupation"`
	MBTI        string `json:"mbti"`
	Personality string `json:"personality"`
	Interests   string `json:"interests"`
	Bio         string `json:"bio"`
	Experiences string `json:"experiences"`
}

// Contact is a person the user chats with.
type Contact struct {
	ID                 string       `json:"id"`
	Name               string       `json:"name"`
	Gender             Gender       `json:"gender"`
	BirthYear          int          `json:"birthYear"`
	Relationship       Relationship `json:"relationship"`
	CustomRelationship string       `json:"customRelationship"`
	Initiative         Initiative   `json:"initiative"`
	Occupation         string       `json:"occupation"`
	MBTI               string       `json:"mbti"`
	Personality        string       `json:"personality"`
	InteractionStyle   string       `json:"interactionStyle"`
	SharedExperience   string       `json:"sharedExperience"`
	Notes              string       `json:"notes"`
	Color              string       `json:"color"`
	Pinned             bool         `json:"pinned"`
	DefaultStyleID     string       `json:"defaultStyleID"`
	CreatedAt          time.Time    `json:"createdAt"`
	UpdatedAt          time.Time    `json:"updatedAt"`
	// Populated by list queries only.
	LastMessage   string    `json:"lastMessage,omitempty"`
	LastMessageAt time.Time `json:"lastMessageAt,omitzero"`
	MessageCount  int       `json:"messageCount,omitempty"`
}

// StyleCategory groups styles in the picker.
type StyleCategory string

const (
	StyleStandard StyleCategory = "standard"
	StyleFeatured StyleCategory = "featured"
	StyleCustom   StyleCategory = "custom"
)

// StylePolicy controls how a style combines with the user's own profile.
type StylePolicy string

const (
	// PolicyInherit layers the style on top of the user's persona.
	PolicyInherit StylePolicy = "inherit"
	// PolicyAssist uses the style as strategy while keeping the persona.
	PolicyAssist StylePolicy = "assist"
	// PolicyReplace speaks as a built-in character instead of the user.
	PolicyReplace StylePolicy = "replace"
)

// Style is a built-in or user-defined reply style.
type Style struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	NameEN    string        `json:"nameEn,omitempty"`
	Summary   string        `json:"summary"`
	SummaryEN string        `json:"summaryEn,omitempty"`
	Icon      string        `json:"icon"`
	Category  StyleCategory `json:"category"`
	Policy    StylePolicy   `json:"policy"`
	Prompt    string        `json:"prompt,omitempty"`
	Builtin   bool          `json:"builtin"`
	CreatedAt time.Time     `json:"createdAt,omitzero"`
	UpdatedAt time.Time     `json:"updatedAt,omitzero"`
}

// Role of a timeline message.
type Role string

const (
	// RoleThem is a message the other person sent.
	RoleThem Role = "them"
	// RoleMe is a message I sent or will send.
	RoleMe Role = "me"
	// RoleDraft is my unsent draft that was polished.
	RoleDraft Role = "draft"
	// RoleIntent is the intent behind an opener request.
	RoleIntent Role = "intent"
	// RoleAnalysis is an analysis card.
	RoleAnalysis Role = "analysis"
)

func (r Role) Valid() bool {
	switch r {
	case RoleThem, RoleMe, RoleDraft, RoleIntent, RoleAnalysis:
		return true
	}
	return false
}

// InContext reports whether the message is part of the real conversation.
func (r Role) InContext() bool { return r == RoleThem || r == RoleMe }

// Source tells where a message came from.
type Source string

const (
	SourceManual    Source = "manual"
	SourceGenerated Source = "generated"
	SourceImported  Source = "imported"
)

// Candidate is one generated alternative.
type Candidate struct {
	Text     string `json:"text"`
	Repaired bool   `json:"repaired,omitempty"`
}

// Generation describes how a generated message was produced.
type Generation struct {
	Mode         Mode     `json:"mode"`
	StyleID      string   `json:"styleID"`
	Length       Length   `json:"length"`
	Provider     string   `json:"provider,omitempty"`
	Model        string   `json:"model,omitempty"`
	ElapsedMs    int64    `json:"elapsedMs,omitempty"`
	InputTokens  int      `json:"inputTokens,omitempty"`
	OutputTokens int      `json:"outputTokens,omitempty"`
	SourceText   string   `json:"sourceText,omitempty"`
	Context      string   `json:"context,omitempty"`
	Advisories   []string `json:"advisories,omitempty"`
}

// Message is one entry in a contact's timeline.
type Message struct {
	ID         string      `json:"id"`
	ContactID  string      `json:"contactID"`
	Role       Role        `json:"role"`
	Content    string      `json:"content"`
	Source     Source      `json:"source"`
	Candidates []Candidate `json:"candidates,omitempty"`
	Selected   int         `json:"selected"`
	// Draft is the AI text before the user edited it (for learning).
	Draft      string      `json:"draft,omitempty"`
	Edited     bool        `json:"edited,omitempty"`
	Learned    bool        `json:"learned,omitempty"`
	Generation *Generation `json:"generation,omitempty"`
	Analysis   *Analysis   `json:"analysis,omitempty"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"updatedAt"`
}

// Analysis is the structured result of ModeAnalyze.
type Analysis struct {
	Emotion     string   `json:"emotion"`
	Intent      string   `json:"intent"`
	Subtext     string   `json:"subtext"`
	Signals     []string `json:"signals"`
	Suggestions []string `json:"suggestions"`
	Avoid       []string `json:"avoid"`
}

// Defaults are the preferred generation options.
type Defaults struct {
	Mode       Mode   `json:"mode"`
	StyleID    string `json:"styleID"`
	Length     Length `json:"length"`
	CustomMin  int    `json:"customMin"`
	CustomMax  int    `json:"customMax"`
	Candidates int    `json:"candidates"`
}

// Settings are the user-facing application preferences.
type Settings struct {
	Language         string         `json:"language"` // system, zh-CN, en
	Theme            string         `json:"theme"`    // system, light, dark
	ActiveProviderID string         `json:"activeProviderID"`
	VisionProviderID string         `json:"visionProviderID"`
	VisionModel      string         `json:"visionModel"`
	Defaults         Defaults       `json:"defaults"`
	OutputLanguage   OutputLanguage `json:"outputLanguage"`
	ContextBudget    int            `json:"contextBudget"`
	SendShortcut     string         `json:"sendShortcut"` // enter, mod-enter
	AutoCopy         bool           `json:"autoCopy"`
	AllowEmoji       bool           `json:"allowEmoji"`
	StrictGuard      bool           `json:"strictGuard"`
	LearningEnabled  bool           `json:"learningEnabled"`
	Onboarded        bool           `json:"onboarded"`
}

// DefaultSettings returns the settings for a fresh installation.
func DefaultSettings() Settings {
	return Settings{
		Language: "system", Theme: "system",
		Defaults: Defaults{
			Mode: ModeReply, StyleID: DefaultStyleID, Length: LengthMedium,
			CustomMin: 20, CustomMax: 60, Candidates: 1,
		},
		OutputLanguage: OutputAuto, ContextBudget: DefaultContextBudget,
		SendShortcut: "enter", StrictGuard: true,
	}
}

// Normalize repairs out-of-range values loaded from storage or the client.
func (s Settings) Normalize() Settings {
	d := DefaultSettings()
	switch s.Language {
	case "system", "zh-CN", "en":
	default:
		s.Language = d.Language
	}
	switch s.Theme {
	case "system", "light", "dark":
	default:
		s.Theme = d.Theme
	}
	if !s.Defaults.Mode.Valid() {
		s.Defaults.Mode = d.Defaults.Mode
	}
	if strings.TrimSpace(s.Defaults.StyleID) == "" {
		s.Defaults.StyleID = d.Defaults.StyleID
	}
	if !s.Defaults.Length.Valid() {
		s.Defaults.Length = d.Defaults.Length
	}
	s.Defaults.CustomMin = clamp(s.Defaults.CustomMin, 1, MaxCustomLength)
	s.Defaults.CustomMax = clamp(s.Defaults.CustomMax, s.Defaults.CustomMin, MaxCustomLength)
	s.Defaults.Candidates = clamp(s.Defaults.Candidates, 1, MaxCandidates)
	if !s.OutputLanguage.Valid() {
		s.OutputLanguage = d.OutputLanguage
	}
	if s.ContextBudget == 0 {
		s.ContextBudget = d.ContextBudget
	}
	s.ContextBudget = clamp(s.ContextBudget, 0, MaxContextBudget)
	if s.SendShortcut != "enter" && s.SendShortcut != "mod-enter" {
		s.SendShortcut = d.SendShortcut
	}
	return s
}

// Learning types ------------------------------------------------------------

const (
	MaxLearningSamples        = 1000
	MinVoiceProfileSamples    = 5
	VoiceDistillationInterval = 5
	MaxPromptVoiceExamples    = 3
	MaxDistillationExamples   = 8
)

// LearningSample is an AI draft the user explicitly edited and adopted.
type LearningSample struct {
	ID           string       `json:"id"`
	ContactID    string       `json:"contactID"`
	Mode         Mode         `json:"mode"`
	SourceText   string       `json:"sourceText"`
	DraftText    string       `json:"draftText"`
	FinalText    string       `json:"finalText"`
	StyleID      string       `json:"styleID"`
	Relationship Relationship `json:"relationship"`
	CreatedAt    time.Time    `json:"createdAt"`
}

// VoiceProfile is a distilled description of how the user writes.
type VoiceProfile struct {
	Scope          string    `json:"scope"` // "global" or "contact:<id>"
	Revision       int       `json:"revision"`
	SampleCount    int       `json:"sampleCount"`
	UpdatedAt      time.Time `json:"updatedAt"`
	Summary        string    `json:"summary"`
	PreferredWords []string  `json:"preferredWords"`
	AvoidWords     []string  `json:"avoidWords"`
	SentenceHabits []string  `json:"sentenceHabits"`
	AllowEmoji     bool      `json:"allowEmoji"`
	AllowDash      bool      `json:"allowDash"`
	MaxLines       int       `json:"maxLines"`
	PreferredMin   int       `json:"preferredMin"`
	PreferredMax   int       `json:"preferredMax"`
}

// FormatPolicy relaxes the default output format when the user's adopted
// messages consistently use a feature, or when settings allow it.
type FormatPolicy struct {
	AllowEmoji bool
	AllowDash  bool
	MaxLines   int
	SoftMin    int
	SoftMax    int
}

// VoiceExample is a past edit used as an in-context style example.
type VoiceExample struct {
	SourceText string `json:"sourceText"`
	DraftText  string `json:"draftText"`
	FinalText  string `json:"finalText"`
}

// VoiceContext is the learned voice injected into prompts.
type VoiceContext struct {
	Global   *VoiceProfile  `json:"global,omitempty"`
	Contact  *VoiceProfile  `json:"contact,omitempty"`
	Examples []VoiceExample `json:"examples,omitempty"`
}

func (c VoiceContext) Empty() bool {
	return c.Global == nil && c.Contact == nil && len(c.Examples) == 0
}

// FormatPolicy picks the most specific profile with enough evidence.
func (c VoiceContext) FormatPolicy() FormatPolicy {
	profile := c.Contact
	if profile == nil || profile.SampleCount < MinVoiceProfileSamples {
		profile = c.Global
	}
	if profile == nil || profile.SampleCount < MinVoiceProfileSamples {
		return FormatPolicy{}
	}
	return FormatPolicy{
		AllowEmoji: profile.AllowEmoji, AllowDash: profile.AllowDash, MaxLines: profile.MaxLines,
		SoftMin: profile.PreferredMin, SoftMax: profile.PreferredMax,
	}
}

// LearningStatus summarises the learning subsystem for the UI.
type LearningStatus struct {
	Enabled       bool           `json:"enabled"`
	SampleCount   int            `json:"sampleCount"`
	PendingCount  int            `json:"pendingCount"`
	Distilling    bool           `json:"distilling"`
	LastError     string         `json:"lastError,omitempty"`
	GlobalProfile *VoiceProfile  `json:"globalProfile,omitempty"`
	Profiles      []VoiceProfile `json:"profiles"`
}

// Helpers -------------------------------------------------------------------

// Runes counts Unicode code points.
func Runes(value string) int { return utf8.RuneCountInString(value) }

// TrimRunes truncates value to at most max runes.
func TrimRunes(value string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	runes := []rune(value)
	return string(runes[:max])
}

// CheckRunes validates a trimmed string length.
func CheckRunes(field, value string, max int) error {
	if Runes(value) > max {
		return apperr.Invalid(field, field+" is too long")
	}
	return nil
}

func clamp(value, minimum, maximum int) int {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

// ApproximateMinor reports whether a birth year suggests the user may be
// under 18. Unknown years are treated as adults.
func ApproximateMinor(birthYear int, now time.Time) bool {
	year := now.Year()
	return birthYear >= 1900 && birthYear <= year && year-birthYear <= 18
}

// Provider is a configured AI endpoint. The API key itself never leaves the
// backend; HasKey and KeyHint describe it.
type Provider struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Preset      string            `json:"preset"`
	Kind        string            `json:"kind"`
	BaseURL     string            `json:"baseURL"`
	Model       string            `json:"model"`
	Temperature *float64          `json:"temperature,omitempty"`
	MaxTokens   int               `json:"maxTokens,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	HasKey      bool              `json:"hasKey"`
	KeyHint     string            `json:"keyHint,omitempty"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
}
