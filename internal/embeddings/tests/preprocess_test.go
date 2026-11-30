package tests

import (
	"reflect"
	"strings"
	"testing"

	"aegis/internal/embeddings"
)

func TestPreprocessDocument_EmptyAndWhitespace(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: ""},
		{name: "spaces and tabs", input: "   \t  \t ", want: ""},
		{name: "blank lines only", input: "\r\n\n\v\r  ", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := embeddings.PreprocessDocument(tc.input); got != tc.want {
				t.Fatalf("PreprocessDocument(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestPreprocessDocument_UnicodeAndArtifactNormalization(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "line endings normalized",
			input: "alpha\r\nbeta\rgamma\vdelta",
			want:  "alpha beta gamma delta",
		},
		{
			name:  "NFC normalization",
			input: "Cafe\u0301 resume\u0301",
			want:  "Caf\u00e9 resum\u00e9",
		},
		{
			name:  "PDF ligatures expanded",
			input: "\uFB01nancial \uFB02ow o\uFB03cer e\uFB00ect wa\uFB04e \uFB05ep \uFB06ar",
			want:  "financial flow officer effect waffle step star",
		},
		{
			name:  "typographic quotes and dashes",
			input: "\u2018a\u2019 \u201Ab\u201B \u201Cc\u201D \u201Ed\u201F x\u2010y\u2011z\u22121",
			want:  `'a' 'b' "c" "d" x-y-z-1`,
		},
		{
			name:  "invisible artifacts and bidi controls stripped",
			input: "soft\u00ADhy\u200Bphen\u200E\u200F\u2060\uFEFF\u202A\u202E\u2066\u2069ok",
			want:  "softhyphenok",
		},
		{
			name:  "null and control characters stripped",
			input: "hello\x00\x01\x07\x1Bworld",
			want:  "helloworld",
		},
		{
			name:  "invalid UTF-8 bytes stripped",
			input: string([]byte{'o', 'k', 0xff, '!', 0xfe}),
			want:  "ok!",
		},
		{
			name:  "unicode spaces normalized and collapsed",
			input: "a\u00A0b\u1680c\u2000d\u200Ae\u202Ff\u205Fg\u3000h",
			want:  "a b c d e f g h",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := embeddings.PreprocessDocument(tc.input); got != tc.want {
				t.Fatalf("PreprocessDocument(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestPreprocessDocument_WhitespaceAndTableAlignment(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "prose horizontal whitespace collapsed and trimmed",
			input: "  hello     world   \n\n\n\n  next    line  ",
			want:  "hello world\n\nnext line",
		},
		{
			name:  "pipe table preserves internal spacing",
			input: "  | Tenure   | Rate   |  \n  | -------- | ------ |  \n  | 1 Year   | 6.50%  |  ",
			want:  "| Tenure   | Rate   |\n| -------- | ------ |\n| 1 Year   | 6.5%  |",
		},
		{
			name:  "leading spaces do not trigger table detection",
			input: "   hello     world   \n\t\tindented   prose",
			want:  "hello world indented prose",
		},
		{
			name:  "single-tab prose line collapses horizontal whitespace",
			input: "hello\tworld\nNote:\tInterest is paid quarterly.",
			want:  "hello world\nNote: Interest is paid quarterly.",
		},
		{
			name:  "three-column tab table preserved",
			input: "Tenure\tGeneral\tSenior\n1 Year\t6.50%\t7.00%",
			want:  "Tenure\tGeneral\tSenior\n1 Year\t6.5%\t7%",
		},
		{
			name:  "double-tab sentence prose collapses",
			input: "Note:\t\tSee clause 2.\nSummary\t\tDetails apply.",
			want:  "Note: See clause 2.\nSummary Details apply.",
		},
		{
			name:  "tab-separated table preserved",
			input: "Tenure\t\tRate\n1 Year\t\t6.50%",
			want:  "Tenure\t\tRate\n1 Year\t\t6.5%",
		},
		{
			name:  "space-aligned table with two wide gaps preserved",
			input: "  Col A   Col B   Col C\n  100     200     300",
			want:  "Col A   Col B   Col C\n100     200     300",
		},
		{
			name:  "whitespace-only lines become empty and collapse",
			input: "para one\n   \t   \n\t\n\npara two",
			want:  "para one\n\npara two",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := embeddings.PreprocessDocument(tc.input); got != tc.want {
				t.Fatalf("PreprocessDocument(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestPreprocessDocument_LineWrapRepair(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "joins wrapped prose lines",
			input: "Deposits insured up to\nthe statutory limit",
			want:  "Deposits insured up to the statutory limit",
		},
		{
			name:  "joins hyphenated lowercase word wrap",
			input: "This is a regula-\ntory requirement.",
			want:  "This is a regulatory requirement.",
		},
		{
			name:  "does not dehyphenate before uppercase",
			input: "This is a well-\nKnown rule.",
			want:  "This is a well- Known rule.",
		},
		{
			name:  "does not dehyphenate digits",
			input: "Reference 123-\nabc applies.",
			want:  "Reference 123- abc applies.",
		},
		{
			name:  "preserves paragraph break",
			input: "First paragraph\n\nSecond paragraph",
			want:  "First paragraph\n\nSecond paragraph",
		},
		{
			name:  "preserves line ending in colon",
			input: "Eligibility criteria:\nResident individuals",
			want:  "Eligibility criteria:\nResident individuals",
		},
		{
			name:  "preserves line ending in semicolon",
			input: "Submit identity proof;\nSubmit address proof",
			want:  "Submit identity proof;\nSubmit address proof",
		},
		{
			name:  "keeps short sentence separate from uppercase next line",
			input: "Short sentence.\nNext sentence starts here.",
			want:  "Short sentence.\nNext sentence starts here.",
		},
		{
			name:  "joins short sentence when next line starts lowercase",
			input: "Short e.g.\ncontinued here",
			want:  "Short e.g. continued here",
		},
		{
			name:  "joins long sentence with uppercase next line",
			input: "This sentence intentionally exceeds sixty characters right here.\nWrapped continuation.",
			want:  "This sentence intentionally exceeds sixty characters right here. Wrapped continuation.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := embeddings.PreprocessDocument(tc.input); got != tc.want {
				t.Fatalf("PreprocessDocument(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestPreprocessDocument_PreservesStructure(t *testing.T) {
	input := strings.Join([]string{
		"# Master Circular",
		"Overview text",
		"DEPOSITORS RIGHTS",
		"Section 4.2: Interest Payment",
		"Clause IV. General terms",
		"Policy Number: POL-2026-01",
		"The following apply:",
		"- First bullet",
		"• Second bullet",
		"1. First numbered",
		"(a) Sub item",
		"iv. Roman item",
		"| Term | Yield |",
		"| ---- | ----- |",
		"| 1Y   | 7.0%  |",
	}, "\n")

	want := strings.Replace(input, "7.0%", "7%", 1)
	if got := embeddings.PreprocessDocument(input); got != want {
		t.Fatalf("structural lines were modified:\ngot:\n%s\n\nwant:\n%s", got, want)
	}
}

func TestPreprocessDocument_StandalonePageNumbersRemoved(t *testing.T) {
	input := strings.Join([]string{
		"Opening clause.",
		"Page 1",
		"Page 2 of 10",
		"Page 3/10",
		"p. 4",
		"p. 5 of 10",
		"- 6 -",
		"Confidential - Page 7 of 10",
		"Internal Use Only | Page 8",
		"Closing clause.",
	}, "\n")

	want := "Opening clause.\nClosing clause."
	if got := embeddings.PreprocessDocument(input); got != want {
		t.Fatalf("PreprocessDocument() = %q, want %q", got, want)
	}
}

func TestPreprocessDocument_FormFeedBoilerplateRemoval(t *testing.T) {
	pages := []string{
		"Acme Bank Policy - Page 1 of 3\nFirst page content\nPage 1 of 3\nFooter notice 2026",
		"Acme Bank Policy - Page 2 of 3\nSecond page content\nPage 2 of 3\nFooter notice 2026",
		"Acme Bank Policy - Page 3 of 3\nThird page content\nPage 3 of 3\nFooter notice 2026",
	}
	input := strings.Join(pages, "\f")
	want := "First page content\n\nSecond page content\n\nThird page content"

	if got := embeddings.PreprocessDocument(input); got != want {
		t.Fatalf("PreprocessDocument() = %q, want %q", got, want)
	}
}

func TestPreprocessDocuments_EmptyAndNil(t *testing.T) {
	if got := embeddings.PreprocessDocuments(nil); got != nil {
		t.Fatalf("PreprocessDocuments(nil) = %#v, want nil", got)
	}
	if got := embeddings.PreprocessDocuments([]string{}); got != nil {
		t.Fatalf("PreprocessDocuments([]) = %#v, want nil", got)
	}
}

func TestPreprocessDocuments_BatchBoilerplateAndImmutability(t *testing.T) {
	t.Run("removes repeating edge boilerplate before line-wrap repair without mutating input", func(t *testing.T) {
		input := []string{
			"Bank Header - Page 1 of 4\nBody A\nPage 1 of 4\nConfidential Footer",
			"Bank Header - Page 2 of 4\nBody B\nPage 2 of 4\nConfidential Footer",
			"Bank Header - Page 3 of 4\nBody C\nPage 3 of 4\nConfidential Footer",
			"Bank Header - Page 4 of 4\nBody D\nPage 4 of 4\nConfidential Footer",
		}
		snapshot := append([]string(nil), input...)

		want := []string{"Body A", "Body B", "Body C", "Body D"}
		got := embeddings.PreprocessDocuments(input)

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("PreprocessDocuments() = %#v, want %#v", got, want)
		}
		if !reflect.DeepEqual(input, snapshot) {
			t.Fatalf("input slice was mutated: got %#v, want %#v", input, snapshot)
		}
	})

	t.Run("does not collide on distinct policy references dates amounts or key-value fields", func(t *testing.T) {
		input := []string{
			"RBI/2025/001\n\nEffective Date: 01 Jan 2025\n\nMinimum balance Rs. 10,000",
			"RBI/2025/002\n\nEffective Date: 02 Feb 2025\n\nMinimum balance Rs. 20,000",
			"RBI/2025/003\n\nEffective Date: 03 Mar 2025\n\nMinimum balance Rs. 30,000",
		}
		want := []string{
			"RBI/2025/001\n\nEffective Date: 01 Jan 2025\n\nMinimum balance Rs. 10000",
			"RBI/2025/002\n\nEffective Date: 02 Feb 2025\n\nMinimum balance Rs. 20000",
			"RBI/2025/003\n\nEffective Date: 03 Mar 2025\n\nMinimum balance Rs. 30000",
		}

		if got := embeddings.PreprocessDocuments(input); !reflect.DeepEqual(got, want) {
			t.Fatalf("PreprocessDocuments() = %#v, want %#v", got, want)
		}
	})

	t.Run("does not remove repeated key-value metadata lines", func(t *testing.T) {
		input := []string{
			"Effective Date: 01 Jan 2025\n\nBody A.",
			"Effective Date: 01 Jan 2025\n\nBody B.",
			"Effective Date: 01 Jan 2025\n\nBody C.",
		}
		want := append([]string(nil), input...)

		if got := embeddings.PreprocessDocuments(input); !reflect.DeepEqual(got, want) {
			t.Fatalf("PreprocessDocuments() = %#v, want %#v", got, want)
		}
	})

	t.Run("does not remove boilerplate with fewer than 3 docs", func(t *testing.T) {
		input := []string{
			"Repeated Header\n\nBody A.",
			"Repeated Header\n\nBody B.",
		}
		want := []string{
			"Repeated Header\n\nBody A.",
			"Repeated Header\n\nBody B.",
		}

		if got := embeddings.PreprocessDocuments(input); !reflect.DeepEqual(got, want) {
			t.Fatalf("PreprocessDocuments() = %#v, want %#v", got, want)
		}
	})

	t.Run("does not remove lines repeated in fewer than half of docs", func(t *testing.T) {
		input := []string{
			"Sometimes Header\n\nBody alpha.",
			"Sometimes Header\n\nBody beta.",
			"Sometimes Header\n\nBody gamma.",
			"Delta header\n\nBody delta.",
			"Epsilon header\n\nBody epsilon.",
			"Zeta header\n\nBody zeta.",
			"Eta header\n\nBody eta.",
		}
		want := append([]string(nil), input...)

		if got := embeddings.PreprocessDocuments(input); !reflect.DeepEqual(got, want) {
			t.Fatalf("PreprocessDocuments() = %#v, want %#v", got, want)
		}
	})

	t.Run("preserves repeating structural and long edge lines", func(t *testing.T) {
		longLine := strings.Repeat("a", 121)
		input := []string{
			"# Repeated Heading\nSection 1: Scope\nBody 1\n- Shared bullet\n" + longLine,
			"# Repeated Heading\nSection 1: Scope\nBody 2\n- Shared bullet\n" + longLine,
			"# Repeated Heading\nSection 1: Scope\nBody 3\n- Shared bullet\n" + longLine,
		}
		want := append([]string(nil), input...)

		if got := embeddings.PreprocessDocuments(input); !reflect.DeepEqual(got, want) {
			t.Fatalf("PreprocessDocuments() = %#v, want %#v", got, want)
		}
	})
}

func TestPreprocessQuery(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: ""},
		{name: "whitespace only", input: "  \t\n  ", want: ""},
		{
			name:  "normalizes unicode ligatures punctuation and spaces",
			input: "  What\u2019s the \uFB01xed   deposit\u00A0\u200Brate in Cafe\u0301?  ",
			want:  "What's the fixed deposit rate in Caf\u00e9?",
		},
		{
			name:  "does not repair line wraps or dehyphenate",
			input: "regula-\ntory\nsecond line",
			want:  "regula-\ntory\nsecond line",
		},
		{
			name:  "does not strip standalone page numbers",
			input: "Page 1 of 5",
			want:  "Page 1 of 5",
		},
		{
			name:  "converts form feed to paragraph break without boilerplate removal",
			input: "Shared Header\nPage 1\fShared Header\nPage 2\fShared Header\nPage 3",
			want:  "Shared Header\nPage 1\n\nShared Header\nPage 2\n\nShared Header\nPage 3",
		},
		{
			name:  "collapses excess blank lines",
			input: "query line 1\n\n\n\nquery line 2",
			want:  "query line 1\n\nquery line 2",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := embeddings.PreprocessQuery(tc.input); got != tc.want {
				t.Fatalf("PreprocessQuery(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestNormalizeNumbers(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: ""},
		{name: "international grouping", input: "Limit is 50,000 and 1,000,000", want: "Limit is 50000 and 1000000"},
		{name: "indian grouping", input: "Corpus is 5,00,000 and 1,25,00,000.50", want: "Corpus is 500000 and 12500000.5"},
		{name: "trailing fractional zeros", input: "Rates: 10.50%, 7.00%, 6.25%, 0.50", want: "Rates: 10.5%, 7%, 6.25%, 0.5"},
		{name: "currencies signs and parentheses", input: "₹5,00,000 -$1,200.00 (€1,000.50) Rs.50,000", want: "₹500000 -$1200 (€1000.5) Rs.50000"},
		{name: "sentence-ending decimal", input: "The rate is 10.50.", want: "The rate is 10.5."},
		{name: "distinct values stay distinct", input: "50,000 vs 5,00,000 and 10.5% vs 10.05%", want: "50000 vs 500000 and 10.5% vs 10.05%"},
		{name: "dates preserved", input: "01/04/2025 2025-04-01 01.04.2025", want: "01/04/2025 2025-04-01 01.04.2025"},
		{name: "identifiers and codes preserved", input: "RBI/2025/001 POL-2026-100 1234-5678-9012 v1.10 001234567890", want: "RBI/2025/001 POL-2026-100 1234-5678-9012 v1.10 001234567890"},
		{name: "section and clause references preserved", input: "Section 4.10 and Clause 2.10 specify 10.50%", want: "Section 4.10 and Clause 2.10 specify 10.5%"},
		{name: "multi-dot references preserved", input: "See paragraph 1.2.10", want: "See paragraph 1.2.10"},
		{name: "malformed comma lists untouched", input: "Values 1,2,3 and 12,34", want: "Values 1,2,3 and 12,34"},
		{name: "compact numeric range untouched", input: "Band 50,000-1,00,000", want: "Band 50,000-1,00,000"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := embeddings.NormalizeNumbers(tc.input)
			if got != tc.want {
				t.Fatalf("NormalizeNumbers(%q) = %q, want %q", tc.input, got, tc.want)
			}
			// Verify idempotency.
			if twice := embeddings.NormalizeNumbers(got); twice != got {
				t.Fatalf("NormalizeNumbers not idempotent: %q -> %q", got, twice)
			}
		})
	}
}

func TestPreprocessing_NumericConsistencyAndIdempotency(t *testing.T) {
	docA := embeddings.PreprocessDocument("Minimum deposit is ₹5,00,000 at 10.50%.")
	docB := embeddings.PreprocessDocument("Minimum deposit is ₹500000 at 10.5%.")
	queryA := embeddings.PreprocessQuery("Minimum deposit is ₹5,00,000 at 10.50%.")
	queryB := embeddings.PreprocessQuery("Minimum deposit is ₹500000 at 10.5%.")

	if docA != docB || queryA != queryB || docA != queryA {
		t.Fatalf("numeric forms diverged: docA=%q docB=%q queryA=%q queryB=%q", docA, docB, queryA, queryB)
	}

	if got := embeddings.PreprocessDocument(docA); got != docA {
		t.Fatalf("PreprocessDocument not idempotent: %q -> %q", docA, got)
	}
	if got := embeddings.PreprocessQuery(queryA); got != queryA {
		t.Fatalf("PreprocessQuery not idempotent: %q -> %q", queryA, got)
	}
}
