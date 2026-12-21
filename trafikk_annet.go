//go:build !windows

package main

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const pcHver = 1900 * time.Millisecond // på Mac startes et lite systemverktøy for hver avlesning

// kortTeller leser hvor mange byte kortet har tatt imot og sendt.
func kortTeller(_ int, navn string) (inn, ut uint64, ok bool) {
	switch runtime.GOOS {
	case "linux":
		les := func(hva string) (uint64, bool) {
			b, err := os.ReadFile("/sys/class/net/" + navn + "/statistics/" + hva)
			if err != nil {
				return 0, false
			}
			v, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
			return v, err == nil
		}
		inn, ok1 := les("rx_bytes")
		ut, ok2 := les("tx_bytes")
		return inn, ut, ok1 && ok2
	case "darwin":
		s, err := kjorKort("/usr/sbin/netstat", "-ibn", "-I", navn)
		if err != nil {
			return 0, 0, false
		}
		return tolkNetstat(s, navn)
	}
	return 0, 0, false
}

// tolkNetstat leser linja for selve kortet i «netstat -ibn». Kort uten MAC-adresse har én kolonne mindre, så
// det telles bakfra: … inn-pakker, feil, inn-byte, ut-pakker, feil, ut-byte, kollisjoner.
func tolkNetstat(s, navn string) (inn, ut uint64, ok bool) {
	for _, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if n := len(f); n >= 10 && strings.TrimSuffix(f[0], "*") == navn && strings.HasPrefix(f[2], "<Link") {
			a, err1 := strconv.ParseUint(f[n-5], 10, 64)
			b, err2 := strconv.ParseUint(f[n-2], 10, 64)
			return a, b, err1 == nil && err2 == nil
		}
	}
	return 0, 0, false
}

// erKabelKort: på Linux har trådløse kort mappen «wireless». På Mac spør vi hvilket kort som er Wi-Fi.
func erKabelKort(_ int, navn string) bool {
	switch runtime.GOOS {
	case "linux":
		if _, err := os.Stat("/sys/class/net/" + navn + "/device"); err != nil {
			return false // virtuelt kort: vet ikke
		}
		_, err := os.Stat("/sys/class/net/" + navn + "/wireless")
		return os.IsNotExist(err)
	case "darwin":
		ut, err := kjorKort("/usr/sbin/networksetup", "-listallhardwareports")
		if err != nil || !strings.HasPrefix(navn, "en") {
			return false
		}
		_, etter, ok := strings.Cut(ut, "Hardware Port: Wi-Fi\nDevice: ")
		if !ok {
			return false
		}
		wifi, _, _ := strings.Cut(etter, "\n")
		return strings.TrimSpace(wifi) != navn
	}
	return false
}
