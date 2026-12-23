package main

import "testing"

func TestStartVaktTellerOgRullerTilbake(t *testing.T) {
	var s startTilstand
	hva := ""
	// Ny versjon som krasjer rett etter start, med den forrige fila til stede: fjerde gang rulles det tilbake.
	for i := range 3 {
		if s, hva = startSteg(s, 45, 1000+int64(i)*20, true); hva != "" {
			t.Fatalf("oppstart %d skal ikke gi noe: %q", i+1, hva)
		}
	}
	if s, hva = startSteg(s, 45, 1060, true); hva != "rull" || s.Daarlig != 45 || s.Forsok != 0 {
		t.Fatalf("fjerde mislykkede oppstart skal rulle tilbake: %q %+v", hva, s)
	}
	// Den forrige versjonen starter: den husker hvilken som sviktet, og teller på nytt.
	if s, hva = startSteg(s, 44, 1070, false); hva != "" || s.Daarlig != 45 || s.Nr != 44 || s.Forsok != 1 {
		t.Fatalf("etter tilbakerulling: %q %+v", hva, s)
	}
}

func TestStartVaktVanligBrukGirIngenting(t *testing.T) {
	s := startTilstand{Nr: 45, Frisk: true}
	hva := ""
	for i := range 20 { // startet tjue ganger, men spredt over mange timer
		if s, hva = startSteg(s, 45, int64(i)*3600, false); hva != "" {
			t.Fatalf("oppstarter langt fra hverandre er ikke en feil: %q", hva)
		}
	}
	s = startTilstand{Nr: 45}
	for i := range 3 {
		s, _ = startSteg(s, 45, 100+int64(i), true)
	}
	s.Forsok, s.Frisk = 0, true // gikk i to minutter: telleren nullstilles
	if s, hva = startSteg(s, 45, 400, true); hva != "" || s.Forsok != 1 {
		t.Fatalf("en vellykket oppstart nullstiller tellingen: %q %+v", hva, s)
	}
}

func TestStartVaktSerEtterRettelse(t *testing.T) {
	// Versjonen har virket før, eller den forrige fila er borte: da ses det etter en nyere versjon, ikke tilbakerulling.
	for _, c := range []struct {
		frisk, gammel bool
	}{{true, true}, {false, false}, {true, false}} {
		s, hva := startTilstand{Nr: 45, Frisk: c.frisk, Nod: 0}, ""
		for i := range 4 {
			s, hva = startSteg(s, 45, 100000+int64(i)*10, c.gammel)
		}
		if hva != "nod" || s.Daarlig != 0 {
			t.Fatalf("frisk=%v gammel=%v: ventet «nod», fikk %q %+v", c.frisk, c.gammel, hva, s)
		}
		for i := range 4 { // krasjer videre: ikke nytt forsøk før seks timer har gått
			s, hva = startSteg(s, 45, 100100+int64(i)*10, c.gammel)
		}
		if hva != "" {
			t.Fatalf("det ses ikke etter rettelse oftere enn hver sjette time: %q", hva)
		}
		for i := range 4 {
			s, hva = startSteg(s, 45, 100000+startNodPause+int64(i)*10, c.gammel)
		}
		if hva != "nod" {
			t.Fatalf("etter seks timer prøves det igjen: %q", hva)
		}
	}
	// Klokka stilt bakover skal ikke låse vakten.
	if s, _ := startSteg(startTilstand{Nr: 45, Forsok: 3, Forste: 9000}, 45, 100, true); s.Forsok != 1 {
		t.Fatalf("klokka gikk bakover: %+v", s)
	}
}

// En tilbakerullet versjon holdes unna i en uke, og tidspunktet følger med når versjonen skifter.
func TestTilbakerullingHuskesMedTid(t *testing.T) {
	s := startTilstand{}
	var hva string
	for i := 0; i < startMaks; i++ {
		s, hva = startSteg(s, 45, 1000+int64(i), true)
	}
	if hva != "rull" || s.Daarlig != 45 || s.Tid == 0 {
		t.Fatalf("ventet tilbakerulling med tid, fikk %q %+v", hva, s)
	}
	s, _ = startSteg(s, 44, 2000, false)
	if s.Daarlig != 45 || s.Tid == 0 {
		t.Fatalf("merket ble borte da versjonen skiftet: %+v", s)
	}
}
