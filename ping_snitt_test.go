package main

import "testing"

func TestPingSnitt(t *testing.T) {
	ut := pingSnitt([]Minutt{{A: 30, B: 40}, {A: 0, B: 20}, {A: 34}})
	if ut["a"] != 32 || ut["b"] != 30 {
		t.Fatalf("feil snitt: %v", ut)
	}
	if _, finnes := ut["v"]; finnes {
		t.Fatal("mål uten svar skal utelates")
	}
}
