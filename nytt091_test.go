package main

// Tester for 0.9.1: ro etter oppstart og dvale før det varsles, Wi-Fi uten posisjonstilgang, og tallene i vinduene.

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func titler(h []Hendelse) (ut []string) {
	for _, x := range h {
		ut = append(ut, x.Tittel)
	}
	return ut
}

func TestRoEtterDvale(t *testing.T) {
	na := int64(1_800_000_000)
	god := tilstand{Nettet: "ja", Uro: "-", Antenne: "ja", HarDish: true, Grunn: "-", Strup: "-", Sperre: "-", Svakt: "nei", Gps: "ja"}
	daarlig := god
	daarlig.Svakt, daarlig.Grunn, daarlig.Varsler = "ja", "søker etter satellitter", []string{"motors_stuck"}
	var s overvaker
	s.steg(god, na)
	na += 8 * 3600 // maskinen sov
	s.steg(daarlig, na)
	for i := int64(5); i < roSek; i += 5 {
		if h := s.steg(daarlig, na+i); len(h) != 0 {
			t.Fatalf("%d s etter dvale skal det være stille: %v", i, titler(h))
		}
	}
	var h []Hendelse
	for i := int64(roSek); i < roSek+60; i += 5 {
		h = append(h, s.steg(daarlig, na+i)...)
	}
	if len(h) != 3 {
		t.Errorf("varer feilene, skal de meldes når roen er over: %v", titler(h))
	}
}

func TestKontaktMedAntennen(t *testing.T) {
	kjor := func(brudd bool, sek int64) []Hendelse {
		var s overvaker
		na := int64(1_800_000_000)
		n := tilstand{Nettet: "ja", Uro: "-", Antenne: "ja"}
		s.steg(n, na)
		n.Antenne = "nei"
		if brudd {
			n.Brudd, n.BruddFra = true, na
		}
		var ut []Hendelse
		for i := int64(5); i <= sek; i += 5 {
			for _, h := range s.steg(n, na+i) {
				if h.Gruppe == "antenne" {
					ut = append(ut, h)
				}
			}
		}
		return ut
	}
	if h := kjor(false, 175); len(h) != 0 {
		t.Errorf("under tre minutter er for tidlig: %v", titler(h))
	}
	h := kjor(false, 180)
	if len(h) != 1 || h[0].Alvor || len(antVarsler(h, false)) != 0 {
		t.Errorf("virker internett, skal det bare stå i loggen: %+v", h)
	}
	if slag, _, _ := sakStart(h[0]); slag != "" {
		t.Error("og det skal ikke bli en sak")
	}
	if h := kjor(true, 180); len(h) != 1 || !h[0].Alvor || h[0].Tittel != "Fikk ikke kontakt med antennen" {
		t.Errorf("med brudd er det alvor: %+v", h)
	}
}

func TestRoTid(t *testing.T) {
	var r roTid
	na := int64(1_800_000_000)
	if !r.steg(na, false) {
		t.Error("etter oppstart skal det være ro")
	}
	for i := int64(5); i < roSek; i += 5 {
		if !r.steg(na+i, false) {
			t.Fatalf("ro etter %d s", i)
		}
	}
	if r.steg(na+roSek, false) || r.steg(na+roSek+5, false) {
		t.Error("etter tre minutter skal varslene virke")
	}
	if !r.steg(na+roSek+10, true) || !r.steg(na+roSek+15, false) {
		t.Error("uten nett begynner roen på nytt")
	}
	if r.steg(na+roSek+10+roSek, false) == false {
		t.Error("et hopp i tiden er dvale")
	}
}

