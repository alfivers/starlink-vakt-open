//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBatteriLinux(t *testing.T) {
	rot := t.TempDir()
	lag := func(enhet string, filer map[string]string) {
		m := filepath.Join(rot, enhet)
		os.MkdirAll(m, 0o700)
		for n, v := range filer {
			os.WriteFile(filepath.Join(m, n), []byte(v+"\n"), 0o600)
		}
	}
	if batteriLinux(rot) {
		t.Fatal("en maskin uten batteri går på strøm")
	}
	lag("mus", map[string]string{"type": "Battery", "scope": "Device", "status": "Discharging"})
	if batteriLinux(rot) {
		t.Fatal("batteriet i musa teller ikke")
	}
	lag("BAT0", map[string]string{"type": "Battery", "status": "Discharging"})
	lag("AC", map[string]string{"type": "Mains", "online": "0"})
	if !batteriLinux(rot) {
		t.Fatal("skulle vært på batteri")
	}
	lag("AC", map[string]string{"online": "1"})
	if batteriLinux(rot) {
		t.Fatal("laderen er koblet til")
	}
}
