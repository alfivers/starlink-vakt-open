package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func minutter(fra, til int64, ping float32) (mm []Minutt) {
	for t := fra; t < til; t += 60 {
		mm = append(mm, Minutt{T: t, A: ping, B: ping, J: 5, N: 24})
	}
	return
}

func TestBruddTall(t *testing.T) {
	bb := []Brudd{{S: 900, D: 200}, {S: 2000, D: 32}, {S: 5000, D: 48}}
	if u := bruddTall(bb, 1000, 4000); u.Antall != 2 || u.Ute != 132 || u.Lengste != 100 || u.Naar[0] != [2]int64{1000, 100} {
		t.Errorf("%+v", u)
	}
	if u := bruddTall(nil, 0, 10); u.Antall != 0 || u.Naar == nil {
		t.Errorf("tomt: %+v", u)
	}
}

func TestRoligNaa(t *testing.T) {
	const na = 1_797_700_000 - 1_797_700_000%60
	mm := append(minutter(na-100_000*60/60, na-50_000, 30), minutter(na-7200, na, 30)...)
	naa, rekord := roligNaa(mm, []Brudd{{S: na - 3600, D: 60}}, na-200_000, na)
	if naa != 3540 {
		t.Errorf("siden siste brudd: %d", naa)
	}
	if rekord < 49_900 || rekord > 50_100 {
		t.Errorf("rekorden skal være strekket før oppholdet: %d", rekord)
	}
	if naa, _ := roligNaa(minutter(na-7200, na-3600, 30), nil, na-7200, na); naa != 0 {
		t.Errorf("det måles ikke nå, så det finnes ikke noe strekk: %d", naa)
	}
	if naa, rekord := roligNaa(nil, nil, 0, na); naa != 0 || rekord != 0 {
		t.Error("tomt")
	}
}

func TestKlarFor(t *testing.T) {
	god := minutter(0, 600, 32)
	if k := klarFor(god, 180, 25); k != (Klar{"ja", "ja", "ja"}) {
		t.Errorf("god linje: %+v", k)
	}
	if k := klarFor(minutter(0, 600, 80), 12, 2); k != (Klar{"greit", "greit", "greit"}) {
		t.Errorf("middels linje: %+v", k)
	}
	if k := klarFor(god, 0, 0); k.Film != "" || k.Samtale != "ja" {
		t.Errorf("uten fartstest vet vi ikke om film går: %+v", k)
	}
	if k := klarFor(god[:0], 180, 25); k != (Klar{}) {
		t.Errorf("for lite målt: %+v", k)
	}
	if k := klarFor(god[:grenseTall.Nok-1], 180, 25); k != (Klar{}) {
		t.Errorf("rett etter start vet vi ikke nok: %+v", k)
	}
	urolig := minutter(0, 720, 32)
	for i := range urolig[:6] {
		urolig[i].F, urolig[i].J = true, 60
	}
	if k := klarFor(urolig, 180, 25); k != (Klar{"ja", "ja", "ja"}) {
		t.Errorf("minutter med hastighetstest skal ikke telle: %+v", k)
	}
	nede := minutter(0, 600, 0)
	for i := range nede {
		nede[i].L = 100
	}
	if k := klarFor(nede, 180, 25); k != (Klar{"nei", "nei", "nei"}) {
		t.Errorf("linja er nede: %+v", k)
	}
}

func TestVaerUtsikt(t *testing.T) {
	na := time.Date(2026, 12, 22, 12, 40, 0, 0, time.Local).Unix()
	time0 := na - 40*60
	x := func(v float64) *float64 { return &v }
	tt := []VaerTime{{T: time0 - 3600, Sym: "heavysnow", Nedbor: x(3)}, {T: time0, Sym: "cloudy"}, {T: time0 + 3600, Sym: "rain", Nedbor: x(0.5)}, {T: time0 + 6*3600, Sym: "snow", Nedbor: x(1)}}
	if u := vaerUtsikt(tt, na); u == nil || u.Tittel != "Snø fra kl. 18" || !u.Merkes {
		t.Errorf("%+v", u)
	}
	if u := vaerUtsikt(tt[:3], na); u == nil || u.Tittel != "Regn fra kl. 13" || u.Merkes {
		t.Errorf("%+v", u)
	}
	if u := vaerUtsikt(tt[1:2], na); u == nil || u.Tittel != "Rolig vær" {
		t.Errorf("%+v", u)
	}
	if u := vaerUtsikt(nil, na); u != nil {
		t.Errorf("uten vær: %+v", u)
	}
}

