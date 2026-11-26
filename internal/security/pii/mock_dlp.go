package pii

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sync"
	"unicode"
	"unicode/utf8"
)

const defaultMockScope = "__default__"

type mockPIIPattern struct {
	infoType string
	pattern  *regexp.Regexp
	group    int
}

// Order matters: match contextual account/ID numbers and credit cards before phone numbers
// to avoid partial overlap or misclassification.
var mockPIIPatterns = []mockPIIPattern{
	{
		infoType: "EMAIL_ADDRESS",
		pattern:  regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`),
		group:    0,
	},
	{
		infoType: "ACCOUNT_NUMBER",
		pattern:  regexp.MustCompile(`(?i)\b(?:account\s+(?:number|no\.?|#)|acct\.?\s*(?:number|no\.?|#)?|a/c\s*(?:no\.?|#)?)\s*(?::|-|is)?\s*([A-Za-z0-9][A-Za-z0-9-]{5,19})\b`),
		group:    1,
	},
	{
		infoType: "ID_NUMBER",
		pattern:  regexp.MustCompile(`(?i)\b(?:(?:national|tax|customer|govt|government)?\s*id\s+(?:number|no\.?|#)|id|ssn|pan|passport(?:\s+(?:number|no\.?|#))?)\s*(?::|-|is)?\s*([A-Za-z0-9][A-Za-z0-9-]{4,19})\b`),
		group:    1,
	},
	{
		infoType: "ID_NUMBER",
		pattern:  regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`),
		group:    0,
	},
	{
		infoType: "CREDIT_CARD_NUMBER",
		pattern:  regexp.MustCompile(`\b(?:\d[ -]*?){13,19}\b`),
		group:    0,
	},
	{
		infoType: "PHONE_NUMBER",
		pattern:  regexp.MustCompile(`(?:\+?\d{1,3}[\s.-]?)?(?:\(\d{2,4}\)|\d{2,4})[\s.-]\d{3,4}[\s.-]\d{3,4}|\+\d{10,15}|\d{10,12}`),
		group:    0,
	},
	{
		infoType: "PERSON_NAME",
		pattern:  regexp.MustCompile(`\b(?:[Mm]y name is|[Nn]ame:|[Cc]ustomer:|[Aa]ccount [Hh]older:|[Ii] am|[Ii]'m)\s+([A-Z][a-z]+(?:\s+[A-Z][a-z]+){0,2})\b`),
		group:    1,
	},
}

var mockTokenPattern = regexp.MustCompile(fmt.Sprintf(`%s\(MOCK:[A-Z_]+:[0-9a-f]{10}\)`, SurrogateType))

type mockValueKey struct {
	infoType string
	value    string
}

// MockDLPClient provides deterministic, in-memory PII tokenization for local development.
type MockDLPClient struct {
	mu             sync.Mutex
	tokensToValues map[string]map[string]string
	valuesToTokens map[string]map[mockValueKey]string
}

// NewMockDLPClient creates an empty MockDLPClient.
func NewMockDLPClient() *MockDLPClient {
	return &MockDLPClient{
		tokensToValues: make(map[string]map[string]string),
		valuesToTokens: make(map[string]map[mockValueKey]string),
	}
}

// Tokenize replaces recognized PII values with deterministic scoped surrogate tokens.
func (c *MockDLPClient) Tokenize(_ context.Context, text, interactionID string) (string, error) {
	scope := interactionID
	if scope == "" {
		scope = defaultMockScope
	}

	result := text
	for _, spec := range mockPIIPatterns {
		result = c.replacePattern(result, scope, spec)
	}
	return result, nil
}

// Detokenize replaces mock surrogate tokens in text with their original values.
func (c *MockDLPClient) Detokenize(_ context.Context, text, interactionID string) (string, error) {
	scope := interactionID
	if scope == "" {
		scope = defaultMockScope
	}

	c.mu.Lock()
	tokenMap := c.tokensToValues[scope]
	c.mu.Unlock()
	if len(tokenMap) == 0 {
		return text, nil
	}

	return mockTokenPattern.ReplaceAllStringFunc(text, func(token string) string {
		c.mu.Lock()
		defer c.mu.Unlock()
		if original, ok := c.tokensToValues[scope][token]; ok {
			return original
		}
		return token
	}), nil
}

func (c *MockDLPClient) replacePattern(input, scope string, spec mockPIIPattern) string {
	indices := spec.pattern.FindAllStringSubmatchIndex(input, -1)
	if len(indices) == 0 {
		return input
	}

	var out []byte
	last := 0
	for _, idx := range indices {
		fullStart, fullEnd := idx[0], idx[1]
		if spec.infoType == "PHONE_NUMBER" && !validPhoneBoundaries(input, fullStart, fullEnd) {
			continue
		}

		groupStart, groupEnd := idx[2*spec.group], idx[2*spec.group+1]
		if groupStart < 0 || groupEnd < 0 {
			continue
		}

		value := input[groupStart:groupEnd]
		token := c.getOrCreateToken(scope, spec.infoType, value)

		out = append(out, input[last:groupStart]...)
		out = append(out, token...)
		out = append(out, input[groupEnd:fullEnd]...)
		last = fullEnd
	}
	out = append(out, input[last:]...)
	return string(out)
}

func validPhoneBoundaries(text string, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRuneInString(text[:start])
		if isWordRune(r) || r == ':' {
			return false
		}
	}
	if end < len(text) {
		r, _ := utf8.DecodeRuneInString(text[end:])
		if isWordRune(r) {
			return false
		}
	}
	return true
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func (c *MockDLPClient) getOrCreateToken(scope, infoType, value string) string {
	key := mockValueKey{infoType: infoType, value: value}

	c.mu.Lock()
	defer c.mu.Unlock()

	valueMap, ok := c.valuesToTokens[scope]
	if !ok {
		valueMap = make(map[mockValueKey]string)
		c.valuesToTokens[scope] = valueMap
	}
	if existing, exists := valueMap[key]; exists {
		return existing
	}

	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%s", scope, infoType, value)))
	digest := hex.EncodeToString(sum[:])[:10]
	token := fmt.Sprintf("%s(MOCK:%s:%s)", SurrogateType, infoType, digest)

	valueMap[key] = token
	if _, ok := c.tokensToValues[scope]; !ok {
		c.tokensToValues[scope] = make(map[string]string)
	}
	c.tokensToValues[scope][token] = value
	return token
}
