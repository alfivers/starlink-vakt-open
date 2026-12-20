//go:build !windows

package main

import (
	"os"
	"runtime"
	"strings"
)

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
