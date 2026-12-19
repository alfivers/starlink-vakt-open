package main

import (
	"testing"
	"time"
)

func TestSnoDager(t *testing.T) {
	naa := time.Date(2026, 12, 19, 12, 0, 0, 0, time.Local)
	temp, ned := -3.0, 2.0
	ut := snoDager([]StromDag{{D: "2026-12-18", Wh: 1200, Sek: 72000}, {D: "2026-12-19", Wh: 1000, Sek: 36000, WhV: 600, SekV: 14400}},
		[]Vaer{{T: naa.Unix(), Temp: &temp, Nedbor: &ned}}, naa, 3)
	s := ut[2]
	// Vanlig forbruk: 1600 Wh over 26 timer. Fire timer varme brukte 600 Wh, altså ca. 0,35 kWh ekstra.
	if len(ut) != 3 || s.VarmeT != 4 || s.Ekstra != 0.35 || s.Sno != 2 || s.Temp == nil || *s.Temp != -3 {
		t.Fatalf("%+v", s)
	}
}

func TestRegioner(t *testing.T) {
	sett := map[string]bool{}
	for _, r := range regioner {
		if sett[r.ID] || r.Navn == "" {
			t.Fatal("dobbel eller tom region", r.ID)
		}
		sett[r.ID] = true
	}
	if _, ok := finnRegion("eu-north-1"); !ok {
		t.Fatal("fant ikke Stockholm")
	}
	if _, ok := finnRegion("eu-north-1.evil.example"); ok {
		t.Fatal("ukjent kode ble godtatt")
	}
}
