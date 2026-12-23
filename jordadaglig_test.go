package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestJordaTidOgForfalt(t *testing.T) {
	oslo := time.FixedZone("norsk", 3600)
	for _, id := range []string{"", "a", "b1c2", "en-lang-id-0123456789"} {
		m := jordaMinutt(id)
		if m < 0 || m >= jordaSpredn {
			t.Fatalf("minuttet for %q er %d, utenfor 0 til %d", id, m, jordaSpredn)
		}
		if m != jordaMinutt(id) {
			t.Fatalf("minuttet for %q er ikke fast", id)
		}
		kl := jordaTid(id, time.Date(2026, 12, 23, 15, 0, 0, 0, oslo))
		if kl.Hour() < 3 || kl.Hour() > 5 || kl.Day() != 23 {
			t.Errorf("runden for %q går kl. %s, ventet mellom 03 og 06 samme dag", id, kl.Format("15.04"))
		}
	}
	id := "abc"
	kl := jordaTid(id, time.Date(2026, 12, 23, 0, 0, 0, 0, oslo))
	// Aldri målt: ikke før tidspunktet, men resten av dagen etter det (maskinen kan ha sovet).
	if jordaForfalt(kl.Add(-time.Minute), 0, id) {
		t.Error("forfalt før tidspunktet")
	}
	for _, d := range []time.Duration{0, time.Minute, 9 * time.Hour, 17 * time.Hour} {
		if !jordaForfalt(kl.Add(d), 0, id) {
			t.Errorf("ikke forfalt %v etter tidspunktet", d)
		}
	}
	// Tatt i dag: aldri en til samme dag.
	tatt := kl.Add(2 * time.Minute).Unix()
	for _, d := range []time.Duration{3 * time.Minute, 7 * time.Hour, 17 * time.Hour} {
		if jordaForfalt(kl.Add(d), tatt, id) {
			t.Errorf("forfalt igjen %v etter tidspunktet samme dag", d)
		}
	}
	// Neste dag: først når tidspunktet er passert.
	if jordaForfalt(kl.AddDate(0, 0, 1).Add(-time.Minute), tatt, id) {
		t.Error("forfalt før tidspunktet dagen etter")
	}
	if !jordaForfalt(kl.AddDate(0, 0, 1), tatt, id) {
		t.Error("ikke forfalt dagen etter")
	}
	// Tatt sent i går kveld (maskinen våknet sent): det går minst seks timer før neste.
	sent := time.Date(2026, 12, 22, 23, 50, 0, 0, oslo)
	if jordaForfalt(kl, sent.Unix(), id) {
		t.Error("forfalt under seks timer etter forrige runde")
	}
	if !jordaForfalt(sent.Add(7*time.Hour), sent.Unix(), id) {
		t.Error("ikke forfalt sju timer etter en runde i går")
	}
	// Flere dager i dvale: én runde, ikke en for hver dag som gikk.
	uke := kl.AddDate(0, 0, 7).Add(4 * time.Hour)
	if !jordaForfalt(uke, tatt, id) || jordaForfalt(uke.Add(time.Hour), uke.Unix(), id) {
		t.Error("etter en uke i dvale skal det gå akkurat én runde")
	}
	// Klokka stilt litt tilbake: ingen ny runde. Et tidspunkt langt fram i tid er en feil, og stopper ikke rundene.
	if jordaForfalt(kl.Add(time.Hour), kl.Add(20*time.Hour).Unix(), id) {
		t.Error("forfalt selv om forrige runde er senere samme dag")
	}
	if !jordaForfalt(kl.Add(time.Hour), kl.AddDate(1, 0, 0).Unix(), id) {
		t.Error("et tidspunkt et år fram i tid stopper rundene")
	}
}

func TestJordaHinder(t *testing.T) {
	ok := jordaForhold{Godtatt: true, Egen: true, Linja: true}
	if h := jordaHinder(ok); h != "" {
		t.Errorf("alt i orden ga hinderet %q", h)
	}
	for navn, f := range map[string]func(*jordaForhold){
		"ikke godtatt": func(f *jordaForhold) { f.Godtatt = false },
		"pause":        func(f *jordaForhold) { f.Pause = true },
		"linja nede":   func(f *jordaForhold) { f.Linja = false },
		"annen linje":  func(f *jordaForhold) { f.AnnenLinje = true },
		"fartstest":    func(f *jordaForhold) { f.Fart = true },
		"runde pågår":  func(f *jordaForhold) { f.Kjorer = true },
	} {
		x := ok
		f(&x)
		if jordaHinder(x) == "" {
			t.Errorf("%s stoppet ikke runden", navn)
		}
	}
}

