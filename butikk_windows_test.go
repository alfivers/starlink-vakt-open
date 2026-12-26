//go:build windows

package main

import "testing"

func TestUtenforButikken(t *testing.T) {
	if iButikk() || butikkData() != "" || erButikkData("") {
		t.Fatal("testen kjører ikke fra en pakke")
	}
	nei := false
	if butikkStart(&nei) || nei {
		t.Fatal("utgaven fra nettsiden skal starte som før")
	}
}

func TestOppgavePaa(t *testing.T) {
	for st, vil := range map[int32]bool{0: false, 1: false, 2: true, 3: false, 4: true} {
		if oppgavePaa(st) != vil {
			t.Errorf("tilstand %d", st)
		}
	}
}
