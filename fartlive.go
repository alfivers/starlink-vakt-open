package main

import (
	"errors"
	"math"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Fartstesten vist mens den går (0.9.1). Tallene ligger bare i minnet og er de samme bytene som testen selv teller.

type fartNaaTall struct {
	Kjorer bool    `json:"kjorer"`
	Fase   string  `json:"fase"`  // ned eller opp
	Naa    float64 `json:"naa"`   // Mbit/s det siste sekundet
	Andel  float64 `json:"andel"` // 0–1 av hele testen
	Ned    float64 `json:"ned"`   // resultatet når nedlastingen er ferdig
	Feil   string  `json:"feil"`
	Nr     int     `json:"nr"` // øker når en test er ferdig, også når den feilet
}

type fartVisning struct {
	mu sync.Mutex
	t  fartNaaTall
}

var fartLive fartVisning

func (v *fartVisning) les() fartNaaTall {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.t
}

func (v *fartVisning) start() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.t = fartNaaTall{Kjorer: true, Fase: "ned", Nr: v.t.Nr}
}

func (v *fartVisning) nedFerdig(mbit float64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.t.Ned, v.t.Naa, v.t.Fase = math.Round(mbit), 0, "opp"
}

func (v *fartVisning) ferdig(err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.t.Kjorer, v.t.Naa = false, 0
	v.t.Nr++
	if err == nil {
		return
	}
	v.t.Feil = "Testen ble ikke ferdig. Sjekk at nettet virker, og prøv igjen."
	var nei avvist
	if errors.As(err, &nei) {
		v.t.Feil = "Cloudflare tar ikke imot flere tester fra nettet ditt akkurat nå. Prøv igjen om en stund. Det er ikke noe galt med linja."
		if igjen := fartStengt.igjen(time.Now()); int(nei) == http.StatusTooManyRequests && igjen > 0 {
			v.t.Feil = "Cloudflare tar ikke imot flere tester fra nettet ditt akkurat nå. Prøv igjen etter kl. " + time.Now().Add(igjen+time.Minute).Format("15.04") + ". Det er ikke noe galt med linja."
		}
	}
}

// folg regner ut farten det siste sekundet til «slutt» lukkes.
func (v *fartVisning) folg(ned bool, biter *atomic.Int64, t0 time.Time, slutt <-chan struct{}) {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	var forrige []int64
	hel := (nedTid + oppTid).Seconds()
	for {
		select {
		case <-slutt:
			return
		case <-t.C:
		}
		forrige = append(forrige, biter.Load())
		if len(forrige) > 5 {
			forrige = forrige[1:]
		}
		n := len(forrige) - 1
		sek := time.Since(t0).Seconds()
		if !ned {
			sek += nedTid.Seconds()
		}
		v.mu.Lock()
		if n > 0 {
			v.t.Naa = math.Round(float64(forrige[n]-forrige[0]) * 8 / (float64(n) * 0.25) / 1e6)
		}
		v.t.Andel = min(1, sek/hel)
		v.mu.Unlock()
	}
}

// apiFartLive gir tallene mens testen går, og resultatet når den er ferdig.
func (a *App) apiFartLive(w http.ResponseWriter, _ *http.Request) {
	na := time.Now().Unix()
	svarJSON(w, map[string]any{"live": fartLive.les(), "siste": a.lager.sisteFart(), "vanlig": testeneFor(a.lager.alleFart(na-30*86400), na)})
}

// startFart setter i gang en test når brukeren ber om det, så ofte de vil. Går det alt en, vises den i stedet for å starte en til.
func (a *App) startFart(w http.ResponseWriter, _ *http.Request, _ []byte) {
	l := fartLive.les()
	if !l.Kjorer {
		select {
		case a.fartNa <- struct{}{}:
		default:
		}
	}
	svarJSON(w, map[string]any{"ok": true, "nr": l.Nr})
}
