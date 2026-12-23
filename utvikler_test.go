package main

import (
	"strings"
	"testing"
)

func TestLogglinjerVaskes(t *testing.T) {
	for inn, forbudt := range map[string]string{
		`Ruteren på 192.168.1.1 svarer ikke`:                             "192.168",
		`Enhet aa:bb:cc:dd:ee:ff koblet til`:                             "aa:bb",
		`Skriver til C:\Users\Kari Nordmann\AppData\Local\Starlink-vakt`: "Kari",
		`Leser /home/ola/.local/share/starlink-vakt/data`:                "ola",
		`Adresse 2a01:799:1234:5600::1 fra antennen`:                     "2a01",
		`Koblet til «Familien Hansen 5G» med 78 %`:                       "Hansen",
		`ID 0123456789abcdef0123456789abcdef sendt`:                      "0123456789abcdef",
		`Navn "Karis iPhone" funnet`:                                     "Karis",
	} {
		if ut := vaskLinje(inn); strings.Contains(ut, forbudt) {
			t.Errorf("%q ble til %q, og inneholder fortsatt %q", inn, ut, forbudt)
		}
	}
	if ut := vaskLinje("2026/12/23 10:15:00 Ny versjon finnes: 0.9.4"); !strings.Contains(ut, "0.9.4") || !strings.Contains(ut, "10:15:00") {
		t.Errorf("vanlige linjer skal stå som de er: %q", ut)
	}
	if ut := vaskLinje(strings.Repeat("x", 500)); len([]rune(ut)) > 161 {
		t.Errorf("lange linjer kortes: %d tegn", len([]rune(ut)))
	}
}

// Et navn med mellomrom i hjemmemappen skal bort i sin helhet, ikke bare første ord.
func TestHjemmemappeMedMellomromVaskes(t *testing.T) {
	ut := vaskLinje(`open C:\Users\Ola Nordmann\AppData\Local\x.exe: ingen tilgang`)
	if strings.Contains(ut, "Nordmann") || strings.Contains(ut, "Ola") {
		t.Fatalf("navnet står igjen: %s", ut)
	}
}