func TestWifiSanntid(t *testing.T) {
	lag := func(x ...int32) (b []byte) {
		for _, v := range x {
			b = binary.LittleEndian.AppendUint32(b, uint32(v))
		}
		return b
	}
	w := wifiSanntid(lag(10, 100, 2402000, 1201000, 0, 1, 0, 6135, 0, -33, 9)) // slik Windows 11 svarte 22.12.2026
	if w == nil || *w != (Wifi{Signal: 100, Baand: "6 GHz", Fart: 2402, FartUt: 1201, Gen: 6, Dbm: -33}) {
		t.Errorf("fikk %+v", w)
	}
	if w := wifiSanntid(lag(8, 40, 433000, 433000, 0, 1, 0, 5180, 0, -70)); w == nil || w.Baand != "5 GHz" || w.Gen != 5 {
		t.Errorf("5 GHz: %+v", w)
	}
	for _, b := range [][]byte{nil, lag(10, 100), lag(10, 0, 0, 0, 0, 0, 0, 0, 0, 0), lag(10, 400, 0, 0, 0, 0, 0, 0, 0, 0)} {
		if w := wifiSanntid(b); w != nil {
			t.Errorf("tull skal ikke bli tall: %+v", w)
		}
	}
}

func TestKvalitetOgTester(t *testing.T) {
	k := kvalitetFor([]Minutt{{N: 12, A: 30, J: 4}, {N: 12, A: 40, J: 6, L: 3}, {N: 12, A: 32, J: 5}, {N: 12, A: 400, J: 90, F: true}, {}})
	if k != (Kval{Ping: 32, Jit: 5, Tap: 1, Min: 3}) {
		t.Errorf("kvalitet: %+v", k)
	}
	if testeneFor(nil, 10) != nil {
		t.Error("uten tester er det ingenting å vise")
	}
	f := testeneFor([]Fart{{T: 1, Ned: 200, Opp: 20, Ping: 25}, {T: 2, Ned: 30, Opp: 13, Ping: 40, AL: true}, {T: 3, Ned: 50, Opp: 15, Ping: 44, PNed: 90, AL: true}}, 10)
	if f == nil || *f != (Tester{N: 2, Ned: 40, Opp: 14, Topp: 50, Ping: 42, Last: 90}) {
		t.Errorf("bare tester over samme linje skal være med: %+v", f)
	}
}

func TestWifiVarselOgGraf(t *testing.T) {
	na := int64(1_800_000_000)
	na -= na % 60
	lag := func(signal, fart, antall int) (mm []Minutt) {
		for i := antall; i > 0; i-- {
			mm = append(mm, Minutt{T: na - int64(i)*60, N: 12, WS: signal, WF: fart})
		}
		return mm
	}
	if v := wifiVarsel(lag(35, 58, 10), na+10); v == nil || v.Type != "wifi_svak" {
		t.Error("svakt signal og treg kobling i ti minutter skal varsles")
	}
	for navn, mm := range map[string][]Minutt{
		"godt signal, sparer strøm": lag(95, 58, 10), "svakt, men raskt nok": lag(50, 400, 10), "for kort tid": lag(35, 58, 5), "kabel": lag(0, 0, 10), "fart ikke oppgitt": lag(35, 0, 10),
	} {
		if v := wifiVarsel(mm, na+10); v != nil {
			t.Errorf("%s skal ikke varsles", navn)
		}
	}
	bedre := lag(35, 58, 10)
	bedre[6].WS = 80
	if wifiVarsel(bedre, na+10) != nil {
		t.Error("ett godt minutt nullstiller")
	}
	mm := []Minutt{{T: 600, WS: 80}, {T: 660, WS: 20}, {T: 720, WS: 90}, {T: 1200, N: 12}}
	if p := linjePunkter(mm, "wifi", 0, 300); len(p) != 1 || p[0] != [3]float64{600, 80, 20} {
		t.Errorf("midtverdi og laveste minutt, og hull på kabel: %v", p)
	}
}

