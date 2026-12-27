package main

// Merker (0.8.1): brukeren merker av når noe ble endret, for eksempel ny ruter. Merket vises i grafene, og uka før
// sammenlignes med uka etter. Merkene ligger i data/merker.json og sendes aldri.

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	merkeMaks    = 100
	merkeTegn    = 60
	merkeVindu   = 7 * 86400
	merkeMinutt  = 60         // så mange minutter må være målt på hver side
	merkeTilbake = 30 * 86400 // så langt tilbake kan et merke settes: lenger rekker ikke målingene i minnet
)

// MerkeTall er linja på én side av merket.
type MerkeTall struct {
	Min   int     `json:"min"`
	Ping  float64 `json:"ping"`
	Tap   float64 `json:"tap"`
	Brudd float64 `json:"brudd"` // sekunder uten nett per målte døgn
	Ned   float64 `json:"ned,omitempty"`
}

type Merke struct {
	T      int64      `json:"t"`
	Tekst  string     `json:"tekst"`
	For    *MerkeTall `json:"for,omitempty"`
	Etter  *MerkeTall `json:"etter,omitempty"`
	Dom    string     `json:"dom,omitempty"`
	Ferdig bool       `json:"ferdig,omitempty"` // uka etter er over: tallene er endelige
}

type merkeBok struct {
	mu  sync.Mutex
	fil string
	l   []Merke
	tid int64 // når tallene sist ble regnet ut
}

var merkene merkeBok

func (k *merkeBok) last(fil string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.fil, k.l, k.tid = fil, nil, 0
	lesJSON(fil, 1<<20, &k.l)
}

func (k *merkeBok) lagre() {
	if b, err := json.Marshal(k.l); err == nil && k.fil != "" {
		skrivTrygt(k.fil, b)
	}
}

func (k *merkeBok) leggTil(t int64, tekst string, na int64) string {
	r := []rune(rensMerknad(tekst))
	switch {
	case len(r) == 0:
		return "Skriv hva du endret."
	case t > na+60:
		return "Tidspunktet kan ikke være i framtida."
	case t < na-merkeTilbake:
		return "Tidspunktet kan være høyst 30 dager tilbake."
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.l) >= merkeMaks {
		return "Du har 100 merker. Slett et gammelt først."
	}
	for slices.ContainsFunc(k.l, func(m Merke) bool { return m.T == t }) {
		t++ // tidspunktet er også nøkkelen til merket
	}
	k.l = append(k.l, Merke{T: t, Tekst: string(r[:min(len(r), merkeTegn)])})
	slices.SortFunc(k.l, func(a, b Merke) int { return int(a.T - b.T) })
	k.tid = 0
	k.lagre()
	return ""
}

func (k *merkeBok) slett(t int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.l = slices.DeleteFunc(k.l, func(m Merke) bool { return m.T == t })
	k.tid = 0
	k.lagre()
}

func (k *merkeBok) toem() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.l = nil
}

// alle gir merkene med tall. De som ikke er ferdige, regnes høyst hvert femte minutt.
func (k *merkeBok) alle(l *Lager, na int64) []Merke {
	k.mu.Lock()
	defer k.mu.Unlock()
	if na-k.tid >= 300 && slices.ContainsFunc(k.l, func(m Merke) bool { return !m.Ferdig }) {
		var mm []Minutt
		var ff []Fart
		sted, ferdig := -1, false
		for i := range k.l {
			if k.l[i].Ferdig {
				continue
			}
			fra, til := k.l[i].T-merkeVindu, k.l[i].T+merkeVindu
			if i > 0 {
				fra = max(fra, k.l[i-1].T) // et annet merke i mellomtiden: da gjelder bare tiden mellom dem
			}
			if i+1 < len(k.l) {
				til = min(til, k.l[i+1].T)
			}
			if s := antenner.stedVed(k.l[i].T); s != sted { // merket gjelder stedet det ble satt på
				mm, _, ff = l.forSted(s, 0)
				sted = s
			}
			k.l[i].regn(mm, ff, fra, til)
			k.l[i].Ferdig = na >= til+120
			ferdig = ferdig || k.l[i].Ferdig
		}
		k.tid = na
		if ferdig {
			k.lagre()
		}
	}
	return slices.Clone(k.l)
}

