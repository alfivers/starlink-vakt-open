package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKorteBrudd(t *testing.T) {
	const na = int64(1_800_000_000)
	k := korteBrudd{sist: na}
	if h := k.steg([]Brudd{{S: na + 10, D: 40}, {S: na + 100, D: 4, K: "hindring"}}, na+10, na+105, false); h != nil {
		t.Fatalf("skal vente litt på flere: %+v", h)
	}
	h := k.steg(nil, na+10, na+170, false)
	if h == nil || h.Tittel != "Kort brudd" || h.T != na+100 || !strings.Contains(h.Tekst, "4 sekunder") || !strings.Contains(h.Tekst, "Årsak: noe sto i veien") {
		t.Fatalf("%+v", h)
	}
	// Rett etterpå samles de på én linje, og et brudd som er sett, kommer ikke igjen.
	bb := []Brudd{{S: na + 100, D: 4}, {S: na + 300, D: 3, K: "nett"}, {S: na + 400, D: 6, K: "ute"}, {S: na + 500, D: 5, K: "nett"}}
	if h := k.steg(bb, na+10, na+505, false); h != nil {
		t.Fatalf("for tidlig: %+v", h)
	}
	h = k.steg(bb, na+10, na+505+kortSamle, false)
	if h == nil || h.Tittel != "3 korte brudd" || !strings.Contains(h.Tekst, "til sammen 14 sekunder") || !strings.Contains(h.Tekst, "varte 6 sekunder") || strings.Contains(h.Tekst, "Årsak") {
		t.Fatalf("%+v", h)
	}
	if h := k.steg([]Brudd{{S: na + 2000, D: 4}}, 0, na+2005, true); h != nil || len(k.vent) != 0 {
		t.Error("rett etter dvale skal korte utfall ikke i loggen")
	}
	if slag, _, _ := sakStart(*kortP(bb[1:2])); slag != "" {
		t.Error("et kort brudd skal ikke åpne en sak")
	}
}

func kortP(bb []Brudd) *Hendelse { h := kortHendelse(bb); return &h }

func TestLoggenSkriverBareDetNye(t *testing.T) {
	fil := filepath.Join(t.TempDir(), "hendelser.json")
	na := time.Now().Unix()
	g := &Logg{}
	g.last(fil)
	g.legg(Hendelse{T: na - 30, Tittel: "a"}, Hendelse{T: na - 20, Tittel: "b"})
	g.leggSortert([]Hendelse{{T: na - 25, Tittel: "mellom"}})
	if _, err := os.Stat(fil); err == nil {
		t.Error("hele loggen ble skrevet for tre hendelser")
	}
	ny := &Logg{}
	ny.last(fil)
	if l := ny.alle(); len(l) != 3 || l[1].Tittel != "mellom" {
		t.Fatalf("etter omstart: %+v", l)
	}
	// Strømmen går mellom de to skrivingene: hendelsene står begge steder, men skal bare komme én gang.
	b, _ := os.ReadFile(ny.nyFil())
	ny.mu.Lock()
	ny.skrivHele()
	ny.mu.Unlock()
	os.WriteFile(ny.nyFil(), b, 0o600)
	to := &Logg{}
	to.last(fil)
	if l := to.alle(); len(l) != 3 {
		t.Errorf("dobbelt: %+v", l)
	}
	for i := 0; i < hendelseNye+5; i++ {
		to.legg(Hendelse{T: na, Tittel: "x"})
	}
	if to.nye > 10 {
		t.Errorf("%d linjer venter ennå", to.nye)
	}
	to.toem()
	for _, p := range []string{fil, to.nyFil()} {
		if _, err := os.Stat(p); err == nil {
			t.Error("ligger igjen etter tømming:", filepath.Base(p))
		}
	}
}

func TestMinnekortSamlerMinutter(t *testing.T) {
	paaKort.Store(true)
	defer paaKort.Store(false)
	l := nyttLager(t.TempDir())
	t0 := time.Now().Truncate(time.Minute).Unix() - 3600
	antall := func() int {
		n := 0
		l.ventMu.Lock()
		n = len(l.vent)
		l.ventMu.Unlock()
		return n
	}
	for i := int64(0); i < 13; i++ {
		l.leggTilMinutt(Minutt{T: t0 + i*60, N: 24})
	}
	if n := antall(); n != 3 {
		t.Errorf("%d minutter venter, ventet 3", n)
	}
	n := 0
	l.hverLagret(func(Minutt) { n++ })
	if n != 13 || antall() != 0 {
		t.Errorf("eksporten fant %d av 13 minutter", n)
	}
	if m := nyttLager(l.dir).alleMinutter(0); len(m) != 13 {
		t.Errorf("etter omstart: %d minutter", len(m))
	}
	if skrivesNaa(1000, 1000+kortFilHver-1) || !skrivesNaa(1000, 1000+kortFilHver) || !skrivesNaa(0, 5) || !skrivesNaa(1000, 900) {
		t.Error("store filer skrives til feil tid")
	}
}

func TestBruddetLagresUtenLaasen(t *testing.T) {
	l := nyttLager(t.TempDir())
	m := nyMaaler(l)
	t0 := time.Unix(time.Now().Unix()-60, 0)
	for i := 0; i < 5; i++ {
		m.registrer(&pingSvar{maal: i % 2, tid: t0.Add(time.Duration(i) * time.Second)})
	}
	m.registrer(&pingSvar{maal: 0, ms: 30, tid: t0.Add(5 * time.Second)})
	if bb := l.hvertBrudd(0); len(bb) != 1 || bb[0].D != 5 || m.naa().Brudd {
		t.Errorf("%+v, pågår %v", bb, m.naa().Brudd)
	}
	m.registrer(&pingSvar{maal: 1, ms: 30, tid: t0.Add(6 * time.Second)})
	if len(l.hvertBrudd(0)) != 1 {
		t.Error("bruddet ble lagret to ganger")
	}
}

func TestPersonvernetBegynnerMedProgrammet(t *testing.T) {
	inn := []SideBit{{T: "h1", Tekst: "Personvern"}, {T: "p", Tekst: "Kort sagt"}, {T: "h2", Tekst: "Starlink-vakt"}, {T: "p", Tekst: "Programmet"}, {T: "h2", Tekst: "Rettigheter"}, {T: "p", Tekst: "Innsyn"}}
	var fikk []string
	for _, b := range programmetForst(inn) {
		fikk = append(fikk, b.Tekst)
	}
	if s := strings.Join(fikk, "|"); s != "Når du bruker programmet|Programmet|Når du bruker nettsiden|Kort sagt|Rettigheter|Innsyn" {
		t.Error(s)
	}
	if n := len(programmetForst(inn[:2])); n != 2 {
		t.Error("en side uten avsnittet skal være som før")
	}
}
