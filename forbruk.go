// Forbruk: hvor mye husstanden laster ned og opp, regnet ut av antennens egen historikk (ett tall per
// sekund). Krever ingen innlogging. Tallene blir på maskinen.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	forbrukDager = 400
	forbrukTimer = 72
)

// ForbrukTid er trafikken i ett døgn (D) eller én time (T), i byte.
type ForbrukTid struct {
	D   string  `json:"d,omitempty"`
	T   int64   `json:"t,omitempty"`
	Ned float64 `json:"ned"`
	Opp float64 `json:"opp"`
}

type Forbruk struct {
	mu      sync.Mutex
	fil     string
	Sist    uint64       `json:"sist"` // antennens teller sist vi leste
	Dager   []ForbrukTid `json:"dager"`
	Timer   []ForbrukTid `json:"timer"`
	Varslet string       `json:"varslet,omitempty"` // måneden det er varslet om grensen
}

var forbruket = &Forbruk{}

func (f *Forbruk) last(fil string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fil = fil
	if b, err := os.ReadFile(fil); err == nil {
		json.Unmarshal(b, f)
	}
}

func (f *Forbruk) toem() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Sist, f.Dager, f.Timer, f.Varslet = 0, nil, nil, ""
	if f.fil != "" {
		os.Remove(f.fil)
	}
}

// tolkDishTrafikk leser telleren og de to listene med bit per sekund fra svaret på get_history.
func tolkDishTrafikk(b []byte) (teller uint64, ned, opp []float32) {
	var h []byte
	if !pbLes(b, func(nr, wt int, v uint64, d []byte) {
		if nr == 2006 && wt == 2 {
			h = d
		}
	}) || h == nil {
		return 0, nil, nil
	}
	pbLes(h, func(nr, wt int, v uint64, d []byte) {
		switch nr {
		case 1:
			if wt == 0 {
				teller = v
			}
		case 1003:
			ned = pbFloater(ned, wt, v, d, 4000)
		case 1004:
			opp = pbFloater(opp, wt, v, d, 4000)
		}
	})
	return teller, ned, opp
}

// leggTil fører bare de sekundene som er nye siden sist. Listene er en ringbuffer der sekund nummer i
// ligger på plass i delt på lengden.
func (f *Forbruk) leggTil(na int64, teller uint64, ned, opp []float32) {
	n := uint64(len(ned))
	if n == 0 || len(opp) != len(ned) || teller == 0 {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	nye := min(teller, n)
	if f.Sist > 0 && teller >= f.Sist { // lavere teller betyr at antennen har startet på nytt
		nye = min(teller-f.Sist, n)
	}
	f.Sist = teller
	trygg := func(x float32) float64 {
		if x > 0 && x < 1e10 {
			return float64(x) / 8
		}
		return 0
	}
	for k := uint64(0); k < nye; k++ {
		i := teller - nye + k
		t := time.Unix(na-int64(nye-1-k), 0)
		nb, ob := trygg(ned[i%n]), trygg(opp[i%n])
		dato, time0 := t.Format("2006-01-02"), t.Unix()-int64(t.Minute()*60+t.Second())
		if l := len(f.Dager); l == 0 || f.Dager[l-1].D != dato {
			f.Dager = append(f.Dager, ForbrukTid{D: dato})
		}
		if l := len(f.Timer); l == 0 || f.Timer[l-1].T != time0 {
			f.Timer = append(f.Timer, ForbrukTid{T: time0})
		}
		d, h := &f.Dager[len(f.Dager)-1], &f.Timer[len(f.Timer)-1]
		d.Ned, d.Opp, h.Ned, h.Opp = d.Ned+nb, d.Opp+ob, h.Ned+nb, h.Opp+ob
	}
	if len(f.Dager) > forbrukDager {
		f.Dager = append([]ForbrukTid(nil), f.Dager[len(f.Dager)-forbrukDager:]...)
	}
	if len(f.Timer) > forbrukTimer {
		f.Timer = append([]ForbrukTid(nil), f.Timer[len(f.Timer)-forbrukTimer:]...)
	}
	if f.fil != "" {
		if b, err := json.Marshal(f); err == nil {
			os.WriteFile(f.fil, b, 0o600)
		}
	}
}

// maaned gir summen for måneden t ligger i.
func (f *Forbruk) maaned(t time.Time) (ned, opp float64) {
	m := t.Format("2006-01")
	for _, d := range f.Dager {
		if len(d.D) >= 7 && d.D[:7] == m {
			ned, opp = ned+d.Ned, opp+d.Opp
		}
	}
	return ned, opp
}

// sjekkGrense varsler én gang i måneden når brukerens egen grense er passert.
func (a *App) sjekkGrense() {
	a.mu.Lock()
	grense := a.cfg.ForbrukGrense
	a.mu.Unlock()
	if grense <= 0 {
		return
	}
	na := time.Now()
	m := na.Format("2006-01")
	forbruket.mu.Lock()
	ned, opp := forbruket.maaned(na)
	over := ned+opp >= float64(grense)*1e9 && forbruket.Varslet != m
	if over {
		forbruket.Varslet = m
	}
	forbruket.mu.Unlock()
	if over {
		a.meld(Varsel{T: na.Unix(), Type: "forbruk", Tittel: "Datagrensen er passert",
			Tekst: fmt.Sprintf("Husstanden har brukt over %d GB denne måneden.", grense)})
	}
}

func (a *App) apiForbruk(w http.ResponseWriter, _ *http.Request) {
	a.mu.Lock()
	grense := a.cfg.ForbrukGrense
	a.mu.Unlock()
	forbruket.mu.Lock()
	defer forbruket.mu.Unlock()
	ned, opp := forbruket.maaned(time.Now())
	svarJSON(w, map[string]any{"grense": grense, "maaned_ned": ned, "maaned_opp": opp,
		"dager": append([]ForbrukTid{}, forbruket.Dager[max(0, len(forbruket.Dager)-30):]...),
		"timer": append([]ForbrukTid{}, forbruket.Timer[max(0, len(forbruket.Timer)-48):]...),
		"mappe": filepath.Base(forbruket.fil) != "."})
}

func (a *App) apiForbrukGrense(w http.ResponseWriter, _ *http.Request, b []byte) {
	var in struct {
		GB int `json:"gb"`
	}
	if json.Unmarshal(b, &in) != nil || in.GB < 0 || in.GB > 100000 {
		svarJSON(w, map[string]any{"ok": false})
		return
	}
	a.mu.Lock()
	a.cfg.ForbrukGrense = in.GB
	a.mu.Unlock()
	a.lagre()
	forbruket.mu.Lock()
	forbruket.Varslet = ""
	forbruket.mu.Unlock()
	a.sjekkGrense()
	svarJSON(w, map[string]any{"ok": true})
}
