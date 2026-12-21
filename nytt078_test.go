package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInnstillingerEtterStrombrudd(t *testing.T) {
	dir := t.TempDir()
	a, err := nyApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.cfg.Postnr = "7010"
	a.lagre()
	id, p := a.cfg.ID, filepath.Join(dir, "innstillinger.json")
	os.WriteFile(p, []byte("\x00\x00\x00"), 0o600)
	if a, err = nyApp(dir); err != nil || a.cfg.ID != id || a.cfg.Postnr != "7010" {
		t.Fatalf("reservekopien ble ikke brukt: %v %+v", err, a)
	}
	os.WriteFile(p, []byte("{"), 0o600)
	os.WriteFile(p+".bak", nil, 0o600)
	if a, err = nyApp(dir); err != nil || a.cfg.ID == id || a.cfg.Godtatt != "" || !a.cfg.AutoOppdater {
		t.Fatalf("skal starte med tomme innstillinger: %v", err)
	}
}

func TestOdelagtLinje(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.jsonl")
	os.WriteFile(p, []byte("1\n"+strings.Repeat("x", 200_000)+"\n\x00\x00{\"a"), 0o600)
	leggTilLinje(p, 2)
	var l []string
	lesLinjer(p, func(b []byte) { l = append(l, string(b)) })
	if strings.Join(l, "|") != `1|{"a|2` {
		t.Fatalf("fikk %q", l)
	}
}

func TestKlokkaIFramtida(t *testing.T) {
	l := nyttLager(t.TempDir())
	na := time.Now().Unix()
	l.leggTilMinutt(Minutt{T: na - 120})
	l.leggTilMinutt(Minutt{T: na + 40*86400})
	l.leggTilMinutt(Minutt{T: na - 60})
	if mm := l.minutter(0); len(mm) != 2 || mm[1].T != na-60 {
		t.Fatalf("målingene stoppet: %+v", mm)
	}
}

func TestBruddStart(t *testing.T) {
	l := nyttLager(t.TempDir())
	m := nyMaaler(l)
	m.lokal = &Lokal{}
	t0 := time.Now().Add(-time.Minute).Truncate(time.Second)
	ping := func(sek int, ms float32) {
		m.registrer(&pingSvar{tid: t0.Add(time.Duration(sek) * time.Second), ms: ms})
	}
	ping(0, 30)
	for i, s := range []int{5, 10, 11, 12, 13} { // den første tapte er fem sekunder før den neste
		if i < bruddGrense+1 {
			ping(s, 0)
		}
	}
	ping(20, 30)
	bb := l.alleBrudd(0)
	if len(bb) != 1 || bb[0].S != t0.Unix()+5 || bb[0].D != 15 {
		t.Fatalf("bruddet skal starte ved første tapte ping: %+v", bb)
	}
	for i := 0; i <= bruddGrense; i++ {
		ping(30+i, 0)
	}
	m.avbryt(true)
	if bb = l.alleBrudd(0); len(bb) != 2 || m.naa().Brudd {
		t.Fatalf("pause midt i et brudd: %+v", bb)
	}
	for i := 0; i <= bruddGrense; i++ {
		ping(40+i, 0)
	}
	m.avbryt(false)
	if len(l.alleBrudd(0)) != 2 {
		t.Fatal("maskinen mistet nettet: skal ikke bli et brudd")
	}
}

func TestLoggVedPause(t *testing.T) {
	var s overvaker
	s.steg(tilstand{Nettet: "ja"}, 1000)
	s.steg(tilstand{Nettet: "ja", Brudd: true, BruddFra: 1000}, 1005)
	lukket := false
	for _, h := range s.steg(tilstand{Nettet: "ja", Pause: true}, 1010) {
		if h.Tittel == "Linja er tilbake" {
			t.Fatalf("vi vet ikke om linja er tilbake: %+v", h)
		}
		lukket = lukket || h.Tittel == bruddUferdig
	}
	if !lukket {
		t.Error("bruddet ble ikke avsluttet i loggen: saken blir stående åpen")
	}
}

func TestBruddAarsak(t *testing.T) {
	if s := bruddAarsak([]Brudd{{D: 10, K: "lokal"}, {D: 60, K: "nett"}}); !strings.Contains(s, "Starlink") {
		t.Error(s)
	}
	if s := bruddAarsak([]Brudd{{D: 10, K: "lokal"}, {D: 60}}); s != "" {
		t.Error("ukjent årsak: ", s)
	}
	if bruddAarsak(nil) != "" {
		t.Error("ingen brudd")
	}
}

