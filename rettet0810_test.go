package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

// Brukeren lukker en sak selv. Skjer det samme igjen, også med en gang, blir det en ny sak.
func TestLukkSakSelv(t *testing.T) {
	const na = 1797700000
	falt := func(t int64) Hendelse { return Hendelse{T: t, Gruppe: "brudd", Tittel: "Linja falt ut", Alvor: true} }
	opp := func(t int64) Hendelse { return Hendelse{T: t, Gruppe: "brudd", Tittel: "Linja er tilbake"} }
	l := []Hendelse{falt(na - 1000), opp(na - 900)}
	lukket := nyLukket(nil, sakNokkel("brudd", na-1000), false, na-800)
	if s := byggSaker(l, lukket, na); len(s) != 1 || s[0].Status != "lost" || s[0].Selv != na-800 || s[0].Lukket == "" {
		t.Fatalf("saken er ikke lukket: %+v", s)
	}
	l = append(l, falt(na-700), opp(na-650))
	s := byggSaker(l, lukket, na)
	if len(s) != 2 || s[0].Status != "folges" || s[0].Antall != 1 || s[1].Status != "lost" || s[1].Antall != 1 {
		t.Fatalf("et nytt brudd skal gi en ny sak: %+v", s)
	}
	igjen := nyLukket(lukket, sakNokkel("brudd", na-1000), true, na)
	if len(igjen) != 0 || len(lukket) != 1 {
		t.Fatalf("åpnet igjen: %v, den gamle lista: %v", igjen, lukket)
	}
	if s := byggSaker(l[:2], igjen, na); s[0].Status != "folges" {
		t.Errorf("saken skal være åpen igjen: %+v", s[0])
	}
	// En sak som pågår, kan også lukkes, og den slutter uten å bli åpnet.
	l = []Hendelse{falt(na - 1000)}
	if s := byggSaker(l, lukket, na); s[0].Status != "lost" || s[0].Til != 0 {
		t.Errorf("pågående sak: %+v", s[0])
	}
	if ny := nyLukket(map[string]int64{"brudd-1": na - sakGlem - 1}, "nett-2", false, na); len(ny) != 1 || ny["nett-2"] != na {
		t.Errorf("gamle lukkinger skal glemmes: %v", ny)
	}
}

func TestApiLukkSak(t *testing.T) {
	na := time.Now().Unix()
	gammel := hendelser
	hendelser = &Logg{}
	defer func() { hendelser = gammel }()
	hendelser.l = []Hendelse{{T: na - 100, Gruppe: "brudd", Tittel: "Linja falt ut", Alvor: true}}
	dir := t.TempDir()
	a := &App{dir: dir}
	lukk := func(fra int64) (ut struct {
		Ok    bool
		Saker []Sak
	}) {
		b, _ := json.Marshal(map[string]any{"slag": "brudd", "fra": fra})
		w := httptest.NewRecorder()
		a.apiSakLukk(w, httptest.NewRequest("POST", "/api/saker/lukk", nil), b)
		if err := json.Unmarshal(w.Body.Bytes(), &ut); err != nil {
			t.Fatal(err)
		}
		return ut
	}
	if u := lukk(na - 5); u.Ok || len(a.cfg.SakLukket) != 0 {
		t.Error("en sak som ikke finnes, ble lukket")
	}
	if u := lukk(na - 100); !u.Ok || len(u.Saker) != 1 || u.Saker[0].Status != "lost" {
		t.Errorf("saken ble ikke lukket: %+v", u)
	}
}
