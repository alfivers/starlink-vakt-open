package main

// Høy trafikk på linja (0.9.7): et varsel når det har gått minst 90 % av det abonnementet gir, ned gjennom antennen
// i to minutter. Bolig 100 og Bolig 200 har et fast tak. De andre abonnementene har ikke det, og da måles det mot
// farten linja selv har vist i fartstestene. Høyst ett varsel i timen. Alt regnes ut på maskinen.

import (
	"fmt"
	"math"
)

const (
	hoyBrukSek   = 120 // sekunder det måles over
	hoyBrukAndel = 0.9 // av det abonnementet gir
	hoyBrukMinst = 8   // avlesninger av antennen som må til
)

// nedSnitt er snittet av farten ned gjennom antennen de siste sekundene, i Mbit/s, og hvor mange avlesninger det bygger på.
func (l *Levende) nedSnitt(na, sek int64) (snitt float64, n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var sum float64
	for _, p := range l.p {
		if p.t > na-sek && p.t <= na && p.v[levNed] >= 0 {
			sum += float64(p.v[levNed])
			n++
		}
	}
	if n == 0 {
		return 0, 0
	}
	return sum / float64(n), n
}

// abonnementFart er farten ned som trafikken måles mot, i Mbit/s. fast forteller om tallet er taket i abonnementet.
// 0 betyr at vi ikke vet nok til å si noe.
func abonnementFart(plan string, testet float64, tester int) (tak float64, fast bool) {
	switch plan {
	case "100":
		return 100, true
	case "200":
		return 200, true
	}
	if tester >= 3 && testet > 0 {
		return testet, false
	}
	return 0, false
}

// hoyBrukVarsel gir varselet når snittet er minst 90 % av taket.
func hoyBrukVarsel(snitt float64, n int, tak float64, fast bool) *Varsel {
	if tak <= 0 || n < hoyBrukMinst || snitt < hoyBrukAndel*tak {
		return nil
	}
	mot := fmt.Sprintf("de %.0f Mbit/s abonnementet gir", tak)
	if !fast {
		mot = fmt.Sprintf("de %.0f Mbit/s linja har vist i hastighetstestene", tak)
	}
	return &Varsel{Type: "hoy_bruk", Tittel: "Høy trafikk på linja", Kort: "forbrukkort",
		Tekst: fmt.Sprintf("Det har gått %.0f Mbit/s ned gjennom antennen de siste to minuttene. Det er %.0f %% av %s. Andre på nettet kan merke at det går tregere.", snitt, math.Min(snitt/tak*100, 999), mot)}
}
