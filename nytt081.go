package main

// 0.8.1: hva som er normalt på linja, IPv4 mot IPv6, fartstest som venter, og hvor lenge målingene lagres.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"time"
)

// ---------- Normalområde ----------

// Normalt er pingen for hvert klokkeslett: åtte av ti minutter ligger mellom Fra og Til. Null = for lite målt.
type Normalt struct {
	Fra   [24]float64 `json:"fra"`
	Til   [24]float64 `json:"til"`
	Dager int         `json:"dager"` // så mange dager det bygger på
}

const normaltMinst = 30 // minutter per klokkeslett

func normalomraade(mm []Minutt) Normalt {
	var n Normalt
	var p [24][]float64
	dager := map[int64]bool{}
	for _, m := range mm {
		if m.A <= 0 || m.F || m.O > 0 {
			continue
		}
		t := time.Unix(m.T, 0)
		p[t.Hour()] = append(p[t.Hour()], float64(m.A))
		dager[midnatt(t).Unix()] = true
	}
	for h := range p {
		if len(p[h]) >= normaltMinst {
			n.Fra[h], n.Til[h] = en(persentil(p[h], 10)), en(persentil(p[h], 90))
		}
	}
	n.Dager = len(dager)
	return n
}

// ---------- IPv4 mot IPv6 ----------

// ToVeier sammenligner tiden det tar å koble til Cloudflare over IPv4 og IPv6 de siste sju dagene.
type ToVeier struct {
	N    int     `json:"n"` // minutter der begge er prøvd
	V4   float64 `json:"v4"`
	V6   float64 `json:"v6"`
	Tap4 float64 `json:"tap4"` // forsøk uten svar, prosent
	Tap6 float64 `json:"tap6"`
	Dom  string  `json:"dom"`
}

func toVeier(mm []Minutt) *ToVeier {
	var a, b []float64
	var t4, t6 int
	u := &ToVeier{}
	for _, m := range mm {
		if !m.IN || m.O > 0 || m.F {
			continue // under et brudd er begge borte, og det sier ingenting om forskjellen
		}
		u.N++
		if m.I4 > 0 {
			a = append(a, float64(m.I4))
		} else {
			t4++
		}
		if m.I6 > 0 {
			b = append(b, float64(m.I6))
		} else {
			t6++
		}
	}
	if u.N == 0 {
		return nil
	}
	u.V4, u.V6 = en(median(a)), en(median(b))
	u.Tap4, u.Tap6 = to(100*float64(t4)/float64(u.N)), to(100*float64(t6)/float64(u.N))
	u.Dom = toVeierDom(u)
	return u
}

func toVeierDom(u *ToVeier) string {
	navn := func(seksDaarligst bool) string {
		if seksDaarligst {
			return "IPv6"
		}
		return "IPv4"
	}
	d, stor := u.V6-u.V4, math.Max(5, 0.15*u.V4)
	switch {
	case u.N < 30:
		return "Målt i under en halv time. Vent litt før du legger vekt på tallene."
	case u.Tap6 >= 99:
		return "Maskinen har en IPv6-adresse, men får ikke kontakt med den. Nettsider kan bruke litt ekstra tid på å prøve. Start ruteren på nytt."
	case math.Abs(u.Tap6-u.Tap4) >= 1:
		return navn(u.Tap6 > u.Tap4) + " faller oftere ut enn den andre. Er noen nettsider trege eller borte av og til, kan det være grunnen."
	case math.Abs(d) >= stor:
		return fmt.Sprintf("%s er tregere, med %.0f ms forskjell. Det merkes sjelden.", navn(d > 0), math.Abs(d))
	}
	return "De to er omtrent like gode. Alt er som det skal."
}

// ---------- Fartstest som venter ----------

