package main

import (
	"math"
	"testing"
	"time"
)

func naer(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestStromRegnestykket(t *testing.T) {
	s := &Strom{sone: "NO1"}
	start := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	timer := make([]float64, 24)
	for i := range timer {
		timer[i] = 1.0
	}
	timer[13] = 2.0
	s.Pris = stromPris{Dato: "2026-12-10", Omr: map[string][]float64{"NO1": timer}}
	s.leggTil(start.Unix(), 100, false) // første måling: vi vet ikke hvor lenge den gjelder
	for i := 1; i <= 8; i++ {           // to timer med 100 W, målt hvert kvarter
		s.leggTil(start.Add(time.Duration(i)*15*time.Minute).Unix(), 100, false)
	}
	if len(s.Dager) != 1 || !naer(s.Dager[0].Wh, 200) || s.Dager[0].Sek != 7200 {
		t.Fatalf("dagen: %+v", s.Dager)
	}
	// 12:15–12:45 til 1 kr, 13:00–13:45 til 2 kr og 14:00 til 1 kr: 75 + 100 + 25 Wh
	if !naer(s.Dager[0].Spot, 0.075+0.2+0.025) {
		t.Errorf("spot %v", s.Dager[0].Spot)
	}
	// Strømstøtte: 90 % av timeprisen over 77 øre, på 100 Wh til 1 kr og 100 Wh til 2 kr.
	if !naer(s.Dager[0].Stot, 0.1*0.9*(1-0.77)+0.1*0.9*(2-0.77)) {
		t.Errorf("støtte %v", s.Dager[0].Stot)
	}
	// Et langt opphold (maskinen sov) skal ikke telle som forbruk.
	s.leggTil(start.Add(10*time.Hour).Unix(), 100, false)
	if s.Dager[0].Sek != 7200+stromMaksGlippe {
		t.Errorf("oppholdet ble regnet med: %d s", s.Dager[0].Sek)
	}
	s.leggTil(start.Add(11*time.Hour).Unix(), 0, false) // antennen oppgir ikke forbruk
	if s.Dager[0].Sek != 7200+stromMaksGlippe {
		t.Error("0 W ble ført")
	}

	st := s.status(start.Add(12*time.Hour), "NO1", true, 45, 0)
	if st == nil || !naer(st.Watt, 100) || !naer(st.KwhMnd, 100*24*31/1000.0) {
		t.Fatalf("status: %+v", st)
	}
	if !naer(st.KrNorgeKwh, 0.95) || !naer(st.KrNorge, 74.4*0.95) {
		t.Errorf("Norgespris: %v kr/kWh, %v kr", st.KrNorgeKwh, st.KrNorge)
	}
	stott := s.Dager[0].Stot / (s.Dager[0].WhP / 1000) // støtte per kWh
	if st.SpotDag || !naer(st.KrSpotKwh, (st.SpotSnitt-stott)*1.25+0.45) || !naer(st.KrStotte, st.KwhMnd*stott*1.25) || st.KrSpot <= st.KrNorge {
		t.Errorf("spot: %+v", st)
	}
	// Nord-Norge: ingen mva., og Norgespris 40 øre.
	nord := s.status(start.Add(12*time.Hour), "NO4", false, 30, 0)
	if !naer(nord.KrNorgeKwh, 0.70) || nord.SpotSnitt != 0 && !naer(nord.KrSpotKwh, nord.SpotSnitt-stott+0.30) {
		t.Errorf("NO4: %+v", nord)
	}
	// Ny måned uten målinger: bruk det antennen trekker nå. Uten det: ingenting å vise.
	jan := time.Date(2027, 1, 1, 9, 0, 0, 0, time.Local)
	if x := s.status(jan, "NO1", true, 45, 50); x == nil || !naer(x.Watt, 50) || x.KwhHittil != 0 {
		t.Errorf("ny måned: %+v", x)
	}
	if s.status(jan, "NO1", true, 45, 0) != nil {
		t.Error("uten forbruk skal kortet være skjult")
	}
}

func TestStromPrisOgSone(t *testing.T) {
	for nr, vil := range map[string]string{"0150": "NO1", "2315": "NO1", "4010": "NO2", "5003": "NO5", "6002": "NO3", "7010": "NO3", "9008": "NO4", "8006": "NO4", "": "", "12": ""} {
		if fikk := stromSone(nr); fikk != vil {
			t.Errorf("%q: fikk %q, ventet %q", nr, fikk, vil)
		}
	}
	bra := `{"ok":true,"dato":"2026-12-19","omr":{"NO1":{"snitt":1.6,"timer":[1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1]},"NO9":{"timer":[1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1]},"NO2":{"timer":[1,2]},"NO3":{"timer":[1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,9999]}}}`
	p, ok := tolkStromPris([]byte(bra))
	if !ok || p.Dato != "2026-12-19" || len(p.Omr) != 1 || len(p.Omr["NO1"]) != 24 {
		t.Errorf("priser: %+v ok %v", p, ok)
	}
	for _, daarlig := range []string{"tull", `{"ok":false}`, `{"ok":true,"dato":"i dag","omr":{}}`, `{"ok":true,"dato":"2026-12-19","omr":{}}`} {
		if _, ok := tolkStromPris([]byte(daarlig)); ok {
			t.Errorf("godtok %s", daarlig)
		}
	}
}
