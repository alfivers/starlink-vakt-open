package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistorikk(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "maal"), 0o700); err != nil {
		t.Fatal(err)
	}
	glemHistorikk()
	naa := time.Date(2026, 12, 20, 12, 0, 30, 0, time.Local)
	l := &Lager{dir: dir, vaer: map[int64]Vaer{}}
	// En dag for 100 dager siden (bare i fil) og ti minutter akkurat nå (i minnet).
	gammel := naa.AddDate(0, 0, -100)
	leggTilLinje(l.dagFil(gammel), Minutt{T: gammel.Unix(), A: 50, B: 50, N: 12})
	for i := 10; i >= 1; i-- {
		m := Minutt{T: naa.Unix() - 30 - int64(i*60), A: 30, B: 34, Mi: 25, X: 60, J: 4, N: 12}
		if i == 5 {
			m.O = 30
		}
		leggTilLinje(l.dagFil(time.Unix(m.T, 0)), m)
		l.min = append(l.min, m)
	}
	l.brudd = []Brudd{{S: naa.Unix() - 300, D: 30, K: "hindring"}}

	h := l.historikk("1t", 0, naa)
	if h.Sum.Min != 10 || h.Sum.Ping != 32 || h.Sum.Brudd != 1 || h.Sum.Ute != 30 || h.Sum.Lav != 25 || h.Sum.Hoy != 60 {
		t.Fatalf("siste time: %+v", h.Sum)
	}
	if len(h.Punkter) != 60 || h.Sum.Oppe != 95 || h.Aarsaker["hindring"] != 1 {
		t.Fatalf("punkter %d, oppetid %v, årsaker %v", len(h.Punkter), h.Sum.Oppe, h.Aarsaker)
	}
	aar := l.historikk("1aa", 0, naa)
	if aar.Sum.Min != 11 || len(aar.Dager) != 2 || len(aar.Punkter) < 365 || len(aar.Punkter) > 366 {
		t.Fatalf("siste år: %d minutter, %d dager, %d punkter", aar.Sum.Min, len(aar.Dager), len(aar.Punkter))
	}
	// Måneden før ligger utenfor minnet og må leses fra fil.
	for _, d := range []int{-45, -5} {
		x := naa.AddDate(0, 0, d)
		leggTilLinje(l.dagFil(x), Minutt{T: x.Unix(), A: 40, B: 40, N: 12})
	}
	if h := l.historikk("30d", 0, naa); h.For == nil || h.For.Min != 1 {
		t.Fatalf("sammenligning med måneden før: %+v", h.For)
	}
	if h := l.historikk("24t", 1, naa); h.Sum.Min != 0 || h.Sum.Brudd != 0 {
		t.Fatalf("forrige døgn skal være tomt: %+v", h.Sum)
	}
}
