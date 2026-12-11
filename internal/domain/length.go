package domain

import "unicode"

// LengthRange returns the target (min, hard max) in Unicode characters for a
// length preset. English output gets roughly three times the character budget
// because words are longer than Chinese characters.
func LengthRange(length Length, customMin, customMax int, language OutputLanguage) (int, int) {
	var minimum, maximum int
	switch length {
	case LengthShort:
		minimum, maximum = 8, 30
	case LengthLong:
		minimum, maximum = 40, 100
	case LengthCustom:
		minimum, maximum = clamp(customMin, 1, MaxCustomLength), clamp(customMax, 1, MaxCustomLength)
		if minimum > maximum {
			minimum, maximum = maximum, minimum
		}
		return minimum, maximum
	default:
		minimum, maximum = 20, 50
	}
	if language == OutputEnglish {
		return minimum * 3, maximum * 3
	}
	return minimum, maximum
}

// ResolveLanguage turns the "auto" setting into a concrete language based on
// the text the user is working with.
func ResolveLanguage(setting OutputLanguage, sample string) OutputLanguage {
	if setting == OutputChinese || setting == OutputEnglish {
		return setting
	}
	cjk, latin := 0, 0
	for _, r := range sample {
		switch {
		case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r):
			cjk++
		case r < 128 && unicode.IsLetter(r):
			latin++
		}
	}
	if cjk == 0 && latin >= 3 {
		return OutputEnglish
	}
	return OutputChinese
}
