//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// macUtenBatteri er sann når macOS har svart at maskinen ikke har batteri. Da spørres det ikke mer. Brukes bare av batteriLokke.
var macUtenBatteri bool

func paaBatteri() bool {
	if runtime.GOOS == "darwin" {
		if macUtenBatteri {
			return false
		}
		ut, err := kjorKort("/usr/bin/pmset", "-g", "batt")
		macUtenBatteri = err == nil && !strings.Contains(ut, "Battery")
		return err == nil && strings.Contains(ut, "'Battery Power'")
	}
	return batteriLinux("/sys/class/power_supply")
}

// sparerStrom: strømsparing er på. På Mac heter det «Low Power Mode». På Linux finnes det ikke ett felles valg.
func sparerStrom() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	ut, err := kjorKort("/usr/bin/pmset", "-g")
	if err != nil {
		return false
	}
	for _, l := range strings.Split(ut, "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[0] == "lowpowermode" {
			return f[1] == "1"
		}
	}
	return false
}

func fullFart() {}

// batteriLinux: et batteri som lades ut, og ingen strømforsyning som er koblet til. Batterier i mus og tastatur teller ikke.
func batteriLinux(rot string) bool {
	ut := false
	mapper, _ := filepath.Glob(filepath.Join(rot, "*"))
	for _, m := range mapper {
		les := func(n string) string {
			b, _ := os.ReadFile(filepath.Join(m, n))
			return strings.TrimSpace(string(b))
		}
		if les("type") == "Battery" {
			ut = ut || les("scope") != "Device" && les("status") == "Discharging"
		} else if les("online") == "1" {
			return false
		}
	}
	return ut
}
