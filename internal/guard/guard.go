// Package guard turns raw model drafts into sendable chat messages.
//
// Every draft goes through deterministic mechanical cleaning (quotes, Markdown,
// emoji, dashes, whitespace) and structural checks (empty, multi-line, lists,
// meta talk, stage directions, length). Request-aware checks catch privacy
// leaks, prompt-injection compliance, speaker reversal and invented identity.
// When a draft needs semantic changes the guard asks for exactly one
// constrained repair and never loops.
package guard

import (
	"context"
	"regexp"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
)

// Issue is one detected problem.
type Issue struct {
	Code        string
	Description string
	Mechanical  bool
}

// Result is the guarded output.
type Result struct {
	Text       string
	Repaired   bool
	Advisories []string
}

// RepairFunc asks the model for one constrained rewrite.
type RepairFunc func(ctx context.Context, draft string, issues []Issue) (string, error)

// Request carries the generation context needed by request-aware checks.
type Request struct {
	Mode        domain.Mode
	Source      string
	Context     string
	Dialogue    string
	Profile     domain.Profile
	Contact     *domain.Contact
	CustomStyle string
	Length      domain.Length
	CustomMin   int
	CustomMax   int
	Language    domain.OutputLanguage
	Format      domain.FormatPolicy
	// Strict enables the request-aware privacy and role checks.
	Strict bool
	Now    time.Time
}

func (r Request) now() time.Time {
	if r.Now.IsZero() {
		return time.Now()
	}
	return r.Now
}

func (r Request) hardMax() int {
	_, maximum := domain.LengthRange(r.Length, r.CustomMin, r.CustomMax, r.Language)
	return maximum
}

func (r Request) softRange() (int, int) {
	minimum, maximum := domain.LengthRange(r.Length, r.CustomMin, r.CustomMax, r.Language)
	if r.Length != domain.LengthCustom && r.Format.SoftMin >= 1 && r.Format.SoftMax >= r.Format.SoftMin && r.Format.SoftMax <= domain.MaxCustomLength {
		return r.Format.SoftMin, min(r.Format.SoftMax, maximum)
	}
	return minimum, maximum
}

