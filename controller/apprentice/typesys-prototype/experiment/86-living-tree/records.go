package project

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
)

// Records are part of the reviewed proposal digest. They never enter an intent.
type DecisionRecord struct {
	Node           string     `json:"node,omitempty"`
	Question       string     `json:"question"`
	Alternatives   []string   `json:"alternatives"`
	Recommendation string     `json:"recommendation"`
	Reasoning      string     `json:"reasoning"`
	Confidence     string     `json:"confidence"`
	Evidence       []Citation `json:"evidence"`
}
type Citation struct {
	Ref      string `json:"ref"`
	Tool     string `json:"tool"`
	Snapshot string `json:"snapshot"`
}

func (d Draft) ValidateRecords() error {
	for _, r := range d.Records {
		if r.Node != "" && !slices.ContainsFunc(d.Changes, func(c Change) bool { return c.Node == r.Node }) {
			return errors.New("decision node must belong to this draft")
		}
		if len(r.Alternatives) == 0 || len(r.Evidence) == 0 {
			return errors.New("include alternatives and cited evidence")
		}
		for _, v := range append([]string{r.Question, r.Recommendation, r.Reasoning, r.Confidence}, r.Alternatives...) {
			if strings.TrimSpace(v) == "" {
				return errors.New("empty decision field")
			}
		}
		for _, c := range r.Evidence {
			if c.Ref == "" || c.Tool == "" || !json.Valid([]byte(c.Snapshot)) {
				return errors.New("invalid evidence snapshot")
			}
		}
	}
	return nil
}

// FileHistory returns file-level context at the scanned HEAD.
func FileHistory(r *os.Root, s *Snapshot, path string) ([]string, error) {
	if s.Head == "" || path == "" {
		return []string{}, nil
	}
	if !local(path) {
		return nil, errors.New("invalid history path")
	}
	b, err := git(r, "--literal-pathspecs", "log", "--no-ext-diff", "--no-textconv", "--no-show-signature", "-n", "20", "--format=%H%x09%as%x09%s", s.Head, "--", path)
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return []string{}, nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n"), nil
}

// RevisionPlan travels with the implementation and is covered by its receipt.
type RevisionPlan struct {
	Previous string      `json:"previous"`
	Intent   string      `json:"intent"`
	Allowed  []Allowance `json:"allowed,omitempty"`
}
type Allowance struct {
	Key      string `json:"key"`
	Decision int    `json:"decision"` // one-based index in Draft.Records
}

func (r *ImplementationReview) Ready() bool {
	return r != nil && (r.Status == "matched" || r.Status == "intentional")
}
