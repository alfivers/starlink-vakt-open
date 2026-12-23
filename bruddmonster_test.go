package main

import (
	"strings"
	"testing"
	"time"
)

func TestBruddMonster(t *testing.T) {
	dag := func(d, h int) int64 { return time.Date(2026, 12, d, h, 10, 0, 0, time.UTC).Unix() }
	var bb []Brudd
	for d := 1; d <= 6; d++ { // seks netter på rad, rundt kl. 03
		bb = append(bb, Brudd{S: dag(d, 2+d%2), D: 20})
	}
	bb = append(bb, Brudd{S: dag(7, 14), D: 5}, Brudd{S: dag(8, 19), D: 5})
	bb = append(bb, Brudd{S: dag(9, 3), D: 90, Plan: true}, Brudd{S: dag(9, 3), D: 9, K: "lokal"}, Brudd{S: dag(9, 3), D: 9, AL: true})
	timer, n, tekst, fra, til := bruddMonster(bb, time.UTC)
	if n != 8 || timer[2].Antall+timer[3].Antall != 6 || timer[3].Sek != 60 {
		t.Fatalf("tellingen ble feil: %d brudd, %+v", n, timer[:5])
	}
	if til != (fra+3)%24 || fra > 2 || til < 4 || !strings.Contains(tekst, "6 av 8") {
		t.Errorf("ventet et vindu rundt kl. 02–04: %d–%d, %q", fra, til, tekst)
	}
	if _, _, tekst, fra, _ := bruddMonster(bb[:3], time.UTC); fra != -1 || !strings.Contains(tekst, "for få") {
		t.Errorf("tre brudd er for få: %q", tekst)
	}
	var spredt []Brudd
	for h := 0; h < 24; h += 3 {
		spredt = append(spredt, Brudd{S: dag(1, h), D: 5})
	}
	if _, _, tekst, fra, _ := bruddMonster(spredt, time.UTC); fra != -1 || !strings.Contains(tekst, "spredt") {
		t.Errorf("ventet spredte brudd: %q", tekst)
	}
}

func TestBaandTekst(t *testing.T) {
	a, b := &Wifi{Baand: "5 GHz"}, &Wifi{Baand: "2,4 GHz"}
	if tx := baandTekst(a, b, false); tx != "Maskinen byttet fra 5 GHz til 2,4 GHz" {
		t.Errorf("fikk %q", tx)
	}
	for _, x := range []string{baandTekst(a, a, false), baandTekst(a, b, true), baandTekst(nil, b, false), baandTekst(a, &Wifi{}, false)} {
		if x != "" {
			t.Errorf("skulle vært stille: %q", x)
		}
	}
}

func TestFartForLinja(t *testing.T) {
	sl, fiber := map[string]float64{"ned": 22}, map[string]float64{"ned": 465}
	if fartForLinja(sl, fiber, true)["ned"] != 465 || fartForLinja(sl, fiber, false)["ned"] != 22 || fartForLinja(sl, nil, true) != nil {
		t.Error("farten skal følge linja trafikken går på")
	}
	if nedBiter >= 100_000_000 {
		t.Error("testserveren nekter 100 MB og mer per forespørsel")
	}
}
