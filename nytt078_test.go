package main

import (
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
	for _, h := range s.steg(tilstand{Nettet: "ja", Pause: true}, 1010) {
		if h.Gruppe == "brudd" {
			t.Fatalf("vi vet ikke om linja er tilbake: %+v", h)
		}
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
