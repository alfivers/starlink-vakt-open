//go:build darwin

package main

import (
	"context"
	"net"
	"os/exec"
	"strconv"
	"time"
)

// sporLedd spør ett ledd på veien mot internett om adressen, med macOS sin egen «traceroute».
func sporLedd(nr int) (net.IP, bool) {
	ctx, avbryt := context.WithTimeout(context.Background(), 3*time.Second)
	defer avbryt()
	n := strconv.Itoa(nr)
	ut, err := exec.CommandContext(ctx, "/usr/sbin/traceroute", "-n", "-q", "1", "-w", "1", "-f", n, "-m", n, pingMaal[0].String()).Output()
	if err != nil && len(ut) == 0 {
		return nil, true
	}
	return tolkTraceroute(string(ut))
}
