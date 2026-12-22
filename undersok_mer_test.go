package main

import (
	"strings"
	"testing"
	"time"
)

func TestUndersokMer(t *testing.T) {
	gammel := jordaLogg
	t.Cleanup(func() { jordaLogg = gammel })
	na := time.Now().Unix()
	na -= na % 60
	jordaLogg = &JordaLogg{Runder: []JordaRunde{{T: na - 3600, Res: map[string]float64{regioner[0].ID: 34}}}}
	var mm []Minutt
	for i := int64(120); i > 0; i-- {
		m := Minutt{T: na - i*60, A: 30, L: 0.1, LA: 0.1, LB: 0.3, WS: 80, WF: 400, R: 3, K: 1, KS: 1, S: 1, D: 12, TL: 40, Mx: 90}
		if i <= 40 {
			m.WS, m.WF, m.L, m.A, m.Mx = 40, 60, 2.5, 55, 410
		}
		mm = append(mm, m)
	}
	r := &Srut{Tid: na - 30, Antenne: &Hopp{Ms: 1.2}, B5: &Baand{Opptatt: 62, Naboer: 41, Eget: 21}, Varsler: []string{ruterVarsler[5]}, Tap: []TapSerie{{Navn: "Google", Snitt: 0.4, Verst: 3}}}
	hh := []Hendelse{
		{T: na - 500, Gruppe: "antenne", Slag: "sl_14", Tittel: "Ruteren startet på nytt"},
		{T: na - 400, Gruppe: "antenne", Slag: "sw", Tittel: "Ny programvare i antennen"},
		{T: na - 300, Gruppe: "nett", Tittel: "Koblet til Kari sitt nett"},
		{T: na - 200, Gruppe: "antenne", Slag: "ukjent", Tittel: "Kari sin enhet"},
		{T: na - 8*86400, Gruppe: "antenne", Slag: "sl_14", Tittel: "Gammel hendelse"},
	}
	var s undersokSkriver
	undersokMer(&s, mm, mm, r, hh, na, true)
	ut := s.b.String()
	for _, vil := range []string{
		"Korte hakk siste døgn: 120, av dem 120", "Cloudflare 0,10 %, Google 0,30 %", "Tregeste enkeltping: 410 ms", "navneoppslag 12 ms",
		"Signal: 80 % (median), lavest 40 %, høyest 80 %. Under 50 % i 40 minutter.", "Under 100 Mbit/s i 40 minutter",
		"Når signalet er svakt (under 50 %): pakketap 2,50 %, ping 55 ms", "Når signalet er godt (70 % eller mer): pakketap 0,10 %, ping 30 ms",
		"Fra ruteren til antennen: 1,2 ms", "5 GHz: opptatt 62 % av tiden, av det naboer 41 %", "Varsel fra ruteren: En kabel", "Tap siste time mot Google: 0,4 %",
		"Ruteren startet på nytt", "Ny programvare i antennen", regioner[0].Navn + ": sist 34 ms",
	} {
		if !strings.Contains(ut, vil) {
			t.Errorf("mangler %q i:\n%s", vil, ut)
		}
	}
	for _, borte := range []string{"Kari", "Gammel hendelse", "%!"} {
		if strings.Contains(ut, borte) {
			t.Errorf("%q skal ikke være med", borte)
		}
	}

	// Uten målinger, ruter, hendelser og jorda rundt: korte svar, ingen krasj.
	jordaLogg = &JordaLogg{}
	var tom undersokSkriver
	undersokMer(&tom, nil, nil, nil, nil, na, true)
	if !strings.Contains(tom.b.String(), "Starlink-ruteren: ikke lest.") || len(tom.mangler) != 1 {
		t.Errorf("tom rapport: %s %v", tom.b.String(), tom.mangler)
	}
}
