package main

import (
	"testing"
	"time"
)

func TestPaaminnelseOmOppdatering(t *testing.T) {
	dag := time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)
	siden := func(timer int) int64 { return dag.Add(-time.Duration(timer) * time.Hour).Unix() }
	for navn, x := range map[string]struct {
		v   OppdVarsel
		na  time.Time
		vil bool
	}{
		"ny versjon":            {OppdVarsel{}, dag, true},
		"nyere enn forrige":     {OppdVarsel{Nr: 32, Antall: 5, Sist: siden(1)}, dag, true},
		"samme dag":             {OppdVarsel{Nr: 33, Antall: 1, Sist: siden(5)}, dag, false},
		"etter ett døgn":        {OppdVarsel{Nr: 33, Antall: 1, Sist: siden(25)}, dag, true},
		"andre gang, ett døgn":  {OppdVarsel{Nr: 33, Antall: 2, Sist: siden(25)}, dag, false},
		"andre gang, to døgn":   {OppdVarsel{Nr: 33, Antall: 2, Sist: siden(49)}, dag, true},
		"mange ganger, to døgn": {OppdVarsel{Nr: 33, Antall: 9, Sist: siden(49)}, dag, false},
		"mange ganger, tre":     {OppdVarsel{Nr: 33, Antall: 9, Sist: siden(73)}, dag, true},
		"midt på natta":         {OppdVarsel{Nr: 33, Antall: 1, Sist: siden(99)}, dag.Add(-9 * time.Hour), false},
	} {
		if fikk := skalPaaminne(x.v, 33, x.na); fikk != x.vil {
			t.Errorf("%s: fikk %v", navn, fikk)
		}
	}
}

func TestPaaminnelseHuskes(t *testing.T) {
	gml := varslene
	varslene = &Varsler{ko: make(chan Varsel, 16), sist: map[string]int64{}}
	defer func() { varslene = gml }()
	a, err := nyApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := &manifest{Nr: 33, Versjon: "0.8.3"}
	a.paaminnOmOppdatering(m)
	if a.cfg.OppdVarsel.Antall != 0 {
		t.Error("varslet før vilkårene var godtatt")
	}
	a.cfg.Godtatt, a.cfg.VilkarNr = "2026-12-22", vilkarNr
	a.paaminnOmOppdatering(m)
	a.paaminnOmOppdatering(m)
	if v := a.cfg.OppdVarsel; v.Nr != 33 || v.Antall != 1 || v.Sist == 0 {
		t.Errorf("ble %+v", v)
	}
	if x, ok := varslene.neste(); !ok || x.Kort != "nyversjon" {
		t.Errorf("fikk ikke varselet: %+v", x)
	}
	if _, ok := varslene.neste(); ok {
		t.Error("samme påminnelse kom to ganger")
	}
}
