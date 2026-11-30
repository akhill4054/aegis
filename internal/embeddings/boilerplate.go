package embeddings

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	boilerplateEdgeLines  = 2
	boilerplateMaxLineLen = 120
	boilerplateMinDocs    = 3
)

var (
	standalonePageNumberPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^page\s+\d+(?:\s*(?:of|/)\s*\d+)?$`),
		regexp.MustCompile(`(?i)^p\.\s*\d+(?:\s*(?:of|/)\s*\d+)?$`),
		regexp.MustCompile(`(?i)^-\s*\d+\s*-$`),
		regexp.MustCompile(`(?i)^(?:confidential|internal use only)\s*[-–—|]?\s*page\s+\d+(?:\s*(?:of|/)\s*\d+)?$`),
	}
	digitRunRe        = regexp.MustCompile(`\d+`)
	pageNumberTokenRe = regexp.MustCompile(`(?i)\b(?:page|pg\.?|p\.)\s*\d+(?:\s*(?:of|/)\s*\d+)?\b`)
)

func removeStandalonePageNumbersFromSlice(segments []string) []string {
	out := make([]string, len(segments))
	for i, seg := range segments {
		out[i] = removeStandalonePageNumbers(seg)
	}
	return out
}

// removeStandalonePageNumbers strips lines that unambiguously represent page numbers.
func removeStandalonePageNumbers(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if isStandalonePageNumber(line) {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func isStandalonePageNumber(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > 80 {
		return false
	}
	for _, re := range standalonePageNumberPatterns {
		if re.MatchString(trimmed) {
			return true
		}
	}
	return false
}

// removeRepetitiveEdgeBoilerplate removes short, non-structural lines that repeat
// across the top or bottom edges of multiple pages/chunks.
func removeRepetitiveEdgeBoilerplate(segments []string) []string {
	if len(segments) < boilerplateMinDocs {
		return segments
	}

	split := make([][]string, len(segments))
	topCounts := make(map[string]int)
	bottomCounts := make(map[string]int)

	for i, seg := range segments {
		lines := strings.Split(seg, "\n")
		split[i] = lines

		seenTop := make(map[string]struct{})
		for _, idx := range nonEmptyEdgeIndices(lines, boilerplateEdgeLines, false) {
			if sig, ok := boilerplateSignature(lines[idx]); ok {
				if _, dup := seenTop[sig]; !dup {
					seenTop[sig] = struct{}{}
					topCounts[sig]++
				}
			}
		}

		seenBottom := make(map[string]struct{})
		for _, idx := range nonEmptyEdgeIndices(lines, boilerplateEdgeLines, true) {
			if sig, ok := boilerplateSignature(lines[idx]); ok {
				if _, dup := seenBottom[sig]; !dup {
					seenBottom[sig] = struct{}{}
					bottomCounts[sig]++
				}
			}
		}
	}

	topBoilerplate := repeatedSignatures(topCounts, len(segments))
	bottomBoilerplate := repeatedSignatures(bottomCounts, len(segments))
	if len(topBoilerplate) == 0 && len(bottomBoilerplate) == 0 {
		return segments
	}

	out := make([]string, len(segments))
	for i, lines := range split {
		removeIdx := make(map[int]struct{})

		for _, idx := range nonEmptyEdgeIndices(lines, boilerplateEdgeLines, false) {
			if sig, ok := boilerplateSignature(lines[idx]); ok {
				if _, drop := topBoilerplate[sig]; drop {
					removeIdx[idx] = struct{}{}
				}
			}
		}

		for _, idx := range nonEmptyEdgeIndices(lines, boilerplateEdgeLines, true) {
			if sig, ok := boilerplateSignature(lines[idx]); ok {
				if _, drop := bottomBoilerplate[sig]; drop {
					removeIdx[idx] = struct{}{}
				}
			}
		}

		if len(removeIdx) == 0 {
			out[i] = segments[i]
			continue
		}

		kept := make([]string, 0, len(lines)-len(removeIdx))
		for idx, line := range lines {
			if _, drop := removeIdx[idx]; drop {
				continue
			}
			kept = append(kept, line)
		}
		out[i] = strings.Join(kept, "\n")
	}

	return out
}

func repeatedSignatures(counts map[string]int, total int) map[string]struct{} {
	result := make(map[string]struct{})
	for sig, count := range counts {
		if count >= boilerplateMinDocs && count*2 >= total {
			result[sig] = struct{}{}
		}
	}
	return result
}

func nonEmptyEdgeIndices(lines []string, limit int, fromEnd bool) []int {
	indices := make([]int, 0, limit)
	if !fromEnd {
		for i := 0; i < len(lines) && len(indices) < limit; i++ {
			if strings.TrimSpace(lines[i]) != "" {
				indices = append(indices, i)
			}
		}
		return indices
	}

	for i := len(lines) - 1; i >= 0 && len(indices) < limit; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			indices = append(indices, i)
		}
	}
	return indices
}

func boilerplateSignature(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > boilerplateMaxLineLen {
		return "", false
	}

	// Never treat headings, clauses, bullets, tables, or key-value fields as removable boilerplate.
	if markdownHeadingRe.MatchString(trimmed) ||
		sectionHeadingRe.MatchString(trimmed) ||
		isListLine(trimmed) ||
		isTableLine(trimmed) ||
		isKeyValueLine(trimmed) {
		return "", false
	}

	// Only mask digits inside explicit page-number tokens so distinct dates,
	// amounts, policy references, and identifiers never collide.
	sig := strings.ToLower(collapseHorizontalWhitespace(trimmed))
	sig = pageNumberTokenRe.ReplaceAllStringFunc(sig, func(match string) string {
		return digitRunRe.ReplaceAllString(match, "#")
	})
	return sig, true
}
