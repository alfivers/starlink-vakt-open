//go:build !windows

package main

import (
	"os/exec"
	"testing"
	"time"
)

// En kommando som henger, skal ikke holde på programmet. Feiler den raskt, skal det sies fra, så en vanlig fane åpnes.
func TestStartOgVent(t *testing.T) {
	t0 := time.Now()
	if !startOgVent(exec.Command("sleep", "5"), 200*time.Millisecond) || time.Since(t0) > 2*time.Second {
		t.Fatal("ventet på en kommando som henger")
	}
	if !startOgVent(exec.Command("true"), 5*time.Second) {
		t.Fatal("en kommando som gikk bra, ble meldt som feil")
	}
	if startOgVent(exec.Command("false"), 5*time.Second) {
		t.Fatal("en kommando som feilet, ble meldt som bra")
	}
	if startOgVent(exec.Command("/finnes/ikke"), 5*time.Second) {
		t.Fatal("en kommando som ikke finnes, ble meldt som bra")
	}
}
