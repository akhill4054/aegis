package embeddings

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var (
	ligatureReplacer = strings.NewReplacer(
		"\uFB00", "ff",
		"\uFB01", "fi",
		"\uFB02", "fl",
		"\uFB03", "ffi",
		"\uFB04", "ffl",
		"\uFB05", "st",
		"\uFB06", "st",
	)

	punctuationReplacer = strings.NewReplacer(
		"\u2018", "'",
		"\u2019", "'",
		"\u201A", "'",
		"\u201B", "'",
		"\u201C", `"`,
		"\u201D", `"`,
		"\u201E", `"`,
		"\u201F", `"`,
		"\u2010", "-",
		"\u2011", "-",
		"\u2212", "-",
	)

	// Structure detectors used to preserve headings, clauses, bullets, and tables.
	markdownHeadingRe = regexp.MustCompile(`^#{1,6}\s+\S`)
	sectionHeadingRe  = regexp.MustCompile(`(?i)^(section|clause|article|annexure|annex|schedule|appendix|chapter|part)\s+([ivxlcdm]+|\d+(?:\.\d+)*|[a-z])(?:\b|:|\.)`)
	numberedListRe    = regexp.MustCompile(`^(?:\d+(?:\.\d+)*[.)]|\([a-zA-Z0-9ivxlcdmIVXLCDM]+\)|[a-zA-Z][.)]|[ivxlcdmIVXLCDM]+\.)\s+\S`)
	bulletListRe      = regexp.MustCompile(`^(?:[-*+•◦▪‣–—])\s+\S`)
	tableDividerRe    = regexp.MustCompile(`^[\s|+:=*-]{3,}$`)
	spaceColumnGapRe  = regexp.MustCompile(` {3,}`)
	tabColumnGapRe    = regexp.MustCompile(`\t+`)
	keyValueLineRe    = regexp.MustCompile(`^[A-Z][A-Za-z0-9 /&(),.-]{1,38}:\s+\S`)
	wrappedHyphenRe   = regexp.MustCompile(`([a-z])-$`)
	leadingLowerRe    = regexp.MustCompile(`^[a-z]`)
	excessNewlinesRe  = regexp.MustCompile(`\n{3,}`)
)

// PreprocessDocument runs the full deterministic text cleaning pipeline on a single
// policy or regulatory document while preserving meaningful document structure.
// The original input string is never modified.
func PreprocessDocument(text string) string {
	if text == "" {
		return ""
	}

	prepared := prepareDocumentForBatch(text)
	return finalizeDocument(prepared)
}

// PreprocessDocuments preprocesses a batch of documents/chunks into a new slice,
// leaving the caller's slice and strings unchanged. When enough items are present,
// repetitive edge headers and footers are removed conservatively across the batch
// before line-wrap repair merges edge lines with body text.
func PreprocessDocuments(texts []string) []string {
	if len(texts) == 0 {
		return nil
	}

	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = prepareDocumentForBatch(text)
	}

	out = removeRepetitiveEdgeBoilerplate(out)
	for i, text := range out {
		out[i] = finalizeDocument(text)
	}
	return out
}

// prepareDocumentForBatch performs normalization, page-scoped boilerplate removal
// when form-feed page boundaries exist, and standalone page-number stripping while
// keeping original line boundaries intact for batch boilerplate detection.
func prepareDocumentForBatch(text string) string {
	if text == "" {
		return ""
	}

	normalized := normalizeUnicodeAndArtifacts(text, true)

	if strings.ContainsRune(normalized, '\f') {
		pages := strings.Split(normalized, "\f")
		for i, page := range pages {
			pages[i] = normalizeWhitespace(page)
		}
		pages = removeRepetitiveEdgeBoilerplate(pages)
		pages = removeStandalonePageNumbersFromSlice(pages)
		return strings.Join(pages, "\n\n")
	}

	normalized = normalizeWhitespace(normalized)
	return removeStandalonePageNumbers(normalized)
}

