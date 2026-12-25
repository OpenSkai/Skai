package main

/*
#include <libproc.h>
static uint64_t resident(int pid) {
 struct proc_taskinfo t;
 if (proc_pidinfo(pid, PROC_PIDTASKINFO, 0, &t, sizeof(t)) != sizeof(t)) return 0;
 return t.pti_resident_size;
}
*/
import "C"

import "errors"

func workerRSS(pid int) (uint64, error) {
	rss := uint64(C.resident(C.int(pid)))
	if rss == 0 {
		return 0, errors.New("cannot read worker resident memory")
	}
	return rss, nil
}
