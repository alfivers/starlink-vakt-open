package main

import "testing"

func TestNettleserNavn(t *testing.T) {
	for inn, ut := range map[string]string{"MSEdgeHTM": "Edge", "ChromeHTML": "Chrome", "FirefoxURL-308046B0AF4A39CB": "Firefox", "": "ukjent", "NoeAnnet": "annen"} {
		if n := nettleserNavn(inn); n != ut {
			t.Errorf("%q ga %q, ventet %q", inn, n, ut)
		}
	}
}

func TestPrisNytt(t *testing.T) {
	if p, ok := tolkPrisNytt([]byte(`{"dato":"2026-12-20","tekst":" Ny pris "}`)); !ok || p.Tekst != "Ny pris" {
		t.Error("gyldig beskjed ble avvist")
	}
	for _, s := range []string{`{"dato":"i går","tekst":"x"}`, `{"dato":"2026-12-20","tekst":""}`, `<html>`} {
		if _, ok := tolkPrisNytt([]byte(s)); ok {
			t.Error("skulle vært avvist:", s)
		}
	}
}
