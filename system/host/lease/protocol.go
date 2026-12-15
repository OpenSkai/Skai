// Package protocol defines the local supervisor handshake and conversation lease.
package protocol

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"time"
)

const Version = 2

type Hello struct {
	Protocol int    `json:"protocol"`
	Version  string `json:"version"`
}

func Base() (string, error) {
	config, err := os.UserConfigDir()
	return filepath.Join(config, "Skyra Studio", "System"), err
}

var validID = regexp.MustCompile(`^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`)

// Acquire shares one open file description across supervisor and workers.
func Acquire(base, id string, inherited *os.File) (*os.File, error) {
	if !validID.MatchString(id) {
		return nil, errors.New("invalid conversation ID")
	}
	dir := filepath.Join(base, id)
	if err := os.MkdirAll(filepath.Join(dir, "provider"), 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "lock")
	if inherited != nil {
		a, err := inherited.Stat()
		if err != nil {
			return nil, err
		}
		b, err := os.Stat(path)
		if err != nil || !os.SameFile(a, b) {
			return nil, errors.New("wrong conversation lock")
		}
		if err = syscall.Flock(int(inherited.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return nil, err
		}
		return inherited, nil
	}
	lock, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	for i := 0; i < 25; i++ {
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err != syscall.EWOULDBLOCK {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if err != nil {
		lock.Close()
		return nil, fmt.Errorf("conversation busy: %w", err)
	}
	return lock, nil
}
