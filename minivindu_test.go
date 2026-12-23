package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func tallP(v float64) *float64 { return &v }

func TestMiniVaktFolgerVinduet(t *testing.T) {
	var m miniVakt
	steg := func(hva string, vinduer, minimert int, finnes, paa, vilAapne, vilLukke bool) {
		t.Helper()
		if a, l := m.steg(vinduer, minimert, finnes, paa); a != vilAapne || l != vilLukke {
			t.Errorf("%s: åpne=%v lukk=%v", hva, a, l)
		}
	}
	steg("alt minimert ved oppstart", 1, 1, false, true, false, false)
	steg("vinduet er framme", 1, 0, false, true, false, false)
	steg("minimeres", 1, 1, false, true, true, false)
	steg("mini er åpnet", 1, 1, true, true, false, false)
	steg("brukeren lukket mini", 1, 1, false, true, false, false)
	steg("framme igjen med mini oppe", 1, 0, true, true, false, true)
	steg("lukkes helt", 0, 0, false, true, false, false)
	steg("framme", 1, 0, false, false, false, false)
	steg("minimeres, slått av", 1, 1, false, false, false, false)
	steg("to vinduer, ett minimert", 2, 1, false, true, false, false)
	steg("begge minimert", 2, 2, false, true, true, false)
}

func TestFinnViktig(t *testing.T) {
	na := time.Date(2026, 12, 22, 12, 30, 0, 0, time.Local).Unix()
	time0 := na - 1800
	sno := func(timer int, mm float64) (ut []VaerTime) {
		for i := range 13 {
			v := VaerTime{T: time0 + int64(i)*3600, Sym: "cloudy", Temp: tallP(-3), Nedbor: tallP(0), Vind: tallP(4)}
			if i < timer {
				v.Sym, v.Nedbor = "snow", tallP(mm)
			}
			ut = append(ut, v)
		}
		return
	}
	blaas := []VaerTime{{T: time0, Temp: tallP(4), Vind: tallP(12), Kast: tallP(23)}}
	for _, x := range []struct {
		navn string
		inn  viktigInn
		vil  []string
	}{
		{"alt i orden", viktigInn{dish: &DishStatus{Varsler: []string{"is_heating", "mast_not_near_vertical"}}, timer: sno(0, 0)}, nil},
		{"uten antenne", viktigInn{}, nil},
		{"kuling nå", viktigInn{fare: []Fare{{Hendelse: "gale", Navn: "Storm", Niva: 3, Start: na - 60, Slutt: na + 7200}}, timer: blaas}, []string{"3 Storm nå"}},
		{"kuling i kveld", viktigInn{fare: []Fare{{Hendelse: "gale", Navn: "Kuling", Niva: 2, Start: na + 5400, Slutt: na + 9000}}}, []string{"2 Kuling fra kl. 14:00"}},
		{"farevarsel over og langt fram", viktigInn{fare: []Fare{{Navn: "A", Start: na - 9000, Slutt: na - 1}, {Navn: "B", Start: na + 13*3600, Slutt: na + 20*3600}}}, nil},
		{"litt snø", viktigInn{timer: sno(2, 0.5)}, []string{"1 Det snør"}},
		{"mye snø", viktigInn{timer: sno(4, 2)}, []string{"2 Mye snø på vei"}},
		{"vindkast", viktigInn{timer: blaas}, []string{"2 Kraftige vindkast"}},
		{"alvorligst først", viktigInn{reserve: true, uro: "Pakketap oppdaget", timer: sno(1, 1), dish: &DishStatus{Varsler: []string{"thermal_shutdown"}}},
			[]string{"3 Antennen har slått seg av", "2 Trafikken går en annen vei", "2 Pakketap oppdaget", "1 Det snør"}},
		{"tilbake på nett", viktigInn{brudd: []Brudd{{S: na - 300, D: 48}}}, []string{"1 Nettet er tilbake"}},
		{"gammelt brudd", viktigInn{brudd: []Brudd{{S: na - 3000, D: 48}}}, nil},
		{"omstart straks", viktigInn{dish: &DishStatus{OppdOmstart: na + 1800}}, []string{"1 Antennen starter på nytt kl. 13:00"}},
	} {
		var fikk []string
		for _, v := range finnViktig(x.inn, na) {
			fikk = append(fikk, string(rune('0'+v.Niva))+" "+v.Tittel)
			if v.Tekst == "" || v.Slag == "" {
				t.Errorf("%s: %q mangler tekst eller slag", x.navn, v.Tittel)
			}
		}
		if strings.Join(fikk, "|") != strings.Join(x.vil, "|") {
			t.Errorf("%s: fikk %q, ventet %q", x.navn, fikk, x.vil)
		}
	}
	if v := finnViktig(viktigInn{timer: sno(4, 2)}, na); len(v) == 0 || !strings.Contains(v[0].Tekst, "8 cm") || !strings.Contains(v[0].Tekst, "rundt kl. 16") {
		t.Errorf("snøteksten er feil: %+v", v)
	}
	for k := range antenneViktig {
		if varselNorsk[k] == "" {
			t.Errorf("%s mangler norsk tekst", k)
		}
	}
}

// Været og varslene følger stedet, og skal ikke ut til andre på hjemmenettet.
func TestMiniDataBareTilMaskinen(t *testing.T) {
	settFarer([]Fare{{Hendelse: "gale", Navn: "Storm", Niva: 3, Start: time.Now().Unix() - 60, Slutt: time.Now().Unix() + 3600}})
	defer settFarer(nil)
	a, err := nyApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.cfg.Godtatt, a.cfg.VilkarNr = "2026-12-22", vilkarNr
	for adr, vil := range map[string]bool{"127.0.0.1:5000": true, "192.168.1.20:5000": false} {
		r := httptest.NewRequest("GET", "/api/mini-data", nil)
		r.RemoteAddr = adr
		w := httptest.NewRecorder()
		a.apiMiniData(w, r)
		if w.Code != 200 || strings.Contains(w.Body.String(), "Storm nå") != vil {
			t.Errorf("%s: %d %s", adr, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "null") { // rett etter installasjon er listene tomme, ikke borte
			t.Errorf("%s: tomt felt: %s", adr, w.Body.String())
		}
	}
}
