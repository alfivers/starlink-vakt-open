package main

import (
	"strings"
	"time"
)

// Stille om natta (0.9.7): brukeren kan velge at ingenting spretter opp mellom kl. 23 og 07. Hendelsene loggføres som
// ellers, og morgenoppsummeringen sier hva som skjedde. Farevarsler om været slipper alltid gjennom.
const nattFra, nattTil = 23, 7

func nattStille(typ string, na time.Time) bool {
	if strings.HasPrefix(typ, "storm") {
		return false
	}
	return na.Hour() >= nattFra || na.Hour() < nattTil
}

// borteFraStarlink teller hvor lenge, og hvor mange ganger, trafikken gikk en annen vei enn Starlink (reservelinje,
// mobildeling eller VPN). Er det mer enn ti minutter mellom to slike minutter, regnes det som en ny gang.
func borteFraStarlink(mm []Minutt) map[string]int {
	min, ganger, sist := 0, 0, int64(0)
	for _, m := range mm {
		if !m.AL {
			continue
		}
		if min == 0 || m.T-sist > 600 {
			ganger++
		}
		min, sist = min+1, m.T
	}
	return map[string]int{"min": min, "ganger": ganger}
}
