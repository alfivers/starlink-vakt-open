package main

import "testing"

func TestMaskinTakFra(t *testing.T) {
	for navn, vil := range map[string]int{
		"Raspberry Pi 3 Model B Rev 1.2":      94,
		"Raspberry Pi 3 Model B Plus Rev 1.3": 300,
		"Raspberry Pi 2 Model B Rev 1.1":      94,
		"Raspberry Pi Model B Rev 2":          94,
		"Raspberry Pi 4 Model B Rev 1.4":      0,
		"Raspberry Pi 5 Model B Rev 1.0":      0,
		"":                                    0,
		"Intel NUC":                           0,
	} {
		if fikk := maskinTakFra(navn); fikk != vil {
			t.Errorf("%q: fikk %d, ville ha %d", navn, fikk, vil)
		}
	}
}

func TestFartKabelMistenkt(t *testing.T) {
	for _, x := range []struct {
		f   Fart
		vil bool
		om  string
	}{
		{Fart{Ned: 7.5, Opp: 64, Ping: 21, PNed: 25.5}, true, "treg ned, rask opp, pingen steg ikke"},
		{Fart{Ned: 2.1, Opp: 51, Ping: 28, PNed: 29}, true, "det samme, enda tregere"},
		{Fart{Ned: 7.5, Opp: 64, Ping: 21, PNed: 80}, false, "pingen steg: linja var full"},
		{Fart{Ned: 105, Opp: 34, Ping: 30, PNed: 33}, false, "vanlig Starlink"},
		{Fart{Ned: 3, Opp: 5, Ping: 30, PNed: 31}, false, "treg begge veier: det er linja"},
		{Fart{Ned: 7.5, Opp: 64, Ping: 21, PNed: 25, AL: true}, false, "en annen linje enn Starlink"},
		{Fart{Ned: 7.5, Opp: 64, Ping: 21}, true, "ingen ping under last"},
	} {
		if fikk := fartKabelMistenkt(x.f); fikk != x.vil {
			t.Errorf("%s: fikk %v", x.om, fikk)
		}
	}
}

func TestMerkKobling(t *testing.T) {
	f := Fart{Ned: 7.5, Opp: 64, Ping: 21, PNed: 25}
	merkKobling(&f, kobling{ok: true, fart: 100, feil: 10}, kobling{ok: true, fart: 100, halv: true, feil: 250}, 2)
	if f.SB != 2 || f.LF != 100 || !f.LH || f.RF != 240 || !f.KS {
		t.Errorf("fikk %+v", f)
	}
	g := Fart{Ned: 100, Opp: 30}
	merkKobling(&g, kobling{}, kobling{}, 0)
	if g.LF != 0 || g.RF != 0 || g.KS || g.SB != 0 {
		t.Errorf("uten kabelkort: fikk %+v", g)
	}
	if s := fartTilSending(f); s.SB != 0 || s.LF != 0 || s.LH || s.RF != 0 || s.LT != 0 || s.KS {
		t.Errorf("det som sendes, har med koblingen: %+v", s)
	}
}
