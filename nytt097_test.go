package main

import (
	"strings"
	"testing"
	"time"
)

func TestToppBrukere(t *testing.T) {
	a := []Klient{{Navn: "TV", Ned: 1e9}, {Navn: "Uten navn", Ned: 5e6}, {Navn: "Uten navn", Ned: 5e6}, {Navn: "Mobil", Ned: 8e8}, {Navn: "Klokke", Ned: 100}, {Navn: "PC", Ned: 0}}
	b := []Klient{{Navn: "TV", Ned: 1e9 + 1e8}, {Navn: "Uten navn", Ned: 1e7}, {Navn: "Uten navn", Ned: 2e7}, {Navn: "Mobil", Ned: 1e6}, {Navn: "Klokke", Ned: 200}, {Navn: "PC", Ned: 5e7}, {Navn: "Ny", Ned: 1e9}}
	l := toppBrukere(a, b, 10)
	if len(l) != 3 || l[0].Navn != "TV" || l[0].Mbit != 80 || l[1].Navn != "PC" || l[1].Mbit != 40 || l[2].Navn != "Uten navn" || l[2].Mbit != 16 {
		t.Fatalf("%+v", l)
	}
	if tk := brukerTekst(l); tk != "Mest på Wi-Fi nå: TV (80 Mbit/s), PC (40 Mbit/s), Uten navn (16 Mbit/s)." {
		t.Error(tk)
	}
	if toppBrukere(a, b, 0) != nil || brukerTekst(nil) != "" {
		t.Error("uten tid eller svar skal det ikke stå noe")
	}
}

func TestVarselKlar(t *testing.T) {
	v := &Varsler{sist: map[string]int64{"hoy_bruk": 1000}, ko: make(chan Varsel, 1)}
	if v.klar("hoy_bruk", 1000+600) || !v.klar("hoy_bruk", 1000+3600) || !v.klar("rekord", 1000) || !v.klar("hoy_bruk", 500) {
		t.Error("roen stemmer ikke")
	}
}

func TestKvotePeriode(t *testing.T) {
	for _, x := range []struct {
		na       string
		dag      int
		fra, til string
	}{{"2026-12-24", 1, "2026-12-01", "2027-01-01"}, {"2026-12-24", 28, "2026-11-28", "2026-12-28"}, {"2026-12-28", 28, "2026-12-28", "2027-01-28"},
		{"2027-03-01", 0, "2027-03-01", "2027-04-01"}, {"2027-01-05", 12, "2026-12-12", "2027-01-12"}} {
		na, _ := time.ParseInLocation("2006-01-02", x.na, time.Local)
		fra, til := kvotePeriode(na.Add(time.Hour), x.dag)
		if fra.Format("2006-01-02") != x.fra || til.Format("2006-01-02") != x.til {
			t.Errorf("%s dag %d: %s til %s", x.na, x.dag, fra.Format("2006-01-02"), til.Format("2006-01-02"))
		}
	}
}

func TestKvote(t *testing.T) {
	na := time.Date(2026, 12, 15, 0, 0, 0, 0, time.Local)
	var dd []ForbrukTid
	for i := 40; i >= 1; i-- {
		dd = append(dd, ForbrukTid{D: na.AddDate(0, 0, -i).Format("2006-01-02"), Ned: 4e9, Opp: 1e9})
	}
	k := regnKvote(dd, na, 100, 1) // 14 dager à 5 GB er brukt
	if k.Brukt != 70e9 || k.PrDag < 4.9e9 || k.PrDag > 5.1e9 {
		t.Fatalf("%+v", k)
	}
	if d := time.Unix(k.Tomt, 0).Day(); d < 20 || d > 22 {
		t.Errorf("tom %v", time.Unix(k.Tomt, 0))
	}
	if kvoteVarsel(k) != nil {
		t.Error("70 % skal ikke varsles")
	}
	if k := regnKvote(dd, na, 200, 1); k.Tomt != 0 {
		t.Error("200 GB holder måneden ut")
	}
	if v := kvoteVarsel(regnKvote(dd, na, 85, 1)); v == nil || v.Type != "kvote" || !strings.Contains(v.Tekst, "70 av 85 GB") || !strings.Contains(v.Tekst, "1. januar") {
		t.Errorf("%+v", v)
	}
	if v := kvoteVarsel(regnKvote(dd, na, 60, 1)); v == nil || v.Type != "forbruk" {
		t.Errorf("%+v", v)
	}
	if k := regnKvote(dd[39:], na, 100, 1); k.PrDag == 0 { // ett helt døgn er nok
		t.Error("ett døgn skal gi en takt")
	}
	if k := regnKvote([]ForbrukTid{{D: na.Format("2006-01-02"), Ned: 1e9}}, na.Add(3*time.Hour), 100, 1); k.PrDag != 0 || k.Tomt != 0 {
		t.Error("tre timer er for lite å spå på")
	}
	fra, _ := kvotePeriode(na, 1)
	if kvoteNokkel(fra) != "2026-12" { // samme navn som før, så ingen får det samme varselet to ganger
		t.Error(kvoteNokkel(fra))
	}
}