func finalizeDocument(s string) string {
	s = repairLineWrapping(s)
	s = NormalizeNumbers(s)
	s = collapseExcessBlankLines(s)
	return strings.TrimSpace(s)
}

// PreprocessQuery applies normalization compatible with document preprocessing
// to query text before generating query embeddings. It intentionally avoids
// line-wrap repair and boilerplate removal.
func PreprocessQuery(query string) string {
	if query == "" {
		return ""
	}

	normalized := normalizeUnicodeAndArtifacts(query, false)
	normalized = normalizeWhitespace(normalized)
	normalized = NormalizeNumbers(normalized)
	normalized = collapseExcessBlankLines(normalized)
	return strings.TrimSpace(normalized)
}

// normalizeUnicodeAndArtifacts applies canonical NFC Unicode normalization,
// expands common PDF ligatures, normalizes typographic quotes/spaces/minus signs,
// removes null bytes and invisible/control extraction artifacts, and normalizes
// line endings. When keepFormFeed is true, '\f' is preserved as a page delimiter.
func normalizeUnicodeAndArtifacts(s string, keepFormFeed bool) string {
	// Standardize line breaks before scanning runes.
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\v", "\n")

	s = norm.NFC.String(s)
	s = ligatureReplacer.Replace(s)
	s = punctuationReplacer.Replace(s)

	var b strings.Builder
	b.Grow(len(s))

	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r == '\f':
			if keepFormFeed {
				b.WriteRune('\f')
			} else {
				b.WriteString("\n\n")
			}
		case isInvisibleArtifact(r):
			continue
		case isUnicodeSpace(r):
			b.WriteByte(' ')
		case r == 0 || unicode.IsControl(r):
			continue
		case r == utf8.RuneError:
			continue
		default:
			b.WriteRune(r)
		}
	}

	return b.String()
}

func isInvisibleArtifact(r rune) bool {
	switch r {
	case '\u00AD', // soft hyphen
		'\u200B', // zero-width space
		'\u200E', // left-to-right mark
		'\u200F', // right-to-left mark
		'\u2060', // word joiner
		'\uFEFF': // byte order mark
		return true
	}
	// Bidirectional embedding/override/isolate controls.
	if (r >= '\u202A' && r <= '\u202E') || (r >= '\u2066' && r <= '\u2069') {
		return true
	}
	return false
}

func isUnicodeSpace(r rune) bool {
	switch r {
	case '\u00A0', '\u1680', '\u202F', '\u205F', '\u3000':
		return true
	}
	return r >= '\u2000' && r <= '\u200A'
}

// normalizeWhitespace trims trailing whitespace on every line and collapses
// horizontal whitespace on prose lines while keeping table alignment intact.
func normalizeWhitespace(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		trimmedRight := strings.TrimRight(line, " \t")
		if trimmedRight == "" {
			lines[i] = ""
			continue
		}

		trimmed := strings.TrimLeft(trimmedRight, " \t")
		if isTableLine(trimmed) {
			lines[i] = trimmed
			continue
		}

		lines[i] = collapseHorizontalWhitespace(trimmed)
	}
	return strings.Join(lines, "\n")
}

func collapseHorizontalWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	inSpace := false
	for _, r := range strings.TrimSpace(s) {
		if r == ' ' || r == '\t' {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		b.WriteRune(r)
		inSpace = false
	}
	return b.String()
}

func collapseExcessBlankLines(s string) string {
	return excessNewlinesRe.ReplaceAllString(s, "\n\n")
}

