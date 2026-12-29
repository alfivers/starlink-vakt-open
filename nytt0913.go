package main

// 0.9.13: to tall når reservelinja tar over, den første tiden etter oppsettet, og hva som kostet mest nettid i måneden.
// Alt regnes ut på maskinen. Ingenting av dette sendes.

import (
	"sort"
	"sync"
	"time"
)

// ---------- «Nettet ditt oppe» og «Starlink oppe» ----------

// Utfall er et tidsrom uten nett: start og sekunder.
type Utfall struct {
	S int64 `json:"s"`
	D int64 `json:"d"`
}

// ToOppe er oppetiden det siste døgnet, slik du merket den, og for Starlink alene.
type ToOppe struct {
	Nett    float64  `json:"nett"`
	SL      float64  `json:"sl"`
	NettUte int64    `json:"nett_ute"`
	SLUte   int64    `json:"sl_ute"`
	NettL   []Utfall `json:"nett_l"`
	SLL     []Utfall `json:"sl_l"`
	Fra     int64    `json:"fra"`
	Til     int64    `json:"til"`
}

// reserveNede: trafikken går over en reservelinje fordi antennen selv sier at den er uten nett. Mobildeling og VPN
// mens antennen er på nett, sier ikke at Starlink er nede.
func (a *App) reserveNede() bool {
	return !vpnNaa() && a.annenLinje() && a.antenneNede(time.Now().Unix())
}

// toOppe regner ut de to tallene. mm er alle minuttene, også de over reservelinja, og bb alle bruddene.
// Svaret er nil når Starlink ikke har vært nede mens en reservelinje tok over.
func toOppe(mm []Minutt, bb []Brudd, fra, til int64) *ToOppe {
	x := &ToOppe{Fra: fra, Til: til, NettL: []Utfall{}, SLL: []Utfall{}}
	var alt int64
	reserve := false
	for _, m := range mm {
		if m.T < fra || annetSted(m.T) {
			continue
		}
		alt += 60
		o := int64(min(max(m.O, 0), 60))
		x.NettUte += o
		if m.SN {
			reserve = true
			x.SLUte += 60
			if n := len(x.SLL); n > 0 && x.SLL[n-1].S+x.SLL[n-1].D >= m.T-60 {
				x.SLL[n-1].D = m.T + 60 - x.SLL[n-1].S
			} else {
				x.SLL = append(x.SLL, Utfall{m.T, 60})
			}
		} else if !m.AL {
			x.SLUte += o
		}
	}
	if !reserve || alt == 0 {
		return nil
	}
	for _, b := range bb {
		if b.S+int64(b.D) <= fra || annetSted(b.S) {
			continue
		}
		u := Utfall{max(b.S, fra), int64(b.D) - max(0, fra-b.S)}
		x.NettL = append(x.NettL, u)
		if !b.AL {
			x.SLL = append(x.SLL, u)
		}
	}
	sort.Slice(x.SLL, func(i, j int) bool { return x.SLL[i].S < x.SLL[j].S })
	x.Nett, x.SL = oppetidPst(float64(x.NettUte), float64(alt)), oppetidPst(float64(x.SLUte), float64(alt))
	return x
}

var toOppeMu sync.Mutex
var toOppeMin int64
var toOppeSist *ToOppe

// toOppeNaa regnes ut høyst én gang i minuttet. Oversikten spør mye oftere.
func (a *App) toOppeNaa(t int64) *ToOppe {
	toOppeMu.Lock()
	defer toOppeMu.Unlock()
	if toOppeMin != t/60 {
		toOppeMin, toOppeSist = t/60, nil
		if a.paaStarlink() {
			toOppeSist = toOppe(a.lager.alleMinutter(t-86400), a.lager.hvertBrudd(t-86400-3600), t-86400, t)
		}
	}
	return toOppeSist
}

// ---------- Den første tiden ----------

// Forste sier hvor lenge programmet har målt. Bare de første dagene, siden det bare brukes da.
type Forste struct {
	T   int64 `json:"t"`   // det første minuttet
	Min int   `json:"min"` // så mange minutter er målt
}

const forsteTid = 7 * 86400

func (l *Lager) forsteTiden(t int64) *Forste {
	l.mu.RLock()
	x := Forste{Min: len(l.min)}
	if x.Min > 0 {
		x.T = l.min[0].T
	}
	l.mu.RUnlock()
	if x.Min == 0 {
		return &x
	}
	if t-x.T > forsteTid {
		return nil
	}
	if f := l.forsteMaaling(); f > 0 && t-f > forsteTid+86400 { // har målt før, men hatt en lang pause
		return nil
	}
	return &x
}

// ---------- Hva kostet mest nettid? ----------

// Kostnad er tiden uten nett for én årsak.
type Kostnad struct {
	K   string `json:"k"`
	Ute int    `json:"ute"`
	N   int    `json:"n"`
}

// kostnader grupperer bruddene etter årsak, den dyreste først. Planlagte omstarter av antennen og strømbrudd står for seg.
func kostnader(bb []Brudd, fra, til int64) []Kostnad {
	m := map[string]*Kostnad{}
	for _, b := range bb {
		if b.S < fra || b.S >= til {
			continue
		}
		k := b.K
		switch {
		case b.Egen != "":
			k = b.Egen
		case b.Plan:
			k = "plan"
		case b.Str != "":
			k = "strom"
		case k == "":
			k = "ukjent"
		}
		if m[k] == nil {
			m[k] = &Kostnad{K: k}
		}
		m[k].Ute += b.D
		m[k].N++
	}
	ut := make([]Kostnad, 0, len(m))
	for _, x := range m {
		ut = append(ut, *x)
	}
	sort.Slice(ut, func(i, j int) bool {
		if ut[i].Ute != ut[j].Ute {
			return ut[i].Ute > ut[j].Ute
		}
		return ut[i].K < ut[j].K
	})
	return ut
}

// slNedeSiden er når trafikken gikk over på reservelinja fordi Starlink er nede nå. 0 = det gjør den ikke.
func (a *App) slNedeSiden() int64 {
	if !a.reserveNede() {
		return 0
	}
	_, fra := reserven.naa()
	return fra
}
