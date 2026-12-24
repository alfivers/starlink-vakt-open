package main

import "testing"

func TestRegnKoble(t *testing.T) {
	k := regnKoble([]float64{2, 4, 0, 3}, []float64{30, 40, 0, 35})
	if k.Ruter != 3 || k.Nett != 35 || k.Jit != 7.5 || k.Tap != 25 {
		t.Fatalf("%+v", k)
	}
	if k := regnKoble(nil, nil); k != (KobleMaaling{}) {
		t.Fatalf("tom test: %+v", k)
	}
}

func TestOverTak(t *testing.T) {
	ff := []Fart{{MB: 2000}, {MB: 2000}}
	if overTak(0, ff, 0) || overTak(10, ff, 0) || !overTak(5, ff, 0) || overTak(5, nil, 0) || !overTak(10, ff, 9000) || !overTak(5, nil, 6000) {
		t.Fatal("taket regnes feil")
	}
}
