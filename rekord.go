package main

// Ny beste måling (0.9.7): et hyggelig varsel når en fartstest slår alle de tidligere på linja di. Tester over en
// reservelinje eller VPN er ikke med. Alt regnes ut på maskinen.

import (
	"fmt"
	"math"
	"time"
)

const (
	rekordTester = 5    // så mange tidligere tester må finnes, ellers blir de første testene rekorder på rad
	rekordMargin = 0.02 // og så mye bedre må den være
)

// rekordVarsel gir varselet når f er raskere ned enn alle de tidligere testene, ellers nil.
func rekordVarsel(f Fart, tidligere []Fart) *Varsel {
	if f.AL || !(f.Ned > 0) {
		return nil
	}
	n := 0
	var best Fart
	for _, x := range tidligere {
		if x.AL || x.Ned <= 0 || x.T >= f.T {
			continue
		}
		n++
		if x.Ned > best.Ned {
			best = x
		}
	}
	ny, gml := math.Round(float64(f.Ned)), math.Round(float64(best.Ned))
	if n < rekordTester || float64(f.Ned) < float64(best.Ned)*(1+rekordMargin) || ny <= gml {
		return nil
	}
	return &Varsel{Type: "rekord", Tittel: fmt.Sprintf("Ny rekord: %.0f Mbit/s ned", ny), Kort: "k-fart",
		Tekst: fmt.Sprintf("Det raskeste linja di har målt. Den forrige rekorden var %.0f Mbit/s, %s.", gml, dagMnd(time.Unix(best.T, 0)))}
}

// dagMnd skriver datoen som «12. desember».
func dagMnd(t time.Time) string { return fmt.Sprintf("%d. %s", t.Day(), maanednvn[t.Month()-1]) }
