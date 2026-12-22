package main

// «Norge Rundt» (0.8.6): samletall fra alle som deler målinger, hentet fra nettsiden, sammen med
// hvor denne linja ligger i forhold til de andre. Bare lesing: ingenting om denne maskinen sendes for å hente tallene.

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"sync"
	"time"
)

const norgeAlder = 30 * 60 // sekunder mellom hver henting

var norgeLager struct {
	sync.Mutex
	raa json.RawMessage
	tid int64
}

// norgeTall er den delen av svaret programmet selv regner på. Resten vises som det kommer.
type norgeTall struct {
	OK        bool `json:"ok"`
	Fordeling *struct {
		Ping    []float64            `json:"ping"`
		Oppetid []float64            `json:"oppetid"`
		Ned     map[string][]float64 `json:"ned"`
	} `json:"fordeling"`
}

// Plass sier hvor én verdi ligger blant de andre: hvor mange av ti den er bedre enn.
type Plass struct {
	Min    float64 `json:"min"`
	Bedre  int     `json:"bedre"`  // prosent av de andre som denne verdien er bedre enn
	Midt   float64 `json:"midt"`   // midtverdien blant de andre
	Antall int     `json:"antall"` // hvor mange tall sammenligningen bygger på
}

// plassering regner ut hvor stor andel av verdiene i alle som er dårligere enn min.
// lavtErBra er sant for ping (lavere er bedre) og usant for fart og oppetid. Like verdier teller halvt.
func plassering(min float64, alle []float64, lavtErBra bool) *Plass {
	if len(alle) < 3 || min <= 0 {
		return nil
	}
	s := append([]float64(nil), alle...)
	sort.Float64s(s)
	var daarligere, like float64
	for _, v := range s {
		switch {
		case v == min:
			like++
		case (v > min) == lavtErBra:
			daarligere++
		}
	}
	midt := s[len(s)/2]
	if len(s)%2 == 0 {
		midt = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	midt = float64(int64(midt*1000+0.5)) / 1000 // tre desimaler holder, og summen av to flyttall blir ikke 30,799999
	return &Plass{Min: min, Bedre: int(100*(daarligere+like/2)/float64(len(s)) + 0.5), Midt: midt, Antall: len(s)}
}

var fwMonster = regexp.MustCompile(`^[0-9A-Za-z._\-]{4,48}$`)

// sisteSw er programvaren antennen kjører nå, eller tom tekst når den ikke er kjent eller ser rar ut.
func (x *Innsikt) sisteSw() string {
	x.mu.Lock()
	defer x.mu.Unlock()
	if n := len(x.Sw); n > 0 && fwMonster.MatchString(x.Sw[n-1].Sw) {
		return x.Sw[n-1].Sw
	}
	return ""
}

func (a *App) apiNorge(ctx context.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		na := time.Now()
		norgeLager.Lock()
		if norgeLager.raa == nil || na.Unix()-norgeLager.tid >= norgeAlder {
			c, avbryt := context.WithTimeout(ctx, 20*time.Second)
			raw, err := hent(c, nettsted+"/vakt.php?norge=1", 256<<10)
			avbryt()
			if err == nil && json.Valid(raw) {
				norgeLager.raa, norgeLager.tid = raw, na.Unix()
			} else if norgeLager.raa == nil {
				norgeLager.Unlock()
				svarJSON(w, map[string]any{"ok": false})
				return
			}
		}
		raa := norgeLager.raa
		norgeLager.Unlock()

		var t norgeTall
		_ = json.Unmarshal(raa, &t)
		a.mu.Lock()
		plan, nett := a.cfg.Plan, a.cfg.Nett
		a.mu.Unlock()
		svar := map[string]any{"ok": t.OK, "norge": raa, "starlink": nett == "" || nett == "sl"}
		if h := a.lager.historikk("30d", 0, na); h != nil && t.Fordeling != nil && (nett == "" || nett == "sl") && h.Sum.Min >= 24*60 {
			min := map[string]*Plass{}
			if p := plassering(h.Sum.Ping, t.Fordeling.Ping, true); p != nil {
				min["ping"] = p
			}
			if p := plassering(h.Sum.Oppe, t.Fordeling.Oppetid, false); p != nil {
				min["oppetid"] = p
			}
			if p := plassering(h.Sum.Ned, t.Fordeling.Ned[plan], false); p != nil {
				min["ned"] = p
			}
			svar["min"] = min
		}
		svarJSON(w, svar)
	}
}