func TestRekord(t *testing.T) {
	var ff []Fart
	for i := 1; i <= 5; i++ {
		ff = append(ff, Fart{T: int64(i) * 86400, Ned: float32(300 + i*20)})
	}
	ny := Fart{T: 10 * 86400, Ned: 451}
	v := rekordVarsel(ny, ff)
	if v == nil || v.Tittel != "Ny rekord: 451 Mbit/s ned" || !strings.Contains(v.Tekst, "400 Mbit/s") {
		t.Fatalf("%+v", v)
	}
	if rekordVarsel(ny, ff[:4]) != nil {
		t.Error("for få tidligere tester")
	}
	if rekordVarsel(Fart{T: ny.T, Ned: 404}, ff) != nil {
		t.Error("én prosent er ikke en rekord")
	}
	if rekordVarsel(Fart{T: ny.T, Ned: 900, AL: true}, ff) != nil {
		t.Error("en test over en annen linje er ikke en rekord for denne")
	}
	if rekordVarsel(ny, append(ff, Fart{T: 1, Ned: 2000, AL: true})) == nil {
		t.Error("en gammel test over en annen linje skal ikke telle")
	}
}

func TestStromVakt(t *testing.T) {
	const na = int64(1_800_000_000)
	strom := dishOppstart[2]
	dish := func(tid int64, oppe uint64, grunn string) tilstand {
		return tilstand{HarDish: true, DishTid: tid, Oppe: oppe, Oppstart: grunn}
	}
	nett := func(fra, til int64) string { return "nett" }
	// Maskinen og antennen var uten strøm samtidig.
	s := stromVakt{maalt: na - 3000}
	if h := s.steg(dish(na, 300, strom), na, na-250, nett); h == nil || h.Tittel != "Strømbrudd" {
		t.Errorf("%+v", h)
	}
	if h := s.steg(dish(na+60, 360, strom), na+60, na-250, nett); h != nil {
		t.Errorf("den samme oppstarten ble meldt to ganger: %+v", h)
	}
	for navn, x := range map[string]struct {
		s      stromVakt
		n      tilstand
		maskin int64
	}{
		"slått av på vanlig måte":        {stromVakt{maalt: na - 3000, vanlig: true}, dish(na, 300, strom), na - 250},
		"bare programmet startet på ny":  {stromVakt{maalt: na - 3000}, dish(na, 300, strom), na - 90000},
		"antennen var på hele tiden":     {stromVakt{maalt: na - 3000}, dish(na, 90000, strom), na - 250},
		"antennen startet av en oppdat.": {stromVakt{maalt: na - 3000}, dish(na, 300, dishOppstart[4]), na - 250},
		"første gang programmet kjører":  {stromVakt{}, dish(na, 300, strom), na - 250},
		"borte i over en uke":            {stromVakt{maalt: na - 30*86400}, dish(na, 300, strom), na - 250},
		"vet ikke når maskinen startet":  {stromVakt{maalt: na - 3000}, dish(na, 300, strom), 0},
	} {
		if h := x.s.steg(x.n, na, x.maskin, nett); h != nil {
			t.Errorf("%s: %+v", navn, h)
		}
	}
	// Programmet kjørte hele tiden.
	for svar, vil := range map[string]string{"nett": "Antennen mistet strømmen", "batteri": "Strømbrudd", "": "Antennen mistet strømmen"} {
		s := stromVakt{maalt: na - 60}
		s.steg(dish(na, 90000, dishOppstart[4]), na, na-90000, nett)
		h := s.steg(dish(na+600, 100, strom), na+600, na-90000, func(fra, til int64) string {
			if fra != na || til != na+600 {
				t.Errorf("spurte om %d til %d", fra-na, til-na)
			}
			return svar
		})
		if h == nil || h.Tittel != vil || strings.Contains(h.Tekst, "hele tiden") != (svar == "nett") {
			t.Errorf("%q: %+v", svar, h)
		}
	}
}

func TestBatteriTid(t *testing.T) {
	var b batteriTid
	for i := int64(0); i <= 20; i++ {
		b.prov(i >= 10 && i < 15, 100_000+i*60)
	}
	m := func(i int64) int64 { return 100_000 + i*60 }
	if v := b.strom(m(9), m(13)); v != "batteri" {
		t.Errorf("byttet under bruddet: %q", v)
	}
	if v := b.strom(m(16), m(20)); v != "nett" {
		t.Errorf("strøm hele tiden: %q", v)
	}
	b.prov(false, m(200)) // sov
	if v := b.strom(m(100), m(200)); v != "" {
		t.Errorf("vi vet ikke hva som skjedde mens maskinen sov: %q", v)
	}
}

func TestStromMerke(t *testing.T) {
	mm := []stromMerke{{t: 2000, hus: true}, {t: 9000}}
	for _, x := range []struct {
		b   Brudd
		vil string
	}{{Brudd{S: 1500, D: 700}, "hus"}, {Brudd{S: 8900, D: 60}, "antenne"}, {Brudd{S: 5000, D: 60}, ""}, {Brudd{S: 1500, D: 700, K: "lokal"}, ""}} {
		if v := stromBrudd(x.b, mm); v != x.vil {
			t.Errorf("%+v: %q", x.b, v)
		}
	}
}
