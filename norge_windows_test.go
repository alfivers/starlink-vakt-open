//go:build windows

package main

import "testing"

func TestIkonPunkt(t *testing.T) {
	if !iSatellitt(15.5, 15.5) {
		t.Fatal("midten av ikonet skal være satellittens kropp")
	}
	if iSatellitt(15.5, 4) || iSatellitt(4, 15.5) {
		t.Fatal("rett opp og rett til venstre skal være fri for satellitt")
	}
	if !iSatellitt(21.5, 9.5) || !iSatellitt(9.5, 21.5) {
		t.Fatal("panelene skal ligge på skrå gjennom midten")
	}
	if _, _, _, inne := ikonPunkt(0.5, 0.5, 1, 2, 3, false); inne {
		t.Fatal("hjørnet skal være gjennomsiktig")
	}
	if r, g, b, inne := ikonPunkt(15.5, 4, 46, 204, 113, false); !inne || r != 46 || g != 204 || b != 113 {
		t.Fatalf("statusfargen skal synes rundt satellitten: %d %d %d %v", r, g, b, inne)
	}
	if r, _, _, _ := ikonPunkt(15.5, 15.5, 46, 204, 113, false); r != 255 {
		t.Fatal("satellitten skal være hvit")
	}
	if r, _, _, inne := ikonPunkt(15.5, 1, 46, 204, 113, false); !inne || r != 14 {
		t.Fatal("ytterst skal det være mørk kant")
	}
}
