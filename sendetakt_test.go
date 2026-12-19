package main

import (
	"testing"
	"time"
)

func TestNesteSending(t *testing.T) {
	sek := 17 * time.Second
	na := time.Date(2026, 12, 19, 10, 3, 5, 0, time.UTC)
	// Ivrig: neste minutt, på enhetens faste sekund.
	if v := nesteSending(na, 7, sek, true); v != 72*time.Second {
		t.Errorf("ivrig: %v", v)
	}
	// For tett på: hopp til minuttet etter, så det aldri sendes to ganger på under et halvt minutt.
	if v := nesteSending(na.Add(50*time.Second), 7, sek, true); v != 82*time.Second {
		t.Errorf("ivrig, tett: %v", v)
	}
	// Rolig: neste gang minuttet ender på enhetens tall (7, 17, 27 ...).
	if v := nesteSending(na, 7, sek, false); v != 4*time.Minute+12*time.Second {
		t.Errorf("rolig: %v", v)
	}
	// Seks sendinger i timen, aldri oftere enn hvert tiende minutt, og alltid på samme minutt og sekund.
	tid, ant := na, 0
	for {
		v := nesteSending(tid, 7, sek, false)
		if ant > 0 && v != 10*time.Minute {
			t.Fatalf("sending %d kom etter %v", ant, v)
		}
		tid = tid.Add(v)
		if !tid.Before(na.Add(time.Hour)) {
			break
		}
		if tid.Minute()%10 != 7 || tid.Second() != 17 {
			t.Fatalf("sendte %v", tid)
		}
		ant++
	}
	if ant != 6 {
		t.Errorf("%d sendinger på en time", ant)
	}
	for m := 0; m < 10; m++ { // alle enheter får et minutt, uansett tall
		if v := nesteSending(na, m, sek, false); v <= 0 || v > 11*time.Minute {
			t.Errorf("minutt %d: %v", m, v)
		}
	}
}