func merkeTall(mm []Minutt, ff []Fart, fra, til int64) *MerkeTall {
	var u MerkeTall
	var p, ned []float64
	var ute int
	for _, m := range mm {
		if m.T < fra || m.T >= til || m.F {
			continue
		}
		u.Min++
		u.Tap += float64(m.L)
		ute += m.O
		if m.A > 0 {
			p = append(p, float64(m.A))
		}
	}
	if u.Min < merkeMinutt || len(p) == 0 {
		return nil
	}
	for _, f := range ff {
		if f.T >= fra && f.T < til && !f.AL {
			ned = append(ned, float64(f.Ned))
		}
	}
	u.Ping, u.Tap, u.Ned = en(median(p)), to(u.Tap/float64(u.Min)), math.Round(median(ned))
	u.Brudd = math.Round(float64(ute) * 1440 / float64(u.Min))
	return &u
}

func (m *Merke) regn(mm []Minutt, ff []Fart, fra, til int64) {
	m.For, m.Etter = merkeTall(mm, ff, fra, m.T), merkeTall(mm, ff, m.T, til)
	switch {
	case m.For == nil:
		m.Dom = "Det er målt for lite før endringen til å sammenligne."
	case m.Etter == nil:
		m.Dom = "Sammenligningen kommer når det er målt en time etter endringen."
	default:
		m.Dom = merkeDom(m.For, m.Etter)
	}
}

// merkeDom sier hva som er merkbart annerledes. Små forskjeller nevnes ikke, for linja varierer av seg selv.
func merkeDom(f, e *MerkeTall) string {
	var ut []string
	legg := func(navn string, for_, etter, minst float64, enhet string, d int, ord [2]string) {
		diff := etter - for_
		if math.Abs(diff) < math.Max(minst, 0.1*for_) {
			return
		}
		o := ord[0]
		if diff > 0 {
			o = ord[1]
		}
		ut = append(ut, strings.ReplaceAll(fmt.Sprintf("%s %s (%.*f → %.*f%s)", navn, o, d, for_, d, etter, enhet), ".", ","))
	}
	legg("pingen er", f.Ping, e.Ping, 3, " ms", 0, [2]string{"lavere", "høyere"})
	legg("pakketapet er", f.Tap, e.Tap, 0.3, " %", 1, [2]string{"lavere", "høyere"})
	legg("tiden uten nett er", f.Brudd, e.Brudd, 30, " s per døgn", 0, [2]string{"kortere", "lengre"})
	if f.Ned > 0 && e.Ned > 0 {
		legg("farten ned er", f.Ned, e.Ned, 0.15*f.Ned, " Mbit/s", 0, [2]string{"lavere", "høyere"})
	}
	if len(ut) == 0 {
		return "Ingen merkbar forskjell."
	}
	t := strings.Join(ut, ", ")
	return strings.ToUpper(t[:1]) + t[1:] + "."
}

func (a *App) apiMerke(w http.ResponseWriter, _ *http.Request, b []byte) {
	var in struct {
		T     int64  `json:"t"`
		Tekst string `json:"tekst"`
		Slett bool   `json:"slett"`
	}
	if json.Unmarshal(b, &in) != nil {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	na, why := time.Now().Unix(), ""
	if in.Slett {
		merkene.slett(in.T)
	} else {
		if in.T <= 0 {
			in.T = na
		}
		why = merkene.leggTil(in.T, in.Tekst, na)
	}
	svarJSON(w, map[string]any{"ok": why == "", "why": why, "merker": merkene.alle(a.lager, na)})
}

// autoMerker er det programmet selv har sett som kan endre linja. De vises i grafen ved siden av brukerens egne.
func autoMerker(hh []Hendelse, fra int64) []Merke {
	ut := []Merke{}
	for _, h := range hh {
		switch h.Tittel {
		case "Byttet ruter eller nett", "Byttet tilkobling", "Ny programvare i antennen", "Linja går over en annen vei", "Tilbake på Starlink":
			if h.T >= fra {
				ut = append(ut, Merke{T: h.T, Tekst: h.Tittel})
			}
		}
	}
	slices.SortFunc(ut, func(a, b Merke) int { return int(a.T - b.T) })
	return ut[max(0, len(ut)-20):]
}

func merkeFil(dir string) string { return filepath.Join(dir, "merker.json") }
