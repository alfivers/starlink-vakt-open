package main

import "testing"

func TestPlanlagtBrudd(t *testing.T) {
	sw := []int64{10_000}
	for _, x := range []struct {
		b   Brudd
		vil bool
	}{
		{Brudd{S: 9_700, D: 280}, true},              // antennen meldte ny programvare 20 s etter bruddet
		{Brudd{S: 9_000, D: 200}, true},              // og inntil et kvarter etter
		{Brudd{S: 5_000, D: 200}, false},             // lenge før byttet
		{Brudd{S: 10_500, D: 60}, false},             // etter byttet
		{Brudd{S: 9_700, D: 280, K: "lokal"}, false}, // hjemmenettet var nede: ikke antennen
		{Brudd{S: 8_000, D: 2_400}, false},           // over en halv time er ikke en oppdatering
	} {
		if fikk := planlagtBrudd(x.b, sw); fikk != x.vil {
			t.Errorf("%+v: fikk %v, ville ha %v", x.b, fikk, x.vil)
		}
	}
	if planlagtBrudd(Brudd{S: 9_700, D: 280}, nil) {
		t.Error("uten kjente bytter skal ingenting være planlagt")
	}
	tall := bruddTall([]Brudd{{S: 100, D: 50}, {S: 300, D: 200, Plan: true}}, 0, 1000)
	if tall.Antall != 1 || tall.Ute != 50 || tall.Planlagt != 1 || len(tall.Naar) != 2 || tall.Siste != 100 {
		t.Errorf("planlagte brudd skal vises, men ikke telles: %+v", tall)
	}
}
