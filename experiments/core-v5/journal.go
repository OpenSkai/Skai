package skai

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
)

const header = "skai-journal-v5\n"

const (
	kindCommit = "commit" // everything one request did, and its reply
	kindResult = "result" // Value came back from outside for Start
	kindFlush  = "flush"  // everything before this was about to be synced
)

type Record struct {
	Seq     int    `json:"seq"`
	Flushed int    `json:"flushed"` // the last flush known complete when this was written
	Kind    string `json:"kind"`

	// A commit. A mount that creates an instance has only Steps.
	ID     string `json:"id,omitempty"`
	Digest string `json:"digest,omitempty"` // of the request, to recognise a retry
	Handle string `json:"handle,omitempty"` // of the request, shared by all its changes
	Steps  []Step `json:"steps,omitempty"`
	Reply  *Body  `json:"reply,omitempty"`

	// A result.
	Start string `json:"start,omitempty"`
	Value Raw    `json:"value,omitempty"`
}

// Step is one thing a request did to Instance. It creates it if Program is
// set, starts outside work for it if Start is set, and otherwise adds Value.
type Step struct {
	Instance string            `json:"instance"`
	Program  string            `json:"program,omitempty"`
	With     map[string]string `json:"with,omitempty"`
	Value    Raw               `json:"value,omitempty"`
	Start    *Start            `json:"start,omitempty"`
}

type Start struct {
	Target string `json:"target"`
	Op     string `json:"op"`
	Args   Raw    `json:"args"`
	Then   string `json:"then"`
	View   []Seen `json:"view,omitempty"`
}

// Seen fixes an instance at a revision. Changes are only ever appended, so
// this is enough to rebuild a view later.
type Seen struct {
	Name     string `json:"name"` // as whoever asked for the view calls it
	Instance string `json:"instance"`
	Revision int    `json:"revision"`
}

// File is the part of *os.File the journal writes through.
type File interface {
	io.WriteCloser
	Sync() error
	Truncate(int64) error
}

// Journal is a header, then one "<sha256> <json>" line per record.
type Journal struct {
	file    File
	steps   *Steps
	seq     int
	flushed int   // seq of the last completed flush
	size    int64 // end of the last good record
	synced  int64 // end of the last completed sync
	excess  bool  // the file holds a bad tail beyond size

	syncs int
}

// openJournal reads and checks the journal without modifying an existing one.
// Call begin once the records have been accepted.
func openJournal(path string, wrap func(File) File, steps *Steps) (*Journal, []Record, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return nil, nil, err
	}
	j := &Journal{file: f, steps: steps}
	if wrap != nil {
		j.file = wrap(f)
	}
	records, err := j.load(f)
	if err == nil {
		err = syncDir(filepath.Dir(path))
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return j, records, nil
}

func (j *Journal) load(f *os.File) ([]Record, error) {
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, fmt.Errorf("journal is in use: %w", err)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(data, []byte(header)) {
		// The header is synced before any record, so a short one means the
		// first start was cut off. Anything else is not ours to truncate.
		if !bytes.HasPrefix([]byte(header), data) {
			return nil, errors.New("not a V5 journal, or its header is damaged")
		}
		j.excess = len(data) > 0
		return nil, nil
	}
	j.size = int64(len(header))
	j.synced = j.size
	var records []Record
	for rest := data[j.size:]; len(rest) > 0; {
		r, n, ok := decodeLine(rest)
		if !ok || r.Seq != j.seq+1 {
			if hasFlushPast(rest, j.seq+1) {
				return nil, fmt.Errorf("journal is corrupt at record %d, before the last completed flush", j.seq+1)
			}
			j.excess = true
			break
		}
		records = append(records, r)
		rest = rest[n:]
		j.seq = r.Seq
		j.size += int64(n)
		if r.Kind == kindFlush {
			j.flushed, j.synced = r.Seq, j.size
		}
	}
	return records, nil
}

func decodeLine(b []byte) (r Record, n int, ok bool) {
	n = bytes.IndexByte(b, '\n') + 1
	if n < 66 || b[64] != ' ' {
		return r, n, false
	}
	body := b[65 : n-1]
	if string(b[:64]) != fmt.Sprintf("%x", sha256.Sum256(body)) || json.Unmarshal(body, &r) != nil {
		return r, n, false
	}
	return r, n, true
}

var lineStart = regexp.MustCompile(`[0-9a-f]{64} \{`)

// hasFlushPast looks for an intact later record proving that a flush covered
// seq. It searches for line starts because the damage may have hit a newline.
//
// A flush record is written just before its sync, so finding one does not
// strictly prove the sync finished. Refusing is the safe side of that doubt.
func hasFlushPast(b []byte, seq int) bool {
	for _, at := range lineStart.FindAllIndex(b, -1) {
		if r, _, ok := decodeLine(b[at[0]:]); ok && (r.Kind == kindFlush && r.Seq > seq || r.Flushed >= seq) {
			return true
		}
	}
	return false
}

// begin drops a bad tail and makes everything recovered durable. Records read
// back after a kill may exist only in the page cache, so this always syncs.
func (j *Journal) begin() error {
	if j.excess {
		if err := j.file.Truncate(j.size); err != nil {
			return err
		}
	}
	if j.size == 0 {
		if err := j.write([]byte(header)); err != nil {
			return err
		}
	}
	if j.flushed < j.seq {
		return j.flush()
	}
	return j.sync()
}

func (j *Journal) append(r Record) (Record, error) {
	r.Seq, r.Flushed = j.seq+1, j.flushed
	body := encode(r)
	if err := j.write(fmt.Appendf(nil, "%x %s\n", sha256.Sum256(body), body)); err != nil {
		return r, err
	}
	return r, nil
}

func (j *Journal) write(line []byte) error {
	j.steps.hit()
	if _, err := j.file.Write(line); err != nil {
		return fmt.Errorf("journal write: %w", err)
	}
	if j.size > 0 {
		j.seq++
	}
	j.size += int64(len(line))
	j.steps.hit()
	return nil
}

// flush makes every earlier record durable, from every instance.
func (j *Journal) flush() error {
	if j.size == j.synced {
		return nil
	}
	if _, err := j.append(Record{Kind: kindFlush}); err != nil {
		return err
	}
	return j.sync()
}

func (j *Journal) sync() error {
	j.steps.hit()
	if err := j.file.Sync(); err != nil {
		return fmt.Errorf("journal sync: %w", err)
	}
	j.syncs++
	j.synced, j.flushed = j.size, j.seq
	j.steps.hit()
	return nil
}

func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// Steps counts the points where a test can kill the supervisor. Callers hold
// the supervisor's lock, so no other record can land while it cuts the file.
type Steps struct {
	count, crashAt int
	loseUnflushed  bool
	journal        *Journal
}

func (s *Steps) hit() {
	s.count++
	if s.count != s.crashAt {
		return
	}
	if s.loseUnflushed && s.journal != nil {
		_ = s.journal.file.Truncate(s.journal.synced)
	}
	_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
	select {}
}