// repairLineWrapping joins hard-wrapped prose lines within the same paragraph
// without merging distinct paragraphs, headings, lists, clauses, tables, or
// key-value policy fields.
func repairLineWrapping(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= 1 {
		return s
	}

	out := make([]string, 0, len(lines))
	out = append(out, lines[0])

	for i := 1; i < len(lines); i++ {
		curr := lines[i]
		prev := out[len(out)-1]

		if shouldJoinLines(prev, curr) {
			if joined, ok := joinHyphenatedWrap(prev, curr); ok {
				out[len(out)-1] = joined
			} else {
				out[len(out)-1] = prev + " " + strings.TrimLeft(curr, " \t")
			}
			continue
		}

		out = append(out, curr)
	}

	return strings.Join(out, "\n")
}

func shouldJoinLines(prev, curr string) bool {
	p := strings.TrimSpace(prev)
	c := strings.TrimSpace(curr)
	if p == "" || c == "" {
		return false
	}

	if isStructuralLine(p) || isStructuralLine(c) {
		return false
	}

	// Preserve lines that introduce a subsequent list, clause, or table.
	if strings.HasSuffix(p, ":") || strings.HasSuffix(p, ";") {
		return false
	}

	// If previous line ends with terminal sentence punctuation, only unwrap if
	// the next line clearly continues the sentence or the line is long enough
	// to look like a hard-wrapped paragraph.
	if endsSentence(p) && !leadingLowerRe.MatchString(c) && utf8.RuneCountInString(p) < 60 {
		return false
	}

	return true
}

func joinHyphenatedWrap(prev, curr string) (string, bool) {
	p := strings.TrimRight(prev, " \t")
	c := strings.TrimLeft(curr, " \t")
	if wrappedHyphenRe.MatchString(p) && leadingLowerRe.MatchString(c) {
		return strings.TrimSuffix(p, "-") + c, true
	}
	return "", false
}

func endsSentence(s string) bool {
	return strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?")
}

func isStructuralLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false
	}

	return isHeadingLine(trimmed) ||
		isListLine(trimmed) ||
		isTableLine(trimmed) ||
		isKeyValueLine(trimmed)
}

func isHeadingLine(trimmed string) bool {
	if markdownHeadingRe.MatchString(trimmed) || sectionHeadingRe.MatchString(trimmed) {
		return true
	}

	// Short all-caps lines (at least 2 letters, no trailing period) are typically headings.
	if utf8.RuneCountInString(trimmed) <= 80 && !strings.HasSuffix(trimmed, ".") && isAllCapsHeading(trimmed) {
		return true
	}

	return false
}

func isAllCapsHeading(s string) bool {
	letters := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			if unicode.IsLower(r) {
				return false
			}
			letters++
		}
	}
	return letters >= 2
}

func isListLine(trimmed string) bool {
	return bulletListRe.MatchString(trimmed) || numberedListRe.MatchString(trimmed)
}

func isTableLine(trimmed string) bool {
	if strings.ContainsRune(trimmed, '|') {
		return true
	}
	if strings.ContainsRune(trimmed, '\t') && isTabTableLine(trimmed) {
		return true
	}
	if tableDividerRe.MatchString(trimmed) {
		return true
	}
	// Space-aligned tables typically contain at least two wide column gaps.
	return len(spaceColumnGapRe.FindAllStringIndex(trimmed, 2)) >= 2
}

// isTabTableLine requires structural evidence before treating a tab-containing
// line as a table row: either three or more non-empty columns, or a double-tab
// alignment gap between non-empty fields that is not a list item, key-value
// pair, or sentence prose.
func isTabTableLine(trimmed string) bool {
	parts := tabColumnGapRe.Split(trimmed, -1)
	nonEmpty := 0
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			nonEmpty++
		}
	}
	if nonEmpty >= 3 {
		return true
	}
	if nonEmpty == 2 && strings.Contains(trimmed, "\t\t") &&
		!isListLine(trimmed) &&
		!isKeyValueLine(trimmed) &&
		!endsSentence(trimmed) {
		return true
	}
	return false
}

func isKeyValueLine(trimmed string) bool {
	return keyValueLineRe.MatchString(trimmed)
}