func TestJordaValg(t *testing.T) {
	if v := jordaValg(nil); len(v) != len(regioner) {
		t.Errorf("uten tidligere runder: %d steder, ventet alle %d", len(v), len(regioner))
	}
	runder := []JordaRunde{
		{T: 1, Res: map[string]float64{"eu-west-2": 40, "eu-north-1": 0, "ukjent": 5}},
		{T: 2, Res: map[string]float64{"ap-southeast-2": 300}, Auto: true},
	}
	v := jordaValg(runder)
	if len(v) != 2 || v[0] != "eu-north-1" || v[1] != "eu-west-2" {
		t.Errorf("valget ble %v, ventet stedene fra den siste runden brukeren startet selv", v)
	}
	if v := jordaValg([]JordaRunde{{T: 2, Res: map[string]float64{"eu-north-1": 30}, Auto: true}}); len(v) != len(regioner) {
		t.Errorf("bare daglige runder: %d steder, ventet alle", len(v))
	}
	if v := jordaValg([]JordaRunde{{T: 2, Res: map[string]float64{"ukjent": 30}}}); len(v) != len(regioner) {
		t.Errorf("en runde uten kjente steder: %d steder, ventet alle", len(v))
	}
}

func TestJordaDagTall(t *testing.T) {
	oslo := time.FixedZone("norsk", 3600)
	dag := func(d, time_ int) int64 { return time.Date(2026, 12, d, time_, 0, 0, 0, oslo).Unix() }
	na := time.Date(2026, 12, 23, 12, 0, 0, 0, oslo)
	if n, fra, st := jordaDagTall(nil, na); n != 0 || fra != "" || len(st) != 0 {
		t.Error("uten runder skal alt være tomt")
	}
	runder := []JordaRunde{
		{T: dag(1, 4), Res: map[string]float64{"eu-north-1": 50}},
		{T: dag(10, 4), Res: map[string]float64{"eu-north-1": 90, "ukjent": 5}, AL: true}, // annen linje: ikke med
		{T: dag(20, 4), Res: map[string]float64{"eu-north-1": 30, "eu-west-2": 0}, Auto: true},
		{T: dag(21, 4), Res: map[string]float64{"eu-north-1": 40}, Auto: true},
		{T: dag(21, 9), Res: map[string]float64{"eu-north-1": 44}},
		{T: dag(21, 20), Res: map[string]float64{"eu-north-1": 60}},
		{T: dag(23, 4), Res: map[string]float64{"eu-north-1": 36, "us-east-1": 110}, Auto: true},
		{T: 0, Res: map[string]float64{"eu-north-1": 1}},
	}
	n, fra, st := jordaDagTall(runder, na)
	if n != 4 || fra != "2026-12-01" {
		t.Errorf("dager %d fra %s, ventet 4 fra 2026-12-01", n, fra)
	}
	if _, ok := st["eu-west-2"]; ok {
		t.Error("et sted som aldri svarte, skal ikke være med")
	}
	if _, ok := st["ukjent"]; ok {
		t.Error("et ukjent sted skal ikke være med")
	}
	s := st["eu-north-1"]
	if s.N != 4 || len(s.P) != 4 || s.P[0].D != "2026-12-01" || s.P[3].D != "2026-12-23" {
		t.Fatalf("dagene ble %+v", s.P)
	}
	if s.P[2].V != 44 { // tre runder den 21.: medianen
		t.Errorf("den 21. ble %v, ventet medianen 44", s.P[2].V)
	}
	if s.Midt != 40 { // dagene 50, 30, 44, 36
		t.Errorf("vanlig verdi %v, ventet 40", s.Midt)
	}
	if s.Best.D != "2026-12-20" || s.Best.V != 30 || s.Verst.D != "2026-12-01" || s.Verst.V != 50 {
		t.Errorf("beste %+v og dårligste %+v", s.Best, s.Verst)
	}
	if s.UkeN != 3 || s.Uke != 36 { // 17. til 23.: 30, 44, 36
		t.Errorf("siste uke %v av %d dager, ventet 36 av 3", s.Uke, s.UkeN)
	}
	// Én eneste dag gir også tall.
	if u := st["us-east-1"]; u.N != 1 || u.Midt != 110 || u.Best != u.Verst || u.UkeN != 1 {
		t.Errorf("ett sted med én dag ble %+v", u)
	}
	// Er den siste runden over en annen linje, vises bare de.
	n, _, st = jordaDagTall(append(runder[:7:7], JordaRunde{T: dag(23, 10), Res: map[string]float64{"eu-north-1": 80}, AL: true}), na)
	if n != 2 || st["eu-north-1"].N != 2 || st["eu-north-1"].Verst.V != 90 {
		t.Errorf("annen linje: %d dager, %+v", n, st["eu-north-1"])
	}
}