const (
	fartVentHver  = 10 * time.Minute // så ofte sjekkes det om linja er ledig
	fartVentMaks  = 2 * time.Hour    // deretter hoppes testen over
	travelNed     = 15.0             // Mbit/s i snitt over tre minutter
	travelOpp     = 1.5              // en videosamtale sender omtrent så mye
	travelProever = 5
)

// trafikk er snittet av det antennen har meldt om trafikk for hele huset de siste sekundene.
func (l *Lokal) trafikk(na, sek int64) (ned, opp float64, n int) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range l.dp {
		if p.t > na-sek {
			ned, opp, n = ned+float64(p.ned), opp+float64(p.opp), n+1
		}
	}
	if n > 0 {
		ned, opp = ned/float64(n), opp/float64(n)
	}
	return
}

// fartGrunn sier hvorfor en planlagt fartstest bør vente, og om det er trafikk på linja. Tom = kjør.
func (a *App) fartGrunn(na int64) (grunn string, trafikk bool) {
	if a.annenLinje() {
		return "linja går ikke over Starlink nå", false
	}
	if datagrense() {
		return "nettet du er på har en datagrense", false
	}
	if batteriSpar.Load() {
		return "maskinen går på batteri", false
	}
	a.mu.Lock()
	av, batteriAv := a.cfg.FartSmartAv, a.cfg.BatteriAv
	a.mu.Unlock()
	if stromSpar.Load() && !batteriAv {
		return "maskinen sparer strøm", true // noen har det alltid på: da tas annenhver test likevel
	}
	if av {
		return "", false
	}
	return travelGrunn(a.lokal.trafikk(na, 180)), true
}

func travelGrunn(ned, opp float64, n int) string {
	switch {
	case n < travelProever: // antennen svarer ikke: da vet vi ikke, og tester som før
		return ""
	case opp >= travelOpp:
		return "noen i huset sender mye, kanskje i en videosamtale"
	case ned >= travelNed:
		return "noen i huset laster ned mye"
	}
	return ""
}

func (a *App) settFartVenter(t string) {
	a.mu.Lock()
	a.status.FartVenter = t
	a.mu.Unlock()
}

// ---------- Hvor lenge målingene lagres ----------

var beholdValg = map[int]bool{31: true, 90: true, 180: true, beholdDager: true, 1100: true}

func (l *Lager) settBehold(d int) {
	if !beholdValg[d] {
		d = beholdDager
	}
	l.behold.Store(int32(d))
}

func (l *Lager) beholdNaa() int {
	if d := int(l.behold.Load()); d > 0 {
		return d
	}
	return beholdDager
}

// ryddLister tar bort brudd, fartstester og merknader som er eldre enn det brukeren har valgt.
func (l *Lager) ryddLister(grense int64) {
	l.filLaas.Lock()
	defer l.filLaas.Unlock()
	l.mu.Lock()
	defer l.mu.Unlock()
	var bb []Brudd
	for _, b := range l.brudd {
		if b.S >= grense {
			bb = append(bb, b)
		}
	}
	if len(bb) < len(l.brudd) {
		l.brudd = bb
		skrivLinjer(filepath.Join(l.dir, "brudd.jsonl"), bb)
	}
	var ff []Fart
	for _, f := range l.fart {
		if f.T >= grense {
			ff = append(ff, f)
		}
	}
	if len(ff) < len(l.fart) {
		l.fart = ff
		skrivLinjer(filepath.Join(l.dir, "fart.jsonl"), ff)
	}
	var mm []Merknad
	fjernet := false
	for s, m := range l.merk {
		if s >= grense {
			mm = append(mm, m)
		} else {
			delete(l.merk, s)
			fjernet = true
		}
	}
	if fjernet {
		skrivLinjer(l.merknadFil(), mm)
	}
}

func skrivLinjer[T any](p string, v []T) {
	var ny bytes.Buffer
	for _, x := range v {
		if b, err := json.Marshal(x); err == nil {
			ny.Write(append(b, '\n'))
		}
	}
	skrivTrygt(p, ny.Bytes())
}
