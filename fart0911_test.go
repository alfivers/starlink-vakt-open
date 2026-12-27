package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestJevnFart(t *testing.T) {
	for _, x := range []struct {
		navn string
		v    []float64
		vil  bool
	}{
		{"for få målinger", []float64{60, 60, 60, 60}, false},
		{"jevn fiber", []float64{58, 60, 59, 61, 60}, true},
		{"ujevn Starlink", []float64{25, 31, 22, 28, 34}, false},
		{"farten stiger ennå", []float64{40, 45, 50, 55, 60}, false},
		{"bare de siste teller", []float64{10, 30, 60, 59, 60, 61, 60}, true},
		{"et hull i målingen", []float64{60, 60, 0, 60, 60}, false},
		{"ingenting kommer", []float64{0, 0, 0, 0, 0}, false},
	} {
		if jevnFart(x.v) != x.vil {
			t.Errorf("%s: ville ha %v", x.navn, x.vil)
		}
	}
}

func TestFartStengt(t *testing.T) {
	var s stengt
	na := time.Unix(1_800_000_000, 0)
	if s.sett("", na); s.igjen(na) != 0 {
		t.Error("uten ventetid er det ikke stengt")
	}
	if s.sett("3414", na); s.igjen(na) != 3414*time.Second || s.igjen(na.Add(time.Hour)) != 0 {
		t.Error("ventetiden fra Cloudflare skal følges, og ta slutt")
	}
	if s.sett("999999", na); s.igjen(na) != 2*time.Hour {
		t.Error("aldri mer enn to timer")
	}
	defer fartStengt.til.Store(0)
	fartStengt.sett("600", time.Now())
	var v fartVisning
	v.ferdig(fmt.Errorf("%w etter 2 s", avvist(429)))
	if x := v.les(); !strings.Contains(x.Feil, "etter kl. ") {
		t.Errorf("klokkeslettet mangler: %q", x.Feil)
	}
}