func TestJordaBeskjaer(t *testing.T) {
	var r []JordaRunde
	for i := 0; i < 500; i++ { // én om dagen i 500 dager
		r = append(r, JordaRunde{T: int64(1_700_000_000 + i*86400), Res: map[string]float64{"eu-north-1": 30}})
	}
	ut := jordaBeskjaer(r)
	if len(ut) != jordaDager+1 || ut[len(ut)-1].T != r[499].T || ut[0].T != r[499].T-jordaDager*86400 {
		t.Errorf("%d runder igjen, ventet %d", len(ut), jordaDager+1)
	}
	r = nil
	for i := 0; i < jordaMaks+50; i++ { // mange samme dag
		r = append(r, JordaRunde{T: int64(1_700_000_000 + i)})
	}
	if ut := jordaBeskjaer(r); len(ut) != jordaMaks || ut[0].T != r[50].T {
		t.Errorf("%d runder igjen, ventet %d", len(ut), jordaMaks)
	}
	if ut := jordaBeskjaer(nil); len(ut) != 0 {
		t.Error("tom logg skal være tom")
	}
}

// En ødelagt eller manglende fil gir en tom logg, og den daglige runden blir husket som automatisk.
func TestJordaLoggDaglig(t *testing.T) {
	dir := t.TempDir()
	odelagt := filepath.Join(dir, "odelagt.json")
	if err := os.WriteFile(odelagt, []byte(`[{"t":1,"res":{"eu-north-1":`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, fil := range []string{odelagt, filepath.Join(dir, "finnes-ikke.json")} {
		j := &JordaLogg{}
		j.last(fil)
		if len(j.Runder) != 0 {
			t.Errorf("%s ga %d runder", filepath.Base(fil), len(j.Runder))
		}
		if n, _, st := jordaDagTall(j.kopi(), time.Now()); n != 0 || len(st) != 0 {
			t.Error("tom logg ga tall")
		}
	}
	fil := filepath.Join(dir, "jorda.json")
	j := &JordaLogg{}
	j.last(fil)
	j.legg(JordaRunde{T: 100, Res: map[string]float64{"eu-north-1": 30}, Auto: true})
	j.legg(JordaRunde{T: 200, Res: map[string]float64{"eu-north-1": 31}})
	ny := &JordaLogg{}
	ny.last(fil)
	if len(ny.Runder) != 2 || !ny.Runder[0].Auto || ny.Runder[1].Auto {
		t.Errorf("etter omstart: %+v", ny.Runder)
	}
	// Runder fra før 0.9.4 har ikke feltet, og regnes som startet av brukeren.
	var gammel []JordaRunde
	if json.Unmarshal([]byte(`[{"t":5,"res":{"eu-north-1":30}}]`), &gammel) != nil || gammel[0].Auto {
		t.Error("en gammel runde ble lest som automatisk")
	}
}

// Den daglige runden deler ikke noe nytt: det som går ut, er fortsatt bare stedene og hele millisekunder.
func TestJordaDagligDelerDetSamme(t *testing.T) {
	na := time.Now().Unix()
	res := map[string]float64{"eu-north-1": 33.6, "sa-east-1": 0}
	selv := jordaTilDeling(&JordaRunde{T: na - 60, Res: res}, na)
	auto := jordaTilDeling(&JordaRunde{T: na - 60, Res: res, Auto: true}, na)
	a, _ := json.Marshal(selv)
	b, _ := json.Marshal(auto)
	if string(a) != string(b) || string(a) != `{"eu-north-1":34}` {
		t.Errorf("delt fra egen runde %s og fra daglig runde %s", a, b)
	}
}
