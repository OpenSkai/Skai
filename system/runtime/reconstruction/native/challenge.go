package reconstruction

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"os"
	"path/filepath"
	"skyra/system/runtime/steps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	project "skyra/system/runtime/project"
)

//go:embed challenge.star
var challengeImage string

type ChallengeCase struct {
	Input    string `json:"input"`
	Expected any    `json:"expected,omitempty"`
	Unsure   bool   `json:"unsure,omitempty"`
}
type Challenge struct {
	Cases  []ChallengeCase `json:"cases,omitempty"`
	Inputs []string        `json:"inputs"`
	Hash   string          `json:"challenge_sha256"`
}

// Scope the saved inputs to the slot and contract, independent of which
// implementation is installed. No workspace identities go to the writer.
func challengePath(s *project.Snapshot, id string) string {
	n := s.Project.Nodes[id]
	key, _ := json.Marshal([]string{s.Project.ID, id, n.Signature, n.Intent})
	return filepath.Join(".skyra", "challenges", digest(key)+".json")
}

func parseChallenge(data []byte) (Challenge, error) {
	var values []any
	if !utf8.Valid(data) || json.Unmarshal(data, &values) != nil || len(values) == 0 {
		return Challenge{}, errors.New("expected a nonempty JSON array of input strings")
	}
	var result Challenge
	seen := map[string]bool{}
	for _, v := range values {
		input, ok := v.(string)
		if !ok {
			return Challenge{}, errors.New("challenge inputs must be strings")
		}
		if !seen[input] {
			result.Inputs = append(result.Inputs, input)
			seen[input] = true
		}
	}
	raw, _ := json.Marshal(result.Inputs)
	result.Hash = digest(raw)
	return result, nil
}

// Only checked scalar values are ever formatted into a generated test.
func parseCases(raw []byte, signature string) (Challenge, error) {
	var result Challenge
	start := strings.Index(signature, "(")
	if start < 0 {
		return result, errors.New("missing function signature")
	}
	expr, err := parser.ParseExpr("func" + signature[start:])
	ft, ok := expr.(*ast.FuncType)
	if err != nil || !ok || ft.Results == nil || len(ft.Results.List) != 1 {
		return result, errors.New("unsupported challenge signature")
	}
	ident, ok := ft.Results.List[0].Type.(*ast.Ident)
	if !ok {
		return result, errors.New("unsupported challenge result")
	}
	var rows []struct {
		Input    *string         `json:"input"`
		Expected json.RawMessage `json:"expected"`
		Unsure   bool            `json:"unsure"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if !utf8.Valid(raw) || !json.Valid(raw) || dec.Decode(&rows) != nil || len(rows) == 0 {
		return result, errors.New("expected a JSON array of challenge cases")
	}
	seen := map[string]bool{}
	for i, row := range rows {
		if row.Input == nil || seen[*row.Input] || (row.Expected != nil) == row.Unsure {
			return Challenge{}, fmt.Errorf("case %d needs a unique string input and either expected or unsure", i)
		}
		seen[*row.Input] = true
		c := ChallengeCase{Input: *row.Input, Unsure: row.Unsure}
		if !row.Unsure {
			switch ident.Name {
			case "bool":
				var v bool
				err = json.Unmarshal(row.Expected, &v)
				c.Expected = v
			case "string":
				var v string
				err = json.Unmarshal(row.Expected, &v)
				c.Expected = v
			case "int":
				var v int
				v, err = strconv.Atoi(string(row.Expected))
				c.Expected = v
			default:
				return Challenge{}, errors.New("unsupported challenge result")
			}
			if err != nil || string(row.Expected) == "null" {
				return Challenge{}, fmt.Errorf("case %d requires a %s expectation", i, ident.Name)
			}
		}
		result.Inputs = append(result.Inputs, c.Input)
		result.Cases = append(result.Cases, c)
	}
	canonical, _ := json.Marshal(result.Cases)
	result.Hash = digest(canonical)
	return result, nil
}

func ReadChallenge(r *os.Root, s *project.Snapshot, id string) (Challenge, error) {
	return readChallenge(r, s, id, false)
}

// A speculative suite becomes current only when an accepted commit names
// its digest. Rejected drafts cannot invalidate existing verification.
func readChallenge(r *os.Root, s *project.Snapshot, id string, draft bool) (Challenge, error) {
	path := challengePath(s, id)
	raw, err := r.ReadFile(path + ".cases")
	if err == nil {
		return parseCases(raw, s.Project.Nodes[id].Signature)
	}
	if !os.IsNotExist(err) {
		return Challenge{}, err
	}
	if data, e := r.ReadFile(path + ".draft"); e == nil {
		if draft {
			return parseCases(data, s.Project.Nodes[id].Signature)
		}
		for _, commit := range s.Project.Commits {
			if commit.Decision.Status != "accepted" {
				continue
			}
			for _, c := range commit.Proposal.Changes {
				if c.Node == id && c.Source != nil && c.Source.Plan != nil && c.Source.ChallengeSHA == digest(data) {
					return parseCases(data, s.Project.Nodes[id].Signature)
				}
			}
		}
	} else if !os.IsNotExist(e) {
		return Challenge{}, e
	}
	raw, err = r.ReadFile(path)
	if os.IsNotExist(err) {
		return Challenge{}, nil
	}
	if err != nil {
		return Challenge{}, err
	}
	return parseChallenge(raw)
}

func GenerateChallenge(ctx context.Context, r *os.Root, s *project.Snapshot, id string, ask Ask) (Challenge, error) {
	return generateChallenge(ctx, r, s, id, ask, false)
}
func generateChallenge(ctx context.Context, r *os.Root, s *project.Snapshot, id string, ask Ask, draft bool) (Challenge, error) {
	if reason := IneligibleReason(r, s, id); reason != "" {
		return Challenge{}, errors.New(reason)
	}
	prior, err := readChallenge(r, s, id, draft)
	if err == nil && len(prior.Cases) > 0 {
		steps.ExistingChallenge(ctx, prior.Hash)
	}
	if err != nil || len(prior.Cases) > 0 {
		return prior, err
	}
	n := s.Project.Nodes[id]
	input := struct {
		Signature, Intent string
		Inputs            []string `json:"Inputs,omitempty"`
	}{n.Signature, s.Project.Intents[n.Intent], prior.Inputs}
	text, err := isolatedAct(ctx, challengeImage, "inputs.json", input.Intent, input, ask)
	if err != nil {
		return Challenge{}, err
	}
	c, err := parseCases([]byte(text), n.Signature)
	if err != nil {
		return Challenge{}, fmt.Errorf("isolated test writer: %w", err)
	}
	if len(prior.Inputs) > 0 && !slices.Equal(prior.Inputs, c.Inputs) {
		return Challenge{}, errors.New("isolated test writer changed the saved inputs")
	}
	path := challengePath(s, id) + ".cases"
	if draft {
		path = challengePath(s, id) + ".draft"
	}
	raw, _ := json.Marshal(c.Cases)
	err = steps.Publish(ctx, "challenge", "", path, raw, func() error {
		dir := filepath.Dir(path)
		if err = r.MkdirAll(dir, 0700); err != nil {
			return err
		}
		tmp := filepath.Join(dir, ".pending-"+rand.Text())
		defer r.Remove(tmp)
		if err = r.WriteFile(tmp, raw, 0600); err != nil {
			return err
		}
		// Publish once, including when two conversations request the same suite.
		return r.Link(tmp, path)
	})
	if os.IsExist(err) {
		return readChallenge(r, s, id, draft)
	}
	if err != nil {
		return Challenge{}, err
	}
	return c, nil
}