func TestOppdaterFraVarsel(t *testing.T) {
	a, err := nyApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if a.oppdaterFraVarsel(43) || len(a.installerNa) != 0 {
		t.Error("uten en klar versjon skal ingenting installeres")
	}
	a.settOppd("klar", &manifest{Nr: 43, Versjon: "0.9.2"})
	if a.oppdaterFraVarsel(42) || a.oppdaterFraVarsel(0) || len(a.installerNa) != 0 {
		t.Error("et gammelt varsel skal ikke installere en annen versjon")
	}
	if !a.oppdaterFraVarsel(43) || !a.oppdaterFraVarsel(43) || <-a.installerNa != 43 {
		t.Error("trykk på varselet skal godkjenne akkurat den versjonen, også ved dobbeltklikk")
	}
}

func TestJordaLogg(t *testing.T) {
	fil := filepath.Join(t.TempDir(), "jorda.json")
	j := &JordaLogg{}
	j.last(fil)
	j.legg(JordaRunde{T: 1, Res: map[string]float64{"eu-north-1": 0}})
	if s, n, _ := j.tall(); s != nil || n != 0 {
		t.Error("en runde uten svar skal ikke huskes")
	}
	for i, v := range []float64{40, 30, 35} {
		j.legg(JordaRunde{T: int64(10 + i), Res: map[string]float64{"eu-north-1": v, "ap-southeast-2": 0}})
	}
	j.legg(JordaRunde{T: 20, Res: map[string]float64{"eu-north-1": 90}, AL: true})
	if _, n, st := j.tall(); n != 1 || st["eu-north-1"].Midt != 90 {
		t.Errorf("VPN skal ikke blandes med Starlink: %d %+v", n, st)
	}
	j.legg(JordaRunde{T: 30, Res: map[string]float64{"eu-north-1": 32}})
	ny := &JordaLogg{}
	ny.last(fil)
	s, n, st := ny.tall()
	x := st["eu-north-1"]
	if s == nil || s.T != 30 || n != 4 || x.N != 4 || x.Sist != 32 || x.Best != 30 || x.Midt < 32 || x.Midt > 35 {
		t.Errorf("etter omstart: %d %+v", n, x)
	}
	if _, ok := st["ap-southeast-2"]; ok {
		t.Error("et sted som aldri svarte, skal ikke ha tall")
	}
	for i := 0; i < jordaMaks+5; i++ {
		ny.legg(JordaRunde{T: int64(100 + i), Res: map[string]float64{"eu-north-1": 30}})
	}
	if len(ny.Runder) != jordaMaks {
		t.Errorf("loggen skal ha et tak, ble %d", len(ny.Runder))
	}
}

func TestDageneFor(t *testing.T) {
	na := time.Date(2026, 12, 3, 12, 0, 0, 0, time.Local)
	d1, d3 := time.Date(2026, 12, 1, 8, 0, 0, 0, time.Local).Unix(), time.Date(2026, 12, 3, 0, 0, 0, 0, time.Local).Unix()
	d := dageneFor([]Minutt{{T: d1, N: 12}, {T: d3 + 60, N: 12}}, []Brudd{{S: d3 - 30, D: 60}}, na)
	if len(d) != 3 || !d[0].Maalt || d[1].Maalt || !d[2].Maalt || d[0].Brudd != 0 || d[1].Brudd != 1 || d[2].Brudd != 1 {
		t.Errorf("ble %+v", d)
	}
}

func TestNettVakt(t *testing.T) {
	var v nettVakt
	if v.steg("hjemme", 1000) {
		t.Error("første gang er ikke et bytte")
	}
	if v.steg("hjemme", 1005) {
		t.Error("samme nett skal ikke spørre på nytt")
	}
	if !v.steg("", 1010) || !v.steg("jobb", 1015) || v.steg("jobb", 1020) {
		t.Error("uten nett og et nytt nett er bytter, og bare én gang hver")
	}
	if !v.steg("jobb", 1020+3600) {
		t.Error("etter dvale skal adressen hentes på nytt, også på samme nett")
	}
}