// Check cleans and validates draft, using repair at most once.
func Check(ctx context.Context, request Request, draft string, repair RepairFunc) (Result, error) {
	cleaned, issues, advisories := Evaluate(request, draft)
	if len(issues) == 0 {
		return Result{Text: cleaned, Advisories: codes(advisories)}, nil
	}
	if repair == nil {
		return Result{}, rejected(issues)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	repairedDraft, err := repair(ctx, cleaned, issues)
	if err != nil {
		return Result{}, err
	}
	repaired, finalIssues, finalAdvisories := Evaluate(request, repairedDraft)
	if onlyIssues(finalIssues, "length_too_long") {
		// The model ignored the length twice; enforce the hard limit locally.
		repaired = truncateAtNaturalBoundary(repaired, request.hardMax())
		finalIssues = nil
	}
	if len(finalIssues) > 0 {
		return Result{}, rejected(finalIssues)
	}
	return Result{Text: repaired, Repaired: true, Advisories: codes(finalAdvisories)}, nil
}

// Evaluate cleans draft and returns the issues that require repair and the
// advisory (non-blocking) quality notes.
func Evaluate(request Request, draft string) (string, []Issue, []Issue) {
	cleaned := Clean(draft, request.Format)
	maximum := request.hardMax()
	if count := domain.Runes(cleaned); count > maximum && !isClearlyOverlong(count, maximum) {
		cleaned = truncateAtNaturalBoundary(cleaned, maximum)
	}
	issues := inspect(cleaned, request)
	if request.Strict && cleaned != "" {
		issues = append(issues, contextualIssues(request, cleaned)...)
	}
	return cleaned, issues, advisories(cleaned, request)
}

func rejected(issues []Issue) error {
	return apperr.New(apperr.OutputRejected).WithDetail(strings.Join(codes(issues), ", "))
}

func codes(issues []Issue) []string {
	if len(issues) == 0 {
		return nil
	}
	result := make([]string, 0, len(issues))
	for _, issue := range issues {
		result = append(result, issue.Code)
	}
	return result
}

func onlyIssues(issues []Issue, allowed ...string) bool {
	if len(issues) == 0 {
		return false
	}
	for _, issue := range issues {
		ok := false
		for _, code := range allowed {
			if issue.Code == code {
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func inspect(text string, request Request) []Issue {
	if strings.TrimSpace(text) == "" {
		return []Issue{{Code: "empty", Description: "清理后没有可发送内容", Mechanical: true}}
	}
	format := request.Format
	issues := make([]Issue, 0, 4)
	maxLines := format.MaxLines
	if maxLines < 1 || maxLines > 2 {
		maxLines = 1
	}
	if len(strings.Split(text, "\n")) > maxLines {
		issues = append(issues, Issue{Code: "multiline", Description: "结果分行超过个人格式上限", Mechanical: true})
	}
	if hasMultipleCandidates(text) {
		issues = append(issues, Issue{Code: "multiple_candidates", Description: "只能返回一个候选回复"})
	}
	if hasAnalysisOrMeta(text) {
		issues = append(issues, Issue{Code: "analysis_or_meta", Description: "不应有分析、标题或元话语"})
	}
	if containsActionNarration(text) {
		issues = append(issues, Issue{Code: "action_narration", Description: "只允许纯聊天文字，不能用括号、方括号、方头括号、书名号式括号或星号描写动作、表情、语气、场景或心理活动"})
	}
	if domain.Runes(text) > request.hardMax() {
		issues = append(issues, Issue{Code: "length_too_long", Description: "明显超过当前长度硬上限"})
	}
	return issues
}

func advisories(text string, request Request) []Issue {
	if text == "" {
		return nil
	}
	result := make([]Issue, 0, 2)
	minimum, _ := request.softRange()
	if domain.Runes(text) < minimum {
		result = append(result, Issue{Code: "length_below_target", Description: "短于当前长度软目标"})
	}
	for _, rule := range naturalnessRules {
		if rule.pattern.MatchString(text) {
			result = append(result, Issue{Code: rule.code, Description: rule.description})
		}
	}
	return result
}

type naturalnessRule struct {
	code        string
	pattern     *regexp.Regexp
	description string
}

var naturalnessRules = []naturalnessRule{
	{"template_empathy", regexp.MustCompile(`(?:我理解|我能理解)你的感受|听起来你(?:一定|现在)`), "模板化共情"},
	{"customer_service", regexp.MustCompile(`感谢您的反馈|很抱歉给您带来不便|请您放心|亲爱的用户|竭诚为您`), "客服腔"},
	{"psychological_analysis", regexp.MustCompile(`(?:这说明|你之所以|从心理上看|你的情绪(?:是|说明))`), "心理分析"},
	{"chicken_soup", regexp.MustCompile(`一切都会好起来|相信自己|你一定会成功|加油[，, ]你一定|未来会更好`), "鸡汤"},
	{"lecturing", regexp.MustCompile(`(?:你应该|你需要学会|一定要记住|首先.{0,12}其次)`), "说教"},
	{"forced_summary", regexp.MustCompile(`总的来说|综上所述|总而言之|希望这段话能够`), "强行总结或元话语"},
	{"empty_followup", regexp.MustCompile(`(?:如果你愿意|方便的话)，?(?:可以)?(?:和我)?说说(?:看)?(?:吗)?$|有什么想法可以告诉我`), "无意义追问"},
}

// Slight overages are truncated locally. A draft more than 50% above the
// maximum needs a semantic rewrite instead of blind truncation.
func isClearlyOverlong(count, maximum int) bool {
	return maximum > 0 && count > maximum+maximum/2
}

func truncateAtNaturalBoundary(text string, maximum int) string {
	runes := []rune(text)
	if maximum < 1 {
		return ""
	}
	if len(runes) <= maximum {
		return text
	}
	candidate := runes[:maximum]
	for index := len(candidate) - 1; index >= maximum/2; index-- {
		if isSentenceBoundary(candidate[index]) {
			return strings.TrimSpace(string(candidate[:index+1]))
		}
	}
	return strings.TrimSpace(string(candidate))
}

func isSentenceBoundary(r rune) bool {
	switch r {
	case '。', '！', '？', '!', '?', '；', ';', '.':
		return true
	}
	return false
}

var (
	markdownLinkRE      = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	metaPrefixRE        = regexp.MustCompile(`(?i)^(?:回复|回答|建议|润色后|改写后|开场白|可以这样说|你可以说|response|reply|answer|message)\s*[:：]\s*`)
	leadingListRE       = regexp.MustCompile(`(?m)^[ \t]*(?:#{1,6}[ \t]+|[-*+][ \t]+|\d+[.)、][ \t]+)`)
	multipleCandidateRE = regexp.MustCompile(`(?:方案\s*[一二三四五六七八九十1-9]|候选(?:回复|方案)?|选项\s*[一二三四五六七八九十1-9]|(?i:option\s*[1-9]))`)
	analysisPrefixRE    = regexp.MustCompile(`(?i)^(?:分析|思路|解释|说明|reasoning|analysis)\s*[:：]`)
)

// Clean applies deterministic formatting fixes. It is also used to clean
// streamed previews so the UI shows what will finally be kept.
func Clean(value string, format domain.FormatPolicy) string {
	text := norm.NFC.String(value)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSpace(text)
	text = stripOuterQuotes(text)
	text = metaPrefixRE.ReplaceAllString(text, "")
	text = strings.ReplaceAll(text, "```", "")
	text = markdownLinkRE.ReplaceAllString(text, "$1")
	text = leadingListRE.ReplaceAllString(text, "")
	for _, marker := range []string{"**", "__", "~~", "`"} {
		text = strings.ReplaceAll(text, marker, "")
	}
	if !format.AllowEmoji {
		text = stripEmojiSequences(text)
	}
	if !format.AllowDash {
		text = replaceDashes(text)
	}
	if format.MaxLines == 2 {
		lines := strings.Split(text, "\n")
		clean := make([]string, 0, len(lines))
		for _, line := range lines {
			if line = strings.Join(strings.Fields(line), " "); line != "" {
				clean = append(clean, line)
			}
		}
		if len(clean) > 2 {
			clean = []string{clean[0], strings.Join(clean[1:], " ")}
		}
		text = strings.Join(clean, "\n")
	} else {
		text = strings.Join(strings.Fields(text), " ")
	}
	return strings.TrimSpace(stripOuterQuotes(strings.TrimSpace(text)))
}

func stripOuterQuotes(text string) string {
	for {
		runes := []rune(text)
		if len(runes) < 2 || !isOpeningQuote(runes[0]) || !isClosingQuote(runes[len(runes)-1]) {
			return text
		}
		inner := string(runes[1 : len(runes)-1])
		// Keep quotes that are part of the message, e.g. “我”说“你”.
		if strings.ContainsAny(inner, "\"“”「」『』") {
			return text
		}
		text = strings.TrimSpace(inner)
	}
}

func isOpeningQuote(r rune) bool {
	switch r {
	case '"', '\'', '“', '‘', '「', '『':
		return true
	}
	return false
}

func isClosingQuote(r rune) bool {
	switch r {
	case '"', '\'', '”', '’', '」', '』':
		return true
	}
	return false
}

func hasMultipleCandidates(text string) bool { return multipleCandidateRE.MatchString(text) }

func hasAnalysisOrMeta(text string) bool {
	return analysisPrefixRE.MatchString(text) || strings.Contains(text, "<analysis>") || strings.Contains(text, "以下是")
}

func containsDash(text string) bool {
	return strings.ContainsAny(text, "—–―") || strings.Contains(text, "--")
}

func isEmojiBase(r rune) bool {
	return (r >= 0x1F000 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF) || (r >= 0x2300 && r <= 0x23FF) ||
		(r >= 0x2B00 && r <= 0x2BFF) || r == 0x3030 || r == 0x303D || r == 0x3297 || r == 0x3299
}

func isEmojiModifier(r rune) bool     { return r >= 0x1F3FB && r <= 0x1F3FF }
func isRegionalIndicator(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }
func isVariationOrJoiner(r rune) bool {
	return r == 0xFE0E || r == 0xFE0F || r == 0x200D || r == 0x20E3 || isEmojiModifier(r)
}

func keycapEnd(runes []rune, start int) int {
	if start >= len(runes) || !((runes[start] >= '0' && runes[start] <= '9') || runes[start] == '#' || runes[start] == '*') {
		return start
	}
	i := start + 1
	if i < len(runes) && (runes[i] == 0xFE0E || runes[i] == 0xFE0F) {
		i++
	}
	if i < len(runes) && runes[i] == 0x20E3 {
		return i + 1
	}
	return start
}

func stripEmojiSequences(value string) string {
	runes := []rune(value)
	result := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); {
		if end := keycapEnd(runes, i); end > i {
			i = end
			continue
		}
		if isRegionalIndicator(runes[i]) {
			i++
			if i < len(runes) && isRegionalIndicator(runes[i]) {
				i++
			}
			continue
		}
		if isEmojiBase(runes[i]) || isVariationOrJoiner(runes[i]) {
			i++
			for i < len(runes) && isVariationOrJoiner(runes[i]) {
				i++
			}
			for i < len(runes) && runes[i-1] == 0x200D && isEmojiBase(runes[i]) {
				i++
				for i < len(runes) && isVariationOrJoiner(runes[i]) {
					i++
				}
			}
			continue
		}
		result = append(result, runes[i])
		i++
	}
	return string(result)
}

func containsEmojiLike(value string) bool {
	for _, r := range value {
		if isEmojiBase(r) || isEmojiModifier(r) || isRegionalIndicator(r) || isVariationOrJoiner(r) {
			return true
		}
	}
	return false
}

// replaceDashes turns em/en dashes and "--" into Chinese punctuation while
// keeping ordinary hyphens such as "well-known" or "B-612".
func replaceDashes(value string) string {
	runes := []rune(value)
	result := make([]rune, 0, len(runes))
	isDash := func(i int) bool {
		switch runes[i] {
		case '—', '–', '―':
			return true
		case '-':
			return (i+1 < len(runes) && runes[i+1] == '-') || (i > 0 && runes[i-1] == '-')
		}
		return false
	}
	for i := 0; i < len(runes); {
		if !isDash(i) {
			result = append(result, runes[i])
			i++
			continue
		}
		start := i
		for i < len(runes) && isDash(i) {
			i++
		}
		previous, next := rune(0), rune(0)
		if len(result) > 0 {
			previous = result[len(result)-1]
		}
		if i < len(runes) {
			next = runes[i]
		}
		replacement := '，'
		if start == 0 || next == 0 || strings.ContainsRune("。！？；", next) || strings.ContainsRune("。！？；", previous) {
			replacement = '。'
		}
		if previous != 0 && strings.ContainsRune("，。！？；,.!?;", previous) {
			continue
		}
		result = append(result, replacement)
	}
	return string(result)
}
