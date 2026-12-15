// Package conversion binds human review to staged inputs and evidence.
package conversion

import (
	"errors"
	"skyra/system/kernel/node"
	"skyra/system/runtime/reconstruction"
)

type Settings struct {
	Focus    string
	NativeGo bool
}
type Candidate struct {
	Revision, Path, Original, Candidate, Intent, Staged string
	Settings                                            Settings
}
type Review struct {
	Inputs         Candidate
	Evidence       reconstruction.Evidence
	ApprovedDigest string
}

func (r Review) Digest() string { r.ApprovedDigest = ""; return node.Digest(r) }
func (r Review) Check(current Candidate) error {
	if current != r.Inputs || current.Revision == "" || current.Staged == "" || current.Intent == "" || r.ApprovedDigest != r.Digest() {
		return errors.New("missing or stale human review")
	}
	if !r.Evidence.Matched() || r.Evidence.Inputs != node.Digest(current) {
		return errors.New("missing matching verification evidence")
	}
	return nil
}
