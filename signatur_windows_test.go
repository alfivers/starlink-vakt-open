//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSystemfilerHarFullSti(t *testing.T) {
	for _, n := range []string{"cmd.exe", "rundll32.exe", "ping.exe", "wintrust.dll", "user32.dll"} {
		p := sysFil(n)
		if !filepath.IsAbs(p) || !strings.HasSuffix(strings.ToLower(p), `\system32\`+n) {
			t.Errorf("%s ble %s", n, p)
		}
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
	if err := kUser32.Load(); err != nil {
		t.Error(err)
	}
	if !filepath.IsAbs(wWlan.Name) {
		t.Errorf("wlanapi lastes som %s", wWlan.Name)
	}
}

func TestFilSignatur(t *testing.T) {
	exe, _ := os.Executable()
	if s := filSignatur(exe); s != "ingen" {
		t.Errorf("testprogrammet er usignert, men ble %q", s)
	}
	if s := filSignatur(filepath.Join(t.TempDir(), "finnes-ikke.exe")); s == "gyldig" {
		t.Error("en fil som ikke finnes ble gyldig")
	}
	kjent := filepath.Join(os.Getenv("ProgramFiles"), "PowerShell", "7", "pwsh.exe")
	b, err := os.ReadFile(kjent)
	if err != nil {
		t.Skip("PowerShell 7 finnes ikke her")
	}
	if s := filSignatur(kjent); s != "gyldig" {
		t.Errorf("PowerShell ble %q", s)
	}
	b[len(b)/3] ^= 0xFF
	endret := filepath.Join(t.TempDir(), "endret.exe")
	if err := os.WriteFile(endret, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if s := filSignatur(endret); s == "gyldig" {
		t.Error("en endret fil ble godtatt")
	}
}
