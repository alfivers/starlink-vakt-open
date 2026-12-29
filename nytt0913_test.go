package main

import (
	"os"
	"strings"
	"testing"
)

func TestToOppe(t *testing.T) {
	const fra = int64(1798000020)
	var mm []Minutt
	for i := int64(0); i < 100; i++ {
		m := Minutt{T: fra + i*60}
		if i == 10 {
			m.O = 30 // vanlig brudd: begge er nede
		}
		if i >= 50 && i < 60 { // reservelinja tok over
			m.AL, m.SN = true, true
			if i == 50 {
				m.O = 6
			}
		}
		if i >= 70 && i < 80 { // VPN eller mobildeling: sier ingenting om Starlink
			m.AL = true
		}
		mm = append(mm, m)
	}
	bb := []Brudd{{S: fra + 600, D: 30}, {S: fra + 3000, D: 6, AL: true}}
	x := toOppe(mm, bb, fra, fra+6000)
	if x == nil {
		t.Fatal("ingen tall")
	}
	if x.NettUte != 36 || x.SLUte != 630 {
		t.Errorf("ute: nett %d (36), Starlink %d (630)", x.NettUte, x.SLUte)
	}
	if x.Nett != 99.4 || x.SL != 89.5 {
		t.Errorf("oppe: nett %v, Starlink %v", x.Nett, x.SL)
	}
	if len(x.NettL) != 2 || len(x.SLL) != 2 || x.SLL[1].D != 600 {
		t.Errorf("utfall: %v %v", x.NettL, x.SLL)
	}
	for i := range mm {
		mm[i].SN = false
	}
	if toOppe(mm, bb, fra, fra+6000) != nil {
		t.Error("to tall uten at reservelinja har tatt over for Starlink")
	}
}

func TestKostnader(t *testing.T) {
	bb := []Brudd{{S: 100, D: 40, K: "nett"}, {S: 200, D: 50, K: "nett"}, {S: 300, D: 60, K: "hindring"}, {S: 400, D: 500, K: "antenne", Plan: true}, {S: 500, D: 7}, {S: 999, D: 900, K: "nett"}}
	l := kostnader(bb, 100, 900)
	if len(l) != 4 || l[0] != (Kostnad{"plan", 500, 1}) || l[1] != (Kostnad{"nett", 90, 2}) || l[2].K != "hindring" || l[3].K != "ukjent" {
		t.Errorf("feil rekkefølge eller sum: %+v", l)
	}
	if kostnader(nil, 0, 1) == nil {
		t.Error("skal være en tom liste, ikke null")
	}
}

func TestForsteTiden(t *testing.T) {
	l := nyttLager(t.TempDir())
	if f := l.forsteTiden(1798000000); f == nil || f.Min != 0 {
		t.Fatalf("uten målinger: %+v", f)
	}
	l.min = []Minutt{{T: 1798000020}, {T: 1798000080}}
	if f := l.forsteTiden(1798000100); f == nil || f.Min != 2 || f.T != 1798000020 {
		t.Errorf("to minutter: %+v", f)
	}
	if l.forsteTiden(1798000020+8*86400) != nil {
		t.Error("vises fortsatt etter en uke")
	}
}

func TestNytt0913Skjermbilde(t *testing.T) {
	h, _ := os.ReadFile("web/index.html")
	for _, x := range []string{`href="nytt.css"`, `src="nytt0913.js"`, `id="lastkort"`, `id="mnd-kost"`} {
		if !strings.Contains(string(h), x) {
			t.Errorf("mangler %s", x)
		}
	}
	for _, f := range []string{"nytt.css", "nytt0913.js"} {
		if _, err := webFiler.Open("web/" + f); err != nil {
			t.Errorf("%s er ikke med i programmet", f)
		}
	}
}
