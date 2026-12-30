package main

// 0.9.11: tre hastighetstester i døgnet, én om natta, én på dagen og én om kvelden. Før gikk de på tre faste klokkeslett,
// og en PC som var av akkurat da, fikk ingen test. Nå tas testen igjen så lenge tidsrommet varer, men aldri med en gang
// maskinen har startet eller våknet: da er nettet og maskinen opptatt med sitt, og tallet blir for lavt.

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sync/atomic"
	"time"
)

const (
	fartRo         = 10 * time.Minute // ro etter oppstart og dvale før en planlagt test
	fartVentMaksPC = 6 * time.Hour    // så lenge ventes det på at maskinen får strøm. Trafikk på linja: se fartVentMaks
)

// fra og til er timer. Testen går tidligst kl. tidligst, spredt utover så mange timer som spredt sier.
var fartVinduer = [3]struct{ fra, til, tidligst, spredt int }{{0, 7, 2, 4}, {7, 17, 8, 8}, {17, 24, 18, 5}}

// oppeSiden er når programmet startet eller maskinen sist våknet (unix).
var oppeSiden atomic.Int64

// fartRoIgjen er hvor lenge det er igjen av roen.
func fartRoIgjen(na time.Time) time.Duration {
	s := oppeSiden.Load()
	if s == 0 || s > na.Unix() { // klokka er stilt tilbake
		return 0
	}
	return max(0, time.Unix(s, 0).Add(fartRo).Sub(na.Round(0)))
}

// nesteVindu gir når neste test skal gå. siste er når den forrige gikk eller sist ble forsøkt, og oppe er når maskinen
// startet eller våknet. Klokkeslettet er nytt for hver dag, så testene dekker hele døgnet over tid.
func nesteVindu(na, siste, oppe time.Time, id string) time.Time {
	na = na.Round(0)
	for dag := 0; dag < 3; dag++ {
		for i, v := range fartVinduer {
			kl := func(t int) time.Time {
				return time.Date(na.Year(), na.Month(), na.Day()+dag, t, 0, 0, 0, na.Location())
			}
			start, slutt := kl(v.fra), kl(v.til)
			if !slutt.After(na) || !siste.Before(start) && siste.Before(slutt) {
				continue
			}
			h := sha256.Sum256([]byte("vindu|" + id + "|" + start.Format("2006-01-02") + fmt.Sprint(i)))
			t := kl(v.tidligst).Add(time.Duration(binary.BigEndian.Uint32(h[:4])%uint32(v.spredt*3600)) * time.Second)
			if oppe.After(start) { // maskinen var av da tidsrommet begynte, og kan bli slått av igjen: ikke vent for lenge
				if snart := oppe.Add(fartRo); snart.Before(t) {
					t = snart
				}
			}
			if t.Before(na) {
				t = na
			}
			if t.Before(slutt) {
				return t
			}
		}
	}
	return na.Add(time.Hour)
}

// fartUvanlig er sann når farten er under halvparten av det vanlige på samme slags kobling. Da tas én test til før tallet
// blir stående alene. Under fem tester vet vi ikke hva som er vanlig.
func fartUvanlig(f Fart, alle []Fart) bool {
	var ned []float64
	for _, x := range alle {
		if !x.AL && !x.UB && x.T < f.T && x.T >= f.T-30*86400 && (x.KO == "" || f.KO == "" || x.KO == f.KO) {
			ned = append(ned, float64(x.Ned))
		}
	}
	return !f.AL && len(ned) >= 5 && float64(f.Ned) < median(ned)/2
}

// merkFart skriver på testen om maskinen gikk på kabel eller Wi-Fi. Det blir på maskinen, se fartTilSending.
func (a *App) merkFart(f *Fart) {
	a.mu.Lock()
	valg := a.cfg.Tilkobling
	a.mu.Unlock()
	if valg == "kabel" || valg == "" && gaarPaaKabel() {
		f.KO = "kabel"
		return
	}
	a.lokal.mu.Lock()
	defer a.lokal.mu.Unlock()
	if w := a.lokal.wifi; w != nil && !w.Ukjent {
		f.KO, f.WS, f.WF, f.WB = "wifi", w.Signal, w.Fart, w.Baand
	}
}

// fartTilSending er testen slik den sendes: uten koblingen på maskinen og uten våre egne merker.
func fartTilSending(f Fart) Fart {
	f.KO, f.WS, f.WF, f.WB, f.UB = "", 0, 0, "", false
	f.SB, f.LF, f.LH, f.RF, f.LT, f.KS = 0, 0, false, 0, 0, false
	return f
}
