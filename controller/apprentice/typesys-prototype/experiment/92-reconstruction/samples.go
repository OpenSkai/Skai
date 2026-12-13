package reconstruction

import (
	"strconv"
)

type Review struct {
	Source   string `json:"intent_source"`
	Reviewed bool   `json:"intent_reviewed"`
	Warning  string `json:"warning,omitempty"`
}

func IntentReview(source string) Review {
	r := Review{Source: source, Reviewed: source == "human" || source == "think"}
	if !r.Reviewed {
		r.Warning = "Unreviewed intent. The check compares implementations and cannot establish the intended behavior."
		if source == "comment" {
			r.Warning = "Intent imported from a comment without human review. A match only shows agreement with the original code on sampled inputs."
		}
	}
	return r
}

// Values are Go-quoted so invalid UTF-8, control bytes and empty strings
// survive JSON transport. Compared includes the first mismatch, if any.
type Samples struct {
	Total     int      `json:"total"`
	Compared  int      `json:"compared"`
	EdgeCases []string `json:"edge_cases"`
	Generator string   `json:"generator"`
}
type Counterexample struct {
	Index     int    `json:"index"`
	Input     string `json:"input"`
	Original  string `json:"original"`
	Candidate string `json:"candidate"`
}

var edges = []string{"", "\n", "\n\n", "a", "a\n", "a\n\n", "a\nb", "\r\n", "\x00", "\xff", "🍵\n世界", "\u2028", " \t\r"}

func SamplePlan() *Samples {
	s := &Samples{Generator: "Edge cases in order, then every byte string of length 2 through 6 over a, LF, CR and NUL, then 65,536 NUL bytes."}
	for _, edge := range edges {
		s.EdgeCases = append(s.EdgeCases, strconv.Quote(edge))
	}
	s.Total = len(edges) + 1
	for size := 2; size <= 6; size++ {
		s.Total += 1 << (2 * size)
	}
	return s
}
