package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDishSekunderOgPlassering(t *testing.T) {
	// Ringbuffer med fire plasser. Telleren er 6, så det siste sekundet ligger på plass (6-1) % 4 = 1.
	b := pbBlokk(2006, pbTall(1, 6),
		pbPakket(1001, 0, 0, 0.5, 1),
		pbPakket(1002, 30, 31, 32, 33),
		pbPakket(1003, 3e6, 4e6, 1e6, 2e6),
		pbPakket(1004, 3e5, 4e5, 1e5, 2e5),
		pbPakket(1010, 60, 61, 62, 63))
	d := tolkDishSekunder(b)
	if d.teller != 6 || len(d.ned) != 4 || len(d.watt) != 4 {
		t.Fatalf("tolket feil: %+v", d)
	}
	l := &Levende{}
	na := int64(1_800_000_000)
	l.fraHistorikk(na, d)
	p := l.siden(0, na)
	if len(p) != 4 {
		t.Fatalf("%d sekunder, ventet 4", len(p))
	}
	// Eldst først: plass 2, 3, 0, 1
	for i, ned := range []float64{1, 2, 3, 4} {
		if p[i][0] != float64(na-3+int64(i)) || p[i][1+levNed] != ned {
			t.Fatalf("sekund %d: %v", i, p[i])
		}
	}
	if p[1][1+levPop] != 0 || p[1][1+levPtap] != 100 || p[0][1+levPop] != 32 || p[0][1+levPtap] != 50 || p[3][1+levWatt] != 61 {
		t.Fatalf("ping, tap eller strøm er feil: %v", p)
	}
	if p[0][1+levA] != -1 {
		t.Fatal("det som ikke er målt, skal være -1")
	}
}

func TestDishSekunderTaalerSoppel(t *testing.T) {
	for _, b := range [][]byte{nil, {1, 2, 3}, pbBlokk(2006), pbBlokk(2006, pbTall(1, math.MaxUint64), pbPakket(1003, 1, 2))} {
		(&Levende{}).fraHistorikk(1_800_000_000, tolkDishSekunder(b))
	}
	l := &Levende{}
	l.fraHistorikk(1_800_000_000, dishSekunder{teller: 2, ned: []float32{-5, float32(math.NaN())}, watt: []float32{0, 5000}, tap: []float32{7, 7}, ping: []float32{-1, 1e9}})
	if p := l.siden(0, 1_800_000_000); len(p) != 0 {
		t.Fatalf("urimelige tall ble tatt med: %v", p)
	}
}

func TestLevendeRing(t *testing.T) {
	l := &Levende{}
	na := int64(1_800_000_000)
	l.legg(levA, na-levSek, 20) // samme plass som na
	l.legg(levA, na, 30)
	l.legg(levB, na-levSek, 99) // for sent: plassen er brukt av et nyere sekund
	l.legg(levB, na, float32(math.Inf(1)))
	p := l.siden(0, na)
	if len(p) != 1 || p[0][1+levA] != 30 || p[0][1+levB] != -1 {
		t.Fatalf("%v", p)
	}
	l.legg(levNed, na, 8)
	if ned, _ := l.byteSiden(na-1, na); ned != 1e6 {
		t.Fatalf("8 Mbit/s i ett sekund er 1 MB, fikk %v", ned)
	}
	if ned, _ := l.byteSiden(na, na); ned != 0 {
		t.Fatal("sekunder som alt er talt opp, skal ikke telles igjen")
	}
}

func TestLevendeStartesIkkeFraHjemmenettet(t *testing.T) {
	ctx, stopp := context.WithCancel(context.Background())
	stopp()
	a := &App{}
	a.cfg.Godtatt, a.cfg.VilkarNr = "2026-12-21", vilkarNr
	for0 := levende.til.Load()
	r := httptest.NewRequest("GET", "/api/levende", nil)
	r.RemoteAddr = "192.168.1.40:5000"
	w := httptest.NewRecorder()
	a.apiLevende(ctx)(w, r)
	if levende.til.Load() != for0 || levende.gaar.Load() {
		t.Fatal("en annen maskin på hjemmenettet skal ikke kunne starte den tette målingen")
	}
	var ut map[string]any
	if json.Unmarshal(w.Body.Bytes(), &ut) != nil || ut["na"] == nil {
		t.Fatal("ugyldig svar")
	}
	if _, har := ut["data"]; har {
		t.Fatal("forbruket skal bare vises på maskinen selv")
	}
}

func TestTellerFart(t *testing.T) {
	for _, x := range []struct {
		fra, til uint64
		sek      float64
		vil      float32
		ok       bool
	}{
		{1000, 1_001_000, 1, 8, true},
		{1000, 1_001_000, 2, 4, true},
		{1<<32 - 500_000, 500_000, 1, 8, true}, // telleren på 32 bit har gått rundt
		{1 << 40, 5, 1, 0, false},              // telleren er nullstilt
		{5_000_000, 10, 1, 0, false},           // nullstilt: ville gitt 4 GB på ett sekund
	} {
		if v, ok := tellerFart(x.fra, x.til, x.sek); ok != x.ok || math.Abs(float64(v-x.vil)) > 0.01 {
			t.Errorf("%d → %d: %v %v", x.fra, x.til, v, ok)
		}
	}
}

func TestFartGjennomAntennen(t *testing.T) {
	f := &Forbruk{}
	na := time.Date(2026, 12, 21, 12, 30, 0, 0, time.Local)
	// 8, 16 og 24 Mbit/s ned og en tidel opp, ett sekund hver
	f.leggTil(na.Unix(), 3, []float32{8e6, 16e6, 24e6}, []float32{8e5, 16e5, 24e5})
	x := f.fart(na)
	if len(x) != 4 || x[0].Navn != "I dag" || x[0].SnittNed != 16 || x[0].ToppNed != 24 || x[0].SnittOpp != 1.6 || x[0].ToppOpp != 2.4 {
		t.Fatalf("%+v", x)
	}
	// Tall fra før 0.8.3 har ikke sekunder, og skal ikke trekke snittet opp eller ned
	f.Timer = append([]ForbrukTid{{T: na.Unix() - 7200, Ned: 5e9, Opp: 1e9}}, f.Timer...)
	if y := f.fart(na); y[1].SnittNed != 16 {
		t.Fatalf("gamle tall ble regnet med: %+v", y)
	}
	gammel := ForbrukTid{Ned: 5e9}
	if gammel.legg(1e6, 0); gammel.S != 0 {
		t.Fatal("en time som startet før 0.8.3, kan ikke gi en fart")
	}
	if t0, _ := f.travlest(); t0 != -1 {
		t.Fatal("travleste time skal vente til det er målt nok")
	}
	f.Timer = nil
	for d := 0; d < 4; d++ {
		for _, h := range []int{8, 20} {
			f.Timer = append(f.Timer, ForbrukTid{T: na.AddDate(0, 0, -d).Add(time.Duration(h-12) * time.Hour).Unix(), Ned: float64(h) * 1e8, S: 3600})
		}
	}
	if t0, v := f.travlest(); t0 != 20 || v < 4 {
		t.Fatalf("travlest %d %v", t0, v)
	}
}