func TestFartVisning(t *testing.T) {
	var v fartVisning
	v.start()
	v.nedFerdig(171.6)
	if x := v.les(); !x.Kjorer || x.Fase != "opp" || x.Ned != 172 {
		t.Errorf("midt i testen: %+v", x)
	}
	v.ferdig(nil)
	if x := v.les(); x.Kjorer || x.Nr != 1 || x.Feil != "" {
		t.Errorf("ferdig: %+v", x)
	}
	v.start()
	v.ferdig(fmt.Errorf("%w etter 2 s", avvist(429)))
	if x := v.les(); x.Nr != 2 || !strings.Contains(x.Feil, "Cloudflare") {
		t.Errorf("avvist av Cloudflare: %+v", x)
	}
}

func TestIntervaller(t *testing.T) {
	if dishHver(0, 5) != 10 || dishHver(0, 60) != 60 || dishHver(20, 5) != 20 {
		t.Error("feil takt for antennen")
	}
	if wifiLesHver(0, false) != 30*time.Second || wifiLesHver(0, true) != 15*time.Minute || wifiLesHver(1, true) != 3*time.Minute || wifiLesHver(5, false) != 5*time.Minute {
		t.Error("feil takt for Wi-Fi")
	}
	c := Config{AntHver: 999, WifiHver: -4}
	if c.settIntervall(); c.AntHver != 0 || c.WifiHver != 0 {
		t.Error("ukjente verdier skal gi standarden")
	}
}

func TestOppdPause(t *testing.T) {
	if oppdPause(1) != 15*time.Minute || oppdPause(2) != time.Hour || oppdPause(3) != 12*time.Hour || oppdPause(9) != 12*time.Hour {
		t.Error("feil ventetid etter en mislykket oppdatering")
	}
}

func TestHjemTallTilDeling(t *testing.T) {
	var mm []Minutt
	for i := 0; i < 30; i++ {
		mm = append(mm, Minutt{WS: 73, WF: 866})
	}
	wf := &Wifi{Baand: "5 GHz", Gen: 6, Punkt: "ab:cd", Kanal: 44, Signal: 90}
	h := lagHjemTall(mm, false, wf)
	if h == nil || *h != (hjemTall{Kobling: "wifi", Baand: "5", Signal: 75, Fart: 870, Gen: 6}) {
		t.Errorf("fikk %+v", h)
	}
	if h := lagHjemTall(mm, true, wf); h == nil || *h != (hjemTall{Kobling: "kabel"}) {
		t.Errorf("på kabel skal bare det sendes: %+v", h)
	}
	if h := lagHjemTall(mm, false, nil); h != nil {
		t.Errorf("er Wi-Fi ikke lest, skal det ikke gjettes: %+v", h)
	}
	if h := lagHjemTall(mm[:5], false, wf); h == nil || h.Signal != 0 || h.Fart != 0 {
		t.Errorf("for få minutter skal ikke gi tall: %+v", h)
	}
}

func TestJordaTilDeling(t *testing.T) {
	na := int64(1_800_000_000)
	r := &JordaRunde{T: na - 3600, Res: map[string]float64{"eu-north-1": 33.6, "sa-east-1": 0, "ukjent": 20}}
	if u := jordaTilDeling(r, na); len(u) != 1 || u["eu-north-1"] != 34 {
		t.Errorf("fikk %v", u)
	}
	r.AL = true
	if u := jordaTilDeling(r, na); u != nil {
		t.Errorf("målt over VPN skal ikke deles: %v", u)
	}
	if u := jordaTilDeling(&JordaRunde{T: na - 40*86400, Res: r.Res}, na); u != nil {
		t.Errorf("gammel måling skal ikke deles: %v", u)
	}
	if u := jordaTilDeling(nil, na); u != nil {
		t.Errorf("uten målinger skal ingenting deles: %v", u)
	}
}

func TestHjemmetallSendesIkkeUtenJa(t *testing.T) {
	b, err := json.Marshal(rapport{})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); strings.Contains(s, `"hj"`) || strings.Contains(s, `"jr"`) {
		t.Errorf("feltene skal være helt borte: %s", s)
	}
}
