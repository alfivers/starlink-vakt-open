//go:build windows

package main

import "testing"

func TestHarDatagrense(t *testing.T) {
	for kost, vil := range map[uint32]bool{0: false, 1: false, 2: true, 4: true, 1 | 0x20000: false, 2 | 0x40000: true, 1 | 0x40000: true} {
		if harDatagrense(kost) != vil {
			t.Errorf("0x%x skulle gitt %v", kost, vil)
		}
	}
}

// Windows skal kunne svare på kostnaden, og kallet skal tåle å gjentas.
func TestLesNettkostnad(t *testing.T) {
	for i := 0; i < 3; i++ {
		if _, ok := lesNettkostnad(); !ok {
			t.Skip("ingen nettliste på denne maskinen")
		}
	}
}

// Utenfor en pakke fra butikken finnes det ingen oppdatering. Kallet skal gi en feil eller et tomt svar, aldri krasje.
func TestButikkOppdaterUtenPakke(t *testing.T) {
	kalt := false
	n, err := butikkOppdater(func() { kalt = true })
	t.Logf("antall %d, feil %v", n, err)
	if kalt || n != 0 {
		t.Error("en maskin uten pakken skal ikke få noe å installere")
	}
}
