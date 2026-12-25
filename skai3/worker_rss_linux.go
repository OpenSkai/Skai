package main

import (
	"fmt"
	"os"
)

func workerRSS(pid int) (uint64, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/statm", pid))
	if err != nil {
		return 0, err
	}
	var size, rss uint64
	_, err = fmt.Sscan(string(data), &size, &rss)
	return rss * uint64(os.Getpagesize()), err
}