func TestDognOgNatt(t *testing.T) {
	na := time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)
	idag := midnatt(na).Unix()
	var mm []Minutt
	for h := range 12 {
		p := float32(40)
		if h == 5 {
			p = 28
		} else if h == 9 {
			p = 70
		}
		mm = append(mm, minutter(idag+int64(h)*3600, idag+int64(h+1)*3600, p)...)
	}
	if d := dognet(mm); d == nil || d.Best != 5 || d.Treg != 9 || d.Ping[20] != 0 || len(d.Ping) != 24 {
		t.Errorf("%+v", d)
	}
	if d := dognet(mm[:120]); d != nil {
		t.Errorf("to timer er for lite: %+v", d)
	}
	bb := []Brudd{{S: idag + 4*3600, D: 32}, {S: idag + 9*3600, D: 50}}
	n := natta(mm, bb, []int64{idag + 3*3600}, na)
	if n.Antall != 1 || n.Ute != 32 || n.Maalt != 420 || n.Ping != 40 || !n.Oppd || n.Paagaar {
		t.Errorf("%+v", n)
	}
	if n := natta(mm, bb, nil, time.Unix(idag+2*3600, 0)); !n.Paagaar || n.Antall != 0 || n.Maalt != 120 || n.Oppd {
		t.Errorf("midt på natta: %+v", n)
	}
}

func TestMotForrigeMaaned(t *testing.T) {
	na := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	l := nyttLager(t.TempDir())
	legg := func(d time.Time) {
		for _, m := range minutter(d.Unix(), d.Unix()+600, 30) {
			l.leggTilMinutt(m)
		}
	}
	if x := l.motFor(na, nil); x != nil {
		t.Errorf("ingen målinger i november: %+v", x)
	}
	for _, d := range []time.Time{time.Date(2026, 11, 1, 5, 0, 0, 0, time.Local), time.Date(2026, 11, 3, 5, 0, 0, 0, time.Local), time.Date(2026, 12, 2, 5, 0, 0, 0, time.Local)} {
		legg(d)
		l.leggTilBrudd(Brudd{S: d.Unix(), D: 5})
	}
	x := l.motFor(na, []ForbrukTid{{D: "2026-11-02", Ned: 5}, {D: "2026-11-03", Ned: 100}, {D: "2026-12-01", Ned: 7, Opp: 1}, {D: "2026-12-03", Ned: 100}})
	if x == nil || x.Navn != "november" || x.Dager != 2 {
		t.Fatalf("%+v", x)
	}
	if x.For != (DelMnd{10, 1, 5}) || x.Naa != (DelMnd{10, 1, 8}) {
		t.Errorf("bare hele dager skal telle: %+v", x)
	}
	if x := l.motFor(time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local), nil); x != nil {
		t.Errorf("den første i måneden er det ingen hele dager: %+v", x)
	}
}

func TestKronerIdag(t *testing.T) {
	na := time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)
	s := &Strom{Dager: []StromDag{{D: "2026-12-22", Wh: 800, WhP: 400, Spot: 0.4}}}
	if k := s.kronerIdag(na, &StromStatus{Sone: "NO1", Nett: 45}); k < 1.359 || k > 1.361 { // 0,8 kWh x (1,00 x 1,25 + 0,45)
		t.Errorf("%f", k)
	}
	if k := s.kronerIdag(na.AddDate(0, 0, 1), &StromStatus{}); k != -1 {
		t.Errorf("ikke målt i dag: %f", k)
	}
	if k := s.kronerIdag(na, nil); k != -1 {
		t.Errorf("ukjent: %f", k)
	}
}

// Andre på hjemmenettet skal ikke se forbruket eller enhetene når det er skjult.
func TestVinduerForAndre(t *testing.T) {
	dir := t.TempDir()
	a := &App{dir: dir, lager: nyttLager(dir), maal: &Maaler{}}
	hent := func(fra string) map[string]any {
		r := httptest.NewRequest("GET", "/api/vinduer", nil)
		r.RemoteAddr = fra
		w := httptest.NewRecorder()
		a.apiVinduer(w, r)
		var ut map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &ut); err != nil {
			t.Fatal(err, w.Body.String())
		}
		return ut
	}
	if u := hent("127.0.0.1:5000"); u["enheter"] == nil || u["brudd"] == nil {
		t.Errorf("maskinen selv: %v", u)
	}
	u := hent("192.168.1.20:5000")
	for _, k := range []string{"enheter", "igaar"} {
		if _, ok := u[k]; ok {
			t.Errorf("%s skal ikke vises for andre", k)
		}
	}
	if _, ok := u["mnd"].(map[string]any)["mot"]; ok {
		t.Error("forbruket per måned skal ikke vises for andre")
	}
}