func TestHvilePing(t *testing.T) {
	if p := hvilePing([]Minutt{{A: 30}, {A: 32}, {A: 400, F: true}, {A: 31}}, 250); p != 31 {
		t.Error(p)
	}
	if hvilePing(nil, 28) != 28 {
		t.Error("uten minutter brukes siste ping")
	}
}

func TestStorVarselOgTimetak(t *testing.T) {
	v := &Varsler{ko: make(chan Varsel, 64), sist: map[string]int64{}}
	na := int64(1_800_000_000)
	for i := int64(0); i < varselMaksTime; i++ {
		v.leggTil(Varsel{Type: "tilbake"}, true, na+i)
	}
	if v.leggTil(Varsel{Type: "ny_ip"}, true, na+50) || !v.leggTil(Varsel{Type: "storm"}, true, na+60) || !v.leggTil(Varsel{Type: "brudd"}, true, na+70) {
		t.Error("storm og brudd skal fram selv om timen er full")
	}
}

func TestStromSatser(t *testing.T) {
	for aar, vil := range map[int]float64{2025: 0.40, 2026: 0.40, 2027: 0.45, 2028: 0.45} {
		if satsFor(aar).norge != vil {
			t.Errorf("%d: %v", aar, satsFor(aar).norge)
		}
	}
	s := &Strom{sone: "NO1"}
	jan := time.Date(2027, 1, 5, 12, 0, 0, 0, time.Local)
	if x := s.status(jan, "NO1", false, 0, 50); !naer(x.KrNorgeKwh, 0.5625) {
		t.Errorf("Norgespris 2027 med mva.: %v", x.KrNorgeKwh)
	}
	if x := s.status(jan, "NO4", false, 0, 50); !naer(x.KrNorgeKwh, 0.45) {
		t.Errorf("Norgespris 2027 i nord: %v", x.KrNorgeKwh)
	}
}

func TestSnittene(t *testing.T) {
	l := nyttLager(t.TempDir())
	na := time.Now().Unix()
	l.leggTilMinutt(Minutt{T: na - 3*86400, O: 30, A: 20, L: 2})
	l.leggTilMinutt(Minutt{T: na - 120, A: 40})
	s := l.snittene(na)
	if s.oppetid["d1"] != 100.0 || s.oppetid["d7"] != 75.0 || s.egen7["tap"] != 1 || s.fart7 != nil {
		t.Fatalf("%+v", s)
	}
	if l.snittene(na) != s {
		t.Error("samme minutt skal ikke regnes på nytt")
	}
	l.leggTilMinutt(Minutt{T: na - 60, A: 40, O: 60})
	if l.snittene(na).oppetid["d1"] != 50.0 {
		t.Error("nytt minutt skal med")
	}
}

func TestKabelhelse(t *testing.T) {
	x := &Innsikt{}
	na := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	for d := 9; d >= 0; d-- {
		x.kabelMaalt(1000, na.AddDate(0, 0, -d))
	}
	if n, _ := kabelDom(x.Kabel, na); n != "godt" || len(x.Kabel) != 10 {
		t.Errorf("jevn kabel ga %q og %d dager", n, len(x.Kabel))
	}
	for i := 0; i < 2; i++ {
		x.kabelMaalt(100, na)
		x.kabelMaalt(1000, na)
	}
	if n, _ := kabelDom(x.Kabel, na); n != "bad" || x.Kabel[9].Skift != 4 || x.Kabel[9].Min != 100 {
		t.Errorf("kabel som hopper ga %q, %+v", n, x.Kabel[9])
	}
	if n, _ := kabelDom([]KabelDag{{D: "2026-11-01", Min: 1000, Maks: 1000}, {D: "2026-12-20", Min: 100, Maks: 100}}, na); n != "middels" {
		t.Errorf("tregere kabel ga %q", n)
	}
}

func TestProgramvarevakt(t *testing.T) {
	bytte := int64(1_780_000_000)
	var mm []Minutt
	for i := int64(-7 * 1440); i < 7*1440; i++ {
		p := float32(30)
		if i >= 0 {
			p = 45
		}
		mm = append(mm, Minutt{T: bytte + i*60, A: p})
	}
	x := &Innsikt{}
	x.swMaalt("a", bytte-swVindu, func() []Hendelse { return nil })
	x.swMaalt("a", bytte-60, nil)
	x.swMaalt("b", bytte, nil)
	if len(x.Sw) != 2 || x.Sw[0].Fra != 0 || x.Sw[1].Fra != bytte {
		t.Fatalf("versjonene ble %+v", x.Sw)
	}
	swRegn(x.Sw, mm, nil, bytte+3600)
	if p := x.Sw[1]; p.Nivaa != "" || p.Ferdig {
		t.Errorf("etter en time skal den vente: %+v", p)
	}
	swRegn(x.Sw, mm, nil, bytte+swVindu)
	if p := x.Sw[1]; p.Nivaa != "verre" || !p.Ferdig || p.For.Ping != 30 || p.Etter.Ping != 45 {
		t.Errorf("høyere ping etter byttet ga %+v", p)
	}
	logg := []Hendelse{{T: 5, Tittel: "Ny programvare i antennen", Tekst: "Fra 2026.1.0 til 2026.2.0."}}
	if ss := swFraLogg(logg); len(ss) != 2 || ss[1].Sw != "2026.2.0" || ss[1].Fra != 5 {
		t.Errorf("fra loggen: %+v", ss)
	}
}

