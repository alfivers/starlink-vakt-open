//go:build !windows && !darwin

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkrivIkon(t *testing.T) {
	d := t.TempDir()
	fil := filepath.Join(d, "applications", ikonFil)
	os.MkdirAll(filepath.Dir(fil), 0o755)
	os.WriteFile(fil, []byte("gammelt"), 0o644)
	skrivIkon(d, "/home/kari/starlink-vakt/starlink-vakt", []byte("<svg/>"))
	b, _ := os.ReadFile(fil)
	if !strings.Contains(string(b), "\nExec=\"/home/kari/starlink-vakt/starlink-vakt\" -aapne\n") {
		t.Fatalf("ikonet: %s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "icons", "hicolor", "scalable", "apps", "starlink-vakt.svg")); string(b) != "<svg/>" {
		t.Fatalf("bildet: %q", b)
	}
}

func TestLagretPort(t *testing.T) {
	d := t.TempDir()
	if lagretPort(d) != standardPort {
		t.Error("uten innstillinger gjelder standardporten")
	}
	os.WriteFile(filepath.Join(d, "innstillinger.json"), []byte(`{"port": 9001}`), 0o600)
	if lagretPort(d) != 9001 {
		t.Error("porten i innstillingene skal brukes")
	}
}
