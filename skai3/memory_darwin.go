package main

import (
	"encoding/binary"
	"syscall"
	"unsafe"
)

// memoryOf is how many bytes of memory a process has to itself now, compressed ones
// included. It is what proc_pid_rusage calls ri_phys_footprint.
func memoryOf(pid int) (int, error) {
	const (
		procInfo   = 336 // the system call
		pidRusage  = 9   // what is asked of it
		rusageInfo = 0   // the first version of the answer
		footprint  = 72  // where that is in it: after a uuid and seven other numbers
	)
	var answer [96]byte
	_, _, errno := syscall.Syscall6(procInfo, pidRusage, uintptr(pid), rusageInfo, 0, uintptr(unsafe.Pointer(&answer)), 0)
	if errno != 0 {
		return 0, errno
	}
	return int(binary.LittleEndian.Uint64(answer[footprint:])), nil
}
