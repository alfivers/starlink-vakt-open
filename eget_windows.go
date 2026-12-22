package main

import (
	"syscall"
	"time"
)

func egenCPU() time.Duration {
	h, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0
	}
	var start, slutt, kjerne, bruker syscall.Filetime
	if syscall.GetProcessTimes(h, &start, &slutt, &kjerne, &bruker) != nil {
		return 0
	}
	hundre := func(f syscall.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) } // varighet i 100 ns
	return time.Duration((hundre(kjerne) + hundre(bruker)) * 100)
}
