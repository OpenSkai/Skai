package reconstruction

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const evidenceDir = ".skyra/conversion"

// Evidence contains no generated source, test output, or model transcript.
// A verification is about a particular input node and candidate, not every
// implementation of the intent.
type Evidence struct {
	Review         *Review         `json:"review,omitempty"`
	Samples        *Samples        `json:"samples,omitempty"`
	Counterexample *Counterexample `json:"counterexample,omitempty"`
	Time           time.Time       `json:"time"`
	Tree           string          `json:"tree_id"`
	Branch         string          `json:"branch"`
	Head           string          `json:"head"`
	Node           string          `json:"node_id"`
	Revision       string          `json:"revision"`
	Candidate      string          `json:"candidate_sha256"`
	Action         string          `json:"action"`
	Outcome        string          `json:"outcome"`
	Verified       string          `json:"verified_inputs,omitempty"`
	Version        string          `json:"version,omitempty"`
}

func (p Report) VerificationOutcome() string {
	if p.Verified != "" {
		return "matched"
	}
	if p.Counterexample != nil {
		return "divergent"
	}
	return "failed"
}
func record(root *os.Root, op string, q Request, p Report) error {
	e := Evidence{Review: &p.Review, Samples: p.Samples, Counterexample: p.Counterexample, Time: time.Now().UTC(), Tree: q.TreeID, Branch: q.Branch, Head: q.Head, Node: q.Node, Revision: q.Revision, Candidate: digest([]byte(p.Candidate)), Action: op, Outcome: "generated", Verified: p.Verified, Version: p.Version}
	switch op {
	case "verify":
		e.Outcome = p.VerificationOutcome()
	case "build":
		e.Outcome = "built"
	case "apply":
		e.Outcome = "applied"
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err = root.MkdirAll(evidenceDir, 0700); err != nil {
		return err
	}
	tmp := filepath.Join(evidenceDir, ".pending-"+rand.Text())
	if err = root.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	defer root.Remove(tmp)
	return root.Rename(tmp, filepath.Join(evidenceDir, digest(data)+".json"))
}

// ReadEvidence never creates storage. Incomplete or corrupt records must
// not silently turn into a claim that a project has no prior checks.
func ReadEvidence(root *os.Root, tree string) (map[string][]Evidence, error) {
	byNode := map[string][]Evidence{}
	dir, err := root.OpenRoot(evidenceDir)
	if os.IsNotExist(err) {
		return byNode, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if !entry.Type().IsRegular() {
			return nil, fmt.Errorf("invalid evidence file %s", entry.Name())
		}
		data, err := dir.ReadFile(entry.Name())
		if err != nil {
			return nil, err
		}
		var e Evidence
		if entry.Name() != digest(data)+".json" || json.Unmarshal(data, &e) != nil || e.Node == "" || e.Revision == "" {
			return nil, fmt.Errorf("invalid conversion record %s", entry.Name())
		}
		if e.Tree == tree {
			byNode[e.Node] = append(byNode[e.Node], e)
		}
	}
	for _, list := range byNode {
		sort.SliceStable(list, func(i, j int) bool { return list[i].Time.After(list[j].Time) })
	}
	return byNode, nil
}
