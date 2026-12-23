package main

// Hindret sikt mot været (0.9.5): time for time den siste uka, hvor stor del av tiden antennen meldte at noe sto i
// veien, sammen med nedbøren. Svaret bygger på minuttene og været som alt er lagret på maskinen. Ingenting sendes.

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"time"
)

// SiktTime er én time: hindret sikt i prosent (snitt av minuttene antennen ble lest) og nedbøren.
type SiktTime struct {
	T   int64   `json:"t"`
	H   float64 `json:"h"`             // hindret, prosent
	N   float64 `json:"n"`             // nedbør, mm
	Sno bool    `json:"sno,omitempty"` // nedbøren kom ved null grader eller kaldere
	V   bool    `json:"v,omitempty"`   // været er kjent for timen
}

const (
	siktDager     = 7
	siktVaatMinst = 6  // så mange timer med nedbør må til før det sies noe
	siktTorrMinst = 24 // og så mange uten
)

// siktTimer slår minuttene sammen til timer og legger været ved.
func siktTimer(mm []Minutt, vv []Vaer) []SiktTime {
	sum, ant := map[int64]float64{}, map[int64]int{}
	for _, m := range mm {
		if m.DN {
			t := m.T - m.T%3600
			sum[t] += float64(m.H)
			ant[t]++
		}
	}
	vaer := map[int64]Vaer{}
	for _, v := range vv {
		vaer[v.T-v.T%3600] = v
	}
	var ut []SiktTime
	for t, n := range ant {
		if n < 10 { // for få avlesninger til å si noe om timen
			continue
		}
		x := SiktTime{T: t, H: math.Round(sum[t]/float64(n)*100) / 100}
		if v, ok := vaer[t]; ok && v.Nedbor != nil {
			x.V, x.N = true, *v.Nedbor
			x.Sno = x.N > 0 && v.Temp != nil && *v.Temp <= 0
		}
		ut = append(ut, x)
	}
	sort.Slice(ut, func(i, j int) bool { return ut[i].T < ut[j].T })
	return ut
}

// siktDom sier i én setning om sikten er dårligere i nedbør. nivaa er «godt», «middels» eller tom (for lite å gå på).
func siktDom(tt []SiktTime) (tekst, nivaa string) {
	var vaat, torr []float64
	for _, x := range tt {
		if !x.V {
			continue
		}
		if x.N >= 0.1 {
			vaat = append(vaat, x.H)
		} else {
			torr = append(torr, x.H)
		}
	}
	if len(tt) == 0 {
		return "Kommer når antennen er lest noen timer.", ""
	}
	if len(vaat) < siktVaatMinst || len(torr) < siktTorrMinst {
		return fmt.Sprintf("For lite å gå på ennå: %d timer med nedbør og %d uten den siste uka. Det trengs minst %d og %d.", len(vaat), len(torr), siktVaatMinst, siktTorrMinst), ""
	}
	v, t := siktSnitt(vaat), siktSnitt(torr)
	if v-t >= 0.3 && v > t*1.5 {
		return fmt.Sprintf("Sikten er dårligere når det regner eller snør: %s %% hindret i nedbør mot %s %% ellers. Da er det været, ikke noe som har vokst opp foran antennen.", siktKomma(v), siktKomma(t)), "middels"
	}
	return fmt.Sprintf("Været ser ikke ut til å påvirke sikten: %s %% hindret i nedbør og %s %% ellers.", siktKomma(v), siktKomma(t)), "godt"
}

func siktSnitt(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(max(len(v), 1))
}

func siktKomma(x float64) string {
	b := []byte(fmt.Sprintf("%.1f", x))
	for i, c := range b {
		if c == '.' {
			b[i] = ','
		}
	}
	return string(b)
}

func (a *App) apiSikt(w http.ResponseWriter, _ *http.Request) {
	fra := time.Now().Unix() - siktDager*86400
	tt := siktTimer(a.lager.alleMinutter(fra), a.lager.alleVaer(fra-3600))
	tekst, nivaa := siktDom(tt)
	if tt == nil {
		tt = []SiktTime{}
	}
	svarJSON(w, map[string]any{"timer": tt, "dom": tekst, "nivaa": nivaa, "dager": siktDager})
}
