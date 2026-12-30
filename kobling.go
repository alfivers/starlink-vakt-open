package main

import "strings"

// Linjevakt 0.9.15: hva selve maskinen og kabelen gjør under en hastighetstest. Alt blir på maskinen.

// kobling er nettverkskortet trafikken går ut på, når det er et kabelkort.
type kobling struct {
	ok   bool
	fart int    // Mbit/s kortet er koblet med
	halv bool   // halv dupleks: kortet og ruteren er ikke blitt enige, og nedlastingen blir treg
	feil uint64 // feil på vei inn, telt siden maskinen startet
}

// maskinTakFra gir det meste en eldre Raspberry Pi kan måle, ut fra navnet på modellen. 0 = ingen kjent grense.
// Pi 1, 2 og 3 har et kort på 100 Mbit/s. 3 B+ har gigabitkort, men det sitter på USB 2.0 og gir rundt 300.
func maskinTakFra(modell string) int {
	m := strings.ToLower(modell)
	if !strings.Contains(m, "raspberry pi") {
		return 0
	}
	switch {
	case strings.Contains(m, "pi 3 model b plus"), strings.Contains(m, "pi 3 model a plus"):
		return 300
	case strings.Contains(m, "pi 3"), strings.Contains(m, "pi 2"), strings.Contains(m, "pi model"):
		return 94
	}
	return 0
}

// fartKabelMistenkt: nedlastingen er under halvparten av opplastingen, og pingen steg ikke mens den gikk.
// En full linje gir høyere ping. Her var ikke linja full, så noe holdt igjen før den: kabelen, porten eller maskinen.
func fartKabelMistenkt(f Fart) bool {
	return !f.AL && f.Opp >= 10 && f.Ned < f.Opp/2 && (f.PNed == 0 || f.PNed-f.Ping < 15)
}

// merkKobling skriver på testen det kabelkortet viste før og etter.
func merkKobling(f *Fart, foer, etter kobling, strommerUte int) {
	f.SB = strommerUte
	f.LT = maskinTak()
	if etter.ok {
		f.LF, f.LH = etter.fart, etter.halv
		if foer.ok && etter.feil > foer.feil {
			f.RF = int(min(etter.feil-foer.feil, 1_000_000))
		}
	}
	f.KS = fartKabelMistenkt(*f)
}
