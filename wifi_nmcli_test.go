//go:build !windows

package main

import "testing"

func TestTolkNmcliWifi(t *testing.T) {
	w := tolkNmcliWifi(" :40:2412 MHz:130 Mbit/s\n*:72:5180 MHz:540 Mbit/s\n :55:5955 MHz:1200 Mbit/s\n")
	if w == nil || w.Signal != 72 || w.Baand != "5 GHz" || w.Fart != 540 {
		t.Fatalf("fikk %+v", w)
	}
	if w := tolkNmcliWifi("*:61:2437 MHz:72 Mbit/s"); w == nil || w.Baand != "2,4 GHz" {
		t.Fatalf("2,4 GHz: %+v", w)
	}
	for _, tom := range []string{"", " :40:2412 MHz:130 Mbit/s", "*:0:5180 MHz:0 Mbit/s", "Error: NetworkManager is not running.", "*:abc"} {
		if w := tolkNmcliWifi(tom); w != nil {
			t.Errorf("%q skal ikke gi noe, fikk %+v", tom, w)
		}
	}
}
