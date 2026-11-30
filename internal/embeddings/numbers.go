package embeddings

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// Matches candidate grouped or decimal numeric tokens such as:
	// 50,000 | 5,00,000 | 1,25,00,000.50 | 10.50 | 7.00
	numericTokenRe = regexp.MustCompile(`\d+(?:,\d+)*(?:\.\d+)?`)

	// Strict digit-grouping patterns so ambiguous or malformed comma lists are untouched.
	intlGroupingRe   = regexp.MustCompile(`^\d{1,3}(?:,\d{3})+$`)
	indianGroupingRe = regexp.MustCompile(`^\d{1,2}(?:,\d{2})*,\d{3}$`)

	// Preceding label words whose numbers act as references or identifiers rather than quantities.
	refContextPrefixRe = regexp.MustCompile(`(?i)\b(?:section|sec\.?|clause|article|art\.?|chapter|part|annexure|annex|schedule|appendix|para(?:graph)?|rule|item|sub-?clause|sub-?section|circular|notification|ref(?:erence)?|no\.?|ver(?:sion)?|fig(?:ure)?|table|form|code|id|account|a/c|ifsc|micr|pan|cin|gstin|upi|utr|rrn)\s*$`)
)

// NormalizeNumbers produces a deterministic, idempotent copy of text with
// semantically equivalent numeric representations canonicalized for retrieval:
//   - Removes valid Indian (5,00,000) and international (50,000) thousands separators.
//   - Strips mathematically redundant trailing fractional zeros (10.50% -> 10.5%).
//
// Original numeric values, signs, currencies, percentages, dates, identifiers,
// policy codes, and section/clause references are preserved.
func NormalizeNumbers(text string) string {
	if text == "" {
		return ""
	}

	matches := numericTokenRe.FindAllStringIndex(text, -1)
	if len(matches) == 0 {
		return text
	}

	var b strings.Builder
	b.Grow(len(text))

	last := 0
	for _, m := range matches {
		start, end := m[0], m[1]
		raw := text[start:end]

		b.WriteString(text[last:start])
		b.WriteString(canonicalizeNumericToken(text, start, end, raw))
		last = end
	}
	b.WriteString(text[last:])

	return b.String()
}

func canonicalizeNumericToken(text string, start, end int, raw string) string {
	// Skip tokens without grouping commas or decimal points (preserves leading zeros and integers).
	if !strings.ContainsRune(raw, ',') && !strings.ContainsRune(raw, '.') {
		return raw
	}

	if hasIdentifierBoundary(text, start, end) {
		return raw
	}

	if refContextPrefixRe.MatchString(text[:start]) {
		return raw
	}

	intPart, fracPart, hasDot := strings.Cut(raw, ".")

	if strings.ContainsRune(intPart, ',') {
		if !intlGroupingRe.MatchString(intPart) && !indianGroupingRe.MatchString(intPart) {
			return raw
		}
		intPart = strings.ReplaceAll(intPart, ",", "")
	}

	if !hasDot {
		return intPart
	}

	fracPart = strings.TrimRight(fracPart, "0")
	if fracPart == "" {
		return intPart
	}
	return intPart + "." + fracPart
}

func hasIdentifierBoundary(text string, start, end int) bool {
	if start > 0 {
		prev, prevSize := utf8.DecodeLastRuneInString(text[:start])
		switch {
		case prev == '/' || prev == '_':
			return true
		case isASCIIAlphaNum(prev):
			return true
		case prev == '-':
			if !isNegativeSignPrefix(text, start-prevSize) {
				return true
			}
		case prev == '.':
			// Allow compact currency notation like "Rs.50,000", skip multi-dot sequences like "1.2.10".
			if beforeDot, _ := utf8.DecodeLastRuneInString(text[:start-prevSize]); isASCIIAlphaNum(beforeDot) && !strings.HasSuffix(strings.ToLower(text[:start]), "rs.") {
				return true
			}
		}
	}

	if end < len(text) {
		next, nextSize := utf8.DecodeRuneInString(text[end:])
		switch {
		case next == '/' || next == '-' || next == '_':
			return true
		case isASCIIAlphaNum(next):
			return true
		case next == '.':
			// Treat "." as sentence punctuation unless followed by another digit/letter (e.g., 1.2.10, 01.04.2025).
			if end+nextSize < len(text) {
				afterDot, _ := utf8.DecodeRuneInString(text[end+nextSize:])
				if isASCIIAlphaNum(afterDot) {
					return true
				}
			}
		}
	}

	return false
}

func isNegativeSignPrefix(text string, minusIdx int) bool {
	if minusIdx <= 0 {
		return true
	}
	before, _ := utf8.DecodeLastRuneInString(text[:minusIdx])
	if unicode.IsSpace(before) || unicode.Is(unicode.Sc, before) {
		return true
	}
	switch before {
	case '(', '[', '{', ':', '=', ',', ';':
		return true
	}
	return false
}

func isASCIIAlphaNum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}
