// Package journal stores system-only, single-writer run logs.
package journal

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"skyra/system/kernel/run"
	"syscall"
)

type Journal interface {
	Records() ([]run.Record, error)
	Commit(run.Record) error
}
type File struct {
	file   *os.File
	failed error
}

func Open(name string) (*File, error) {
	f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	d, err := os.Open(filepath.Dir(name))
	if err == nil {
		err = d.Sync()
		d.Close()
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return &File{file: f}, nil
}
func (f *File) Close() error { return f.file.Close() }
func (f *File) Records() ([]run.Record, error) {
	if _, err := f.file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	var records []run.Record
	r := bufio.NewReader(f.file)
	for {
		line, err := r.ReadBytes('\n')
		if err == io.EOF && len(line) == 0 {
			return records, nil
		}
		if err != nil {
			return nil, errors.New("incomplete journal, reconcile tail before recovery")
		}
		var rec run.Record
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&rec); err != nil || rec.Format != run.Format || dec.Decode(new(any)) != io.EOF {
			return nil, errors.New("invalid system journal")
		}
		records = append(records, rec)
	}
}
func (f *File) Commit(rec run.Record) error {
	if f.failed != nil {
		return f.failed
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if _, err = f.file.Write(append(b, '\n')); err == nil {
		err = f.file.Sync()
	}
	f.failed = err
	return err
}
