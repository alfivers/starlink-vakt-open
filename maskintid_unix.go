//go:build !windows

package main

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// maskinOppe er hvor lenge maskinen har vært på. 0 = ukjent.
func maskinOppe() time.Duration {
	if runtime.GOOS == "darwin" {
		ut, err := kjorKort("/usr/sbin/sysctl", "-n", "kern.boottime") // { sec = 1766500000, usec = 0 } …
		if err != nil {
			return 0
		}
		return bootMac(ut, time.Now())
	}
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	d, _, _ := strings.Cut(string(b), " ")
	s, err := strconv.ParseFloat(strings.TrimSpace(d), 64)
	if err != nil || s <= 0 {
		return 0
	}
	return time.Duration(s * float64(time.Second))
}

func bootMac(ut string, na time.Time) time.Duration {
	_, d, _ := strings.Cut(ut, "sec = ")
	d, _, _ = strings.Cut(d, ",")
	s, err := strconv.ParseInt(strings.TrimSpace(d), 10, 64)
	if err != nil || s <= 0 || s > na.Unix() {
		return 0
	}
	return na.Sub(time.Unix(s, 0))
}
