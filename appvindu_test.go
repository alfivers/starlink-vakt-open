//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMacNettleserVelgesIRekkefolge(t *testing.T) {
	m := t.TempDir()
	if macNettleser([]string{m}) != "" {
		t.Fatal("tom mappe skal ikke gi noen nettleser")
	}
	for _, n := range []string{"Vivaldi", "Microsoft Edge", "Safari"} {
		if err := os.Mkdir(filepath.Join(m, n+".app"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if fikk := macNettleser([]string{m + "-finnes-ikke", m}); filepath.Base(fikk) != "Microsoft Edge.app" {
		t.Fatalf("fikk %q", fikk)
	}
}
