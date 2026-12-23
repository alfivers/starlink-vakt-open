package main

// 0.9.1: målingene i «Ping jorda rundt» blir husket, så historikken kan vise hva som er vanlig til hvert sted.
// Målingene ligger bare på maskinen, og ingenting av dette sendes til oss.

import (
	"encoding/json"
	"log"
	"os"
	"sync"
	"time"
)

// JordaRunde er én måling. AL er sant når trafikken ikke gikk via Starlink (VPN eller reservelinje).
type JordaRunde struct {
	T    int64              `json:"t"`
	Res  map[string]float64 `json:"res"` // millisekunder, 0 = fikk ikke svar
	AL   bool               `json:"al,omitempty"`
	Auto bool               `json:"a,omitempty"` // den daglige runden programmet tar selv (0.9.4), se jordadaglig.go
}

// JordaSted er tallene for ett datasenter over tid.
type JordaSted struct {
	N    int       `json:"n"`
	Sist float64   `json:"sist"`
	Midt float64   `json:"midt"`
	Best float64   `json:"best"`
	P    []float64 `json:"p"` // de siste målingene, eldst først
}

const (
	jordaMaks    = 800 // runder som huskes, de egne og de daglige til sammen
	jordaDager   = 400 // eldre runder enn dette slettes
	jordaPunkter = 40
)

type JordaLogg struct {
	mu     sync.Mutex
	fil    string
	Runder []JordaRunde
}

var jordaLogg = &JordaLogg{}

func (j *JordaLogg) last(fil string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.fil, j.Runder = fil, nil
	if b, err := os.ReadFile(fil); err == nil {
		if err := json.Unmarshal(b, &j.Runder); err != nil {
			log.Println("Jorda rundt: filen kunne ikke leses:", err)
			j.Runder = nil
		}
	}
}

func (j *JordaLogg) toem() {
	j.mu.Lock()
	j.Runder = nil
	j.mu.Unlock()
}

// legg husker en runde der minst ett sted svarte.
func (j *JordaLogg) legg(r JordaRunde) {
	svar := false
	for _, v := range r.Res {
		svar = svar || v > 0
	}
	if !svar {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.Runder = jordaBeskjaer(append(j.Runder, r))
	if b, err := json.Marshal(j.Runder); err == nil && j.fil != "" {
		if err := skrivTrygt(j.fil, b); err != nil {
			log.Println("Jorda rundt: kunne ikke lagre:", err)
		}
	}
}

// tall gir den siste runden og tallene for hvert sted. Bare runder over samme linje som den siste er med, så VPN ikke
// blandes med Starlink.
func (j *JordaLogg) tall() (siste *JordaRunde, antall int, steder map[string]JordaSted) {
	j.mu.Lock()
	defer j.mu.Unlock()
	steder = map[string]JordaSted{}
	if len(j.Runder) == 0 {
		return nil, 0, steder
	}
	s := j.Runder[len(j.Runder)-1]
	alle := map[string][]float64{}
	for _, r := range j.Runder {
		if r.AL != s.AL {
			continue
		}
		antall++
		for id, v := range r.Res {
			if v > 0 {
				alle[id] = append(alle[id], v)
			}
		}
	}
	for id, v := range alle {
		x := JordaSted{N: len(v), Sist: v[len(v)-1], Midt: median(v), Best: v[0], P: v[max(0, len(v)-jordaPunkter):]}
		for _, y := range v {
			x.Best = min(x.Best, y)
		}
		steder[id] = x
	}
	return &s, antall, steder
}

func (a *App) startJorda(fil string) {
	jordaLogg.last(fil)
	if s, _, _ := jordaLogg.tall(); s != nil { // vis den siste målingen også etter en omstart
		jorda.Lock()
		jorda.res, jorda.t = s.Res, s.T
		jorda.Unlock()
	}
}

// DagNr er én dag i måneden: om den er målt, og hvor mange brudd den hadde.
type DagNr struct {
	Maalt bool `json:"m"`
	Brudd int  `json:"b"`
}

// dageneFor gir dagene fra den første i måneden til og med i dag. Et brudd over midnatt teller på begge dagene.
func dageneFor(mm []Minutt, bb []Brudd, na time.Time) []DagNr {
	ut := make([]DagNr, na.Day())
	fra := time.Date(na.Year(), na.Month(), 1, 0, 0, 0, 0, na.Location())
	for _, m := range mm {
		if m.N > 0 && m.T >= fra.Unix() && m.T <= na.Unix() {
			ut[time.Unix(m.T, 0).In(na.Location()).Day()-1].Maalt = true
		}
	}
	for i := range ut {
		ut[i].Brudd = bruddTall(bb, fra.AddDate(0, 0, i).Unix(), min(fra.AddDate(0, 0, i+1).Unix(), na.Unix())).Antall
	}
	return ut
}
