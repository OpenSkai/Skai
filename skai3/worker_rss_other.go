//go:build !linux && (!darwin || !cgo)

package main

import (
	"os/exec"
	"strconv"
	"strings"
)

func workerRSS(pid int) (uint64, error) {
	b, err := exec.Command("/bin/ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, err
	}
	kib, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	return kib << 10, err
}
