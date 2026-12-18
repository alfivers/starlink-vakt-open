//go:build !windows

package main

import (
	"net"
	"os"
	"strconv"
	"strings"
)

// Sporing ledd for ledd finnes bare på Windows. Ellers ser programmet på ruteren og de vanlige adressene.
func sporLedd(nr int) (net.IP, bool) { return nil, true }

// lesWifi leser signalstyrken fra Linux (/proc/net/wireless). Gir nil på kabel og på andre systemer.
func lesWifi() *Wifi {
	b, err := os.ReadFile("/proc/net/wireless")
	if err != nil || len(b) > 1<<16 {
		return nil
	}
	for _, linje := range strings.Split(string(b), "\n") {
		f := strings.Fields(linje)
		if len(f) < 4 || !strings.HasSuffix(f[0], ":") {
			continue
		}
		kval, err := strconv.ParseFloat(strings.TrimSuffix(f[2], "."), 64)
		if err != nil || kval <= 0 {
			continue
		}
		p := int(kval * 100 / 70) // Linux oppgir kvalitet som et tall opp til 70
		if p > 100 {
			p = 100
		}
		return &Wifi{Signal: p}
	}
	return nil
}
