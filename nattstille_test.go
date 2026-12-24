package main

import (
	"testing"
	"time"
)

func TestStilleOmNatta(t *testing.T) {
	kl := func(h, m int) time.Time { return time.Date(2026, 12, 24, h, m, 0, 0, time.Local) }
	for _, p := range []struct {
		typ string
		na  time.Time
		vil bool
	}{{"brudd", kl(22, 59), false}, {"brudd", kl(23, 0), true}, {"tap", kl(3, 0), true}, {"tap", kl(6, 59), true},
		{"morgen", kl(7, 0), false}, {"storm", kl(3, 0), false}, {"storm_naa", kl(23, 30), false}} {
		if f := nattStille(p.typ, p.na); f != p.vil {
			t.Errorf("%s kl. %s: %v", p.typ, p.na.Format("15:04"), f)
		}
	}
	// Det som dempes, loggføres likevel, og kan vises når natta er over.
	v := &Varsler{sist: map[string]int64{}}
	na := kl(6, 0).Unix()
	if v.leggTil(Varsel{Type: "tap", Tittel: "x", demp: true}, true, na) || len(v.logg) != 1 || v.logg[0].Vist {
		t.Errorf("skal loggføres uten å vises: %+v", v.logg)
	}
	if !v.leggTil(Varsel{Type: "tap", Tittel: "x"}, true, na+2*3600) {
		t.Error("skal vises om morgenen når det fortsatt gjelder")
	}
}

func TestBorteFraStarlink(t *testing.T) {
	mm := []Minutt{{T: 0}, {T: 60, AL: true}, {T: 120, AL: true}, {T: 180}, {T: 6000, AL: true}}
	if x := borteFraStarlink(mm); x["min"] != 3 || x["ganger"] != 2 {
		t.Errorf("%v", x)
	}
	if x := borteFraStarlink(mm[:1]); x["min"] != 0 || x["ganger"] != 0 {
		t.Errorf("%v", x)
	}
}
