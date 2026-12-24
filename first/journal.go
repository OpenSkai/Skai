package first

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

type crossing struct {
	N      int   `json:"n"`
	Fn     H     `json:"fn"`
	Input  H     `json:"input"`
	Output H     `json:"output,omitempty"`
	Deps   []int `json:"deps,omitempty"`
	Of     int   `json:"of,omitempty"`
}

type batch struct {
	Seq       int        `json:"seq"`
	Request   Request    `json:"request"`
	Reply     Reply      `json:"reply"`
	Crossings []crossing `json:"crossings"`
	Prev      string     `json:"prev"`
	Digest    string     `json:"sha256,omitempty"`
}

func (b batch) last() crossing { return b.Crossings[len(b.Crossings)-1] }

// The chain detects damaged or rearranged lines. A valid prefix by itself
// cannot prove that no later line was lost.
func (b batch) checksum() (string, error) {
	b.Digest = ""
	raw, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	return H(raw).ID(), nil
}

func Open(path string, c Config) (*Store, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	s := &Store{file: f, cfg: c, history: make(map[string][]Cell), replies: make(map[identity]int), running: make(map[identity]*call)}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
		err = s.recover()
	}
	if err == nil {
		var dir *os.File
		dir, err = os.Open(filepath.Dir(path))
		if err == nil {
			err = dir.Sync()
			dir.Close()
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return s, nil
}

// A newline seals one batch. Even a complete line might still be in the
// page cache after a kill, so sync before acknowledging any recovered reply.
func (s *Store) recover() error {
	r := bufio.NewReader(s.file)
	var size int64
	for {
		line, err := r.ReadBytes('\n')
		if err == io.EOF {
			if len(line) > 0 {
				if err = s.file.Truncate(size); err != nil {
					return err
				}
			}
			return s.file.Sync()
		}
		if err != nil {
			return err
		}
		var b batch
		if err := json.Unmarshal(line, &b); err != nil {
			return fmt.Errorf("journal at byte %d: %w", size, err)
		}
		sum, err := b.checksum()
		canonical, _ := json.Marshal(b)
		if err != nil || b.Seq != len(s.log)+1 || b.Prev != s.digest() || sum != b.Digest || !bytes.Equal(line[:len(line)-1], canonical) || len(b.Crossings) == 0 {
			return fmt.Errorf("corrupt journal at byte %d", size)
		}
		if err := s.apply(b); err != nil {
			return err
		}
		size += int64(len(line))
	}
}

func (s *Store) digest() string {
	if len(s.log) == 0 {
		return ""
	}
	return s.log[len(s.log)-1].Digest
}

func (s *Store) hook(stage string) {
	if s.cfg.Hook != nil {
		s.cfg.Hook(stage)
	}
}

// Called under the publication lock. On any I/O failure only reopening
// can establish whether this batch was saved.
func (s *Store) append(b batch) error {
	if s.failed != nil {
		return s.failed
	}
	b.Prev = s.digest()
	digest, err := b.checksum()
	if err != nil {
		return err
	}
	b.Digest = digest
	line, err := json.Marshal(b)
	if err != nil {
		return err
	}
	s.hook("before-write")
	if _, s.failed = s.file.Write(append(line, '\n')); s.failed != nil {
		return s.failed
	}
	s.hook("after-write")
	if s.failed = s.file.Sync(); s.failed != nil {
		return s.failed
	}
	s.hook("after-sync")
	s.failed = s.apply(b)
	return s.failed
}

var errClosed = errors.New("store closed")
