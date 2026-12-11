package domain

import (
	"regexp"
	"strings"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
)

var (
	mbtiPattern  = regexp.MustCompile(`^[EI][SN][TF][JP]$`)
	colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

func normalizeMBTI(value string) (string, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return "", nil
	}
	if !mbtiPattern.MatchString(value) {
		return "", apperr.Invalid("mbti", "MBTI must be a four-letter type such as INFP")
	}
	return value, nil
}

func validBirthYear(year int, now time.Time) bool {
	return year == 0 || (year >= 1900 && year <= now.Year())
}

func trimFields(fields ...*string) {
	for _, field := range fields {
		*field = strings.TrimSpace(*field)
	}
}

// Normalize trims and validates the profile.
func (p Profile) Normalize(now time.Time) (Profile, error) {
	trimFields(&p.Nickname, &p.Occupation, &p.Personality, &p.Interests, &p.Bio, &p.Experiences)
	if err := CheckRunes("nickname", p.Nickname, MaxNameRunes); err != nil {
		return p, err
	}
	for field, value := range map[string]string{
		"occupation": p.Occupation, "personality": p.Personality, "interests": p.Interests,
		"bio": p.Bio, "experiences": p.Experiences,
	} {
		if err := CheckRunes(field, value, MaxProfileFieldRunes); err != nil {
			return p, err
		}
	}
	if !p.Gender.Valid() {
		return p, apperr.Invalid("gender", "invalid gender")
	}
	if !validBirthYear(p.BirthYear, now) {
		return p, apperr.Invalid("birthYear", "birth year is out of range")
	}
	mbti, err := normalizeMBTI(p.MBTI)
	if err != nil {
		return p, err
	}
	p.MBTI = mbti
	return p, nil
}

// Empty reports whether no profile information was provided.
func (p Profile) Empty() bool {
	return p == Profile{}
}

// Normalize trims and validates the contact. ID and timestamps are managed
// by the store.
func (c Contact) Normalize(now time.Time) (Contact, error) {
	trimFields(&c.Name, &c.CustomRelationship, &c.Occupation, &c.Personality, &c.InteractionStyle,
		&c.SharedExperience, &c.Notes, &c.Color, &c.DefaultStyleID)
	if c.Name == "" {
		return c, apperr.Invalid("name", "name is required")
	}
	if err := CheckRunes("name", c.Name, MaxNameRunes); err != nil {
		return c, err
	}
	for field, value := range map[string]string{
		"occupation": c.Occupation, "personality": c.Personality, "interactionStyle": c.InteractionStyle,
		"sharedExperience": c.SharedExperience, "notes": c.Notes,
	} {
		if err := CheckRunes(field, value, MaxProfileFieldRunes); err != nil {
			return c, err
		}
	}
	if c.Relationship == "" {
		c.Relationship = RelationshipUnspecified
	}
	if !c.Relationship.Valid() {
		return c, apperr.Invalid("relationship", "invalid relationship")
	}
	if c.Relationship == RelationshipCustom {
		if c.CustomRelationship == "" {
			return c, apperr.Invalid("customRelationship", "custom relationship is required")
		}
		if err := CheckRunes("customRelationship", c.CustomRelationship, CustomRelationshipMax); err != nil {
			return c, err
		}
	} else {
		c.CustomRelationship = ""
	}
	if c.Initiative == "" {
		c.Initiative = InitiativeNatural
	}
	if !c.Initiative.Valid() {
		return c, apperr.Invalid("initiative", "invalid initiative")
	}
	if !c.Gender.Valid() {
		return c, apperr.Invalid("gender", "invalid gender")
	}
	if !validBirthYear(c.BirthYear, now) {
		return c, apperr.Invalid("birthYear", "birth year is out of range")
	}
	mbti, err := normalizeMBTI(c.MBTI)
	if err != nil {
		return c, err
	}
	c.MBTI = mbti
	if c.Color != "" && !colorPattern.MatchString(c.Color) {
		c.Color = ""
	}
	return c, nil
}

// NormalizeCustom validates a user-defined style.
func (s Style) NormalizeCustom() (Style, error) {
	trimFields(&s.Name, &s.Summary, &s.Prompt, &s.Icon)
	if s.Name == "" {
		return s, apperr.Invalid("name", "style name is required")
	}
	if err := CheckRunes("name", s.Name, MaxStyleNameRunes); err != nil {
		return s, err
	}
	if err := CheckRunes("summary", s.Summary, 80); err != nil {
		return s, err
	}
	if s.Prompt == "" {
		return s, apperr.Invalid("prompt", "style description is required")
	}
	if err := CheckRunes("prompt", s.Prompt, MaxStylePromptRunes); err != nil {
		return s, err
	}
	if Runes(s.Icon) > 4 {
		s.Icon = TrimRunes(s.Icon, 4)
	}
	if s.Icon == "" {
		s.Icon = "✨"
	}
	s.Category = StyleCustom
	s.Policy = PolicyInherit
	s.Builtin = false
	s.NameEN, s.SummaryEN = "", ""
	return s, nil
}
