package main

// 0.9.11: grensene for grønt, gult og rødt står bare ett sted, i web/grensetall.js. Oversikten laster fila, og programmet
// leser de samme tallene her. Før sto de i tre filer som måtte endres likt for hånd.

import (
	"bytes"
	"encoding/json"
	"log"
)

type grensePar [2]float64

var grenseTall struct {
	Nett                     map[string]nettGrenser
	Tap                      grensePar
	Hindring, Ruter, Oppetid grensePar
	Nok                      int
	Klar                     struct {
		Samtale struct{ Ping, Jitter, Tap, Opp grensePar }
		Spill   struct{ Ping, Jitter, Tap grensePar }
		Film    struct{ Ned, Tap grensePar }
	}
}

type nettGrenser struct{ Ping, Jitter, DNS grensePar }

// grenserFor gir grensene for nettypen. Tomt eller ukjent er Starlink, som i oversikten.
func grenserFor(nett string) nettGrenser {
	if g, ok := grenseTall.Nett[nett]; ok {
		return g
	}
	return grenseTall.Nett["sl"]
}

func init() {
	b, err := webFiler.ReadFile("web/grensetall.js")
	if err != nil {
		log.Fatal("grensetall.js mangler: ", err)
	}
	_, b, _ = bytes.Cut(b, []byte("vaktTall =")) // kommentaren over kan inneholde hva som helst
	b = bytes.TrimRight(b, "; \r\n")
	if err := json.Unmarshal(b, &grenseTall); err != nil {
		log.Fatal("grensetall.js: ", err)
	}
}
