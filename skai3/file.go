package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// disk is the part of *os.File the log writes through.
type disk interface {
	io.WriteCloser
	Sync() error
	Truncate(int64) error
}

// Tests replace this to make writes and syncs fail.
var wrapDisk = func(d disk) disk { return d }

// File is the log on disk. Any error from it ends the process: what is in memory
// is then ahead of the log, and the next start recovers from the log anyway.
type File struct {
	disk         disk
	size, synced int64
	syncs        int
	steps        *Steps
}

// openFile locks and reads a log. It changes nothing but to create an empty file.
func openFile(path string, steps *Steps) (*File, []byte, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return nil, nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, nil, fmt.Errorf("%s has a supervisor already: %w", path, err)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	file := &File{disk: wrapDisk(f), size: int64(len(data)), synced: int64(len(data)), steps: steps}
	steps.file = file
	return file, data, nil
}

// begin moves a torn last line out of the way, and syncs what was kept: after a
// kill it may be in the page cache only.
func (f *File) begin(path string, torn []byte) error {
	if len(torn) > 0 {
		// Written again if we are killed before the log itself is cut.
		if err := f.step(func() error { return writeSynced(path+".cut", torn) }); err != nil {
			return err
		}
		f.size -= int64(len(torn))
		f.synced = f.size
		if err := f.step(func() error { return f.disk.Truncate(f.size) }); err != nil {
			return err
		}
	}
	if f.size == 0 {
		if err := f.write([]byte(header)); err != nil {
			return err
		}
	}
	if err := f.sync(); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

func (f *File) write(line []byte) error {
	return f.step(func() error {
		_, err := f.disk.Write(line)
		f.size += int64(len(line))
		return err
	})
}

func (f *File) sync() error {
	return f.step(func() error {
		err := f.disk.Sync()
		if err == nil {
			f.syncs++
			f.synced = f.size
		}
		return err
	})
}

func (f *File) step(do func() error) error {
	f.steps.hit()
	if err := do(); err != nil {
		return err
	}
	f.steps.hit()
	return nil
}

func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// Steps counts the points where a test can kill the supervisor. Only the
// supervisor's own goroutine counts, so nothing is written while it cuts the file.
type Steps struct {
	count, crashAt int
	loseUnsynced   bool
	file           *File
}

func (s *Steps) hit() { s.hitAfter(func() {}) }

// hitAfter counts the point after something that goes on beside the supervisor. Only if it
// is to be killed there does it wait for that to be over.
func (s *Steps) hitAfter(over func()) {
	s.count++
	if s.count != s.crashAt {
		return
	}
	over()
	if s.loseUnsynced {
		_ = s.file.disk.Truncate(s.file.synced)
	}
	_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
	select {}
}
