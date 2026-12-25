package main

import "testing"

// Antennens egne oppdateringer sendes for seg (0.9.9), og bare den delen som ligger i timen.
func TestPlanlagteSekunderSendes(t *testing.T) {
	const time0 = int64(1_798_160_400)
	bb := []Brudd{
		{S: time0 - 30, D: 90, K: "antenne", Plan: true}, // 60 s i timen
		{S: time0 + 600, D: 40, K: "antenne"},            // vanlig brudd
		{S: time0 + 3590, D: 30, Plan: true},             // 10 s i timen
		{S: time0 + 7200, D: 50, Plan: true},             // en annen time
	}
	if s := planlagtSekunder(bb, time0); s != 70 {
		t.Fatalf("planlagt: %d, ville ha 70", s)
	}
	if _, _, oa, _, _ := aarsakSekunder(bb, time0); oa < 100 {
		t.Fatalf("oppdateringen skal fortsatt være med i «antennen selv»: %d", oa)
	}
	if s := planlagtSekunder(bb[1:2], time0); s != 0 {
		t.Fatalf("vanlig brudd telt som planlagt: %d", s)
	}
}