func TestStormlogg(t *testing.T) {
	na := time.Now().Unix()
	l := nyttLager(t.TempDir())
	for i := int64(1); i <= 300; i++ {
		l.min = append([]Minutt{{T: na - na%60 - i*60, A: 40}}, l.min...)
	}
	l.brudd = []Brudd{{S: na - 1800, D: 120, K: "ute"}, {S: na - 1500, D: 90, K: "lokal"}}
	x := &Innsikt{}
	f := Fare{Hendelse: "gale", Navn: "Kuling", Niva: 2, Start: na - 7200, Slutt: na + 3600}
	x.stormMaalt([]Fare{f, {Hendelse: "snow", Navn: "Snø", Niva: 2, Start: na + 3600, Slutt: na + 7200}}, na)
	f.Slutt, f.Niva, f.Uvaer = na+7200, 3, "Prøve"
	x.stormMaalt([]Fare{f}, na+600)
	if len(x.Storm) != 1 || x.Storm[0].Navn != "Prøve" || x.Storm[0].Niva != 3 || x.Storm[0].Slutt != na+7200 {
		t.Fatalf("stormen ble %+v", x.Storm)
	}
	stormRegn(x.Storm, l, na)
	if s := x.Storm[0]; s.Tall.Brudd != 1 || s.Tall.Ute != 120 || s.Tall.Ping != 40 || s.Ferdig {
		t.Errorf("tallene ble %+v", s.Tall)
	}
}

func TestSnoRegnskap(t *testing.T) {
	na := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	dager := []StromDag{
		{D: "2026-04-01", Wh: 5000, Sek: 3600, WhV: 5000, SekV: 3600}, // forrige vinter
		{D: "2026-12-01", Wh: 1200, Sek: 86400},                       // 50 W
		{D: "2026-12-02", Wh: 1600, Sek: 86400, WhV: 800, SekV: 28800},
	}
	r := snoRegnskap(dager, "NO1", 45, na)
	// Uten varme: 2000 Wh på 40 timer = 50 W. Med varme: 800 Wh på 8 timer, altså 400 Wh ekstra.
	if r.Timer != 8 || r.Dager != 1 || math.Abs(r.Kwh-0.4) > 1e-9 || math.Abs(r.KrN-0.4*0.95) > 1e-9 || r.KrS != 0 || len(r.Mnd) != 1 {
		t.Errorf("regnskapet ble %+v", r)
	}
}

func TestVarDetBareMeg(t *testing.T) {
	na := int64(1_780_000_000)
	l := nyttLager(t.TempDir())
	l.brudd = []Brudd{{S: na - 1300, D: 120, K: "ute"}}
	svar := &Andre{Brudd: 3, Av: 5, Hvor: "i fylket ditt"}
	if l.andreVedBrudd(svar, na-800) != nil {
		t.Error("svarte før de andre rakk å sende")
	}
	if l.andreVedBrudd(&Andre{Brudd: 1, Av: 2, Hvor: "i fylket ditt"}, na) != nil || l.andreVedBrudd(&Andre{Brudd: 1, Av: 5, Hvor: "<b>"}, na) != nil {
		t.Error("godtok et svar som ikke kan stemme")
	}
	if b := l.andreVedBrudd(svar, na); b == nil || b.Andre.Brudd != 3 {
		t.Fatal("bruddet fikk ikke svar")
	}
	if l.andreVedBrudd(svar, na) != nil {
		t.Error("samme brudd fikk svar to ganger")
	}
	if bb := l.alleBrudd(0); bb[0].Andre == nil {
		t.Error("svaret ble ikke tatt vare på")
	}
}

func TestFartNokMaalt(t *testing.T) {
	if nokMaalt(avvist(429), 1) || !nokMaalt(avvist(429), 5) || !nokMaalt(os.ErrClosed, 1) {
		t.Error("feil vurdering av en test som ble stoppet")
	}
}
