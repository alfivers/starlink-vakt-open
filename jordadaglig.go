package main

// 0.9.4: «Ping jorda rundt» går av seg selv én gang i døgnet, og målingene blir til tall dag for dag.
// Runden er den samme som knappen starter: de samme stedene og tre tilkoblinger til hvert. Tallene ligger på
// maskinen. Det som deles, er uendret: bare den siste runden, og bare når brukeren har sagt ja (se delhjem.go).

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"log"
	"math"
	"net/http"
	"sort"
	"sync"
	"time"
)

const (
	jordaTime    = 3                // den daglige runden går tidligst kl. 03 lokal tid
	jordaSpredn  = 180              // minutter enhetene spres utover, så ikke alle måler samtidig
	jordaRo      = 5 * time.Minute  // ventetid etter oppstart og etter dvale, så nettet rekker å komme opp
	jordaVent    = 10 * time.Minute // ventetid før et nytt forsøk når noe sto i veien
	jordaAvstand = 6 * 3600         // sekunder som minst skal gå mellom to automatiske runder
	jordaUke     = 7                // dager i «siste uke»
	jordaDagFmt  = "2006-01-02"
)

// jordaMinutt er enhetens faste minutt etter kl. 03, regnet ut fra ID-en. Det sendes ikke noe sted.
func jordaMinutt(id string) int {
	h := sha256.Sum256([]byte("jorda|" + id))
	return int(binary.BigEndian.Uint32(h[:4]) % jordaSpredn)
}

// jordaTid er tidspunktet runden tidligst går den dagen.
func jordaTid(id string, dag time.Time) time.Time {
	return time.Date(dag.Year(), dag.Month(), dag.Day(), jordaTime, jordaMinutt(id), 0, 0, dag.Location())
}

func jordaDagNr(t time.Time) int { return t.Year()*10000 + int(t.Month())*100 + t.Day() }

// jordaForfalt er sann når dagens runde ikke er tatt og tidspunktet er passert. sist er når forrige automatiske
// runde startet (unix, 0 = aldri). Har maskinen sovet forbi tidspunktet, er runden forfalt resten av dagen.
func jordaForfalt(na time.Time, sist int64, id string) bool {
	if na.Before(jordaTid(id, na)) {
		return false
	}
	if sist <= 0 || sist > na.Unix()+2*86400 { // aldri målt, eller klokka har stått feil
		return true
	}
	if sist <= na.Unix() && na.Unix()-sist < jordaAvstand {
		return false
	}
	return jordaDagNr(time.Unix(sist, 0).In(na.Location())) < jordaDagNr(na)
}

// jordaForhold er det som avgjør om runden kan gå akkurat nå.
type jordaForhold struct {
	Godtatt    bool // oppsettet og vilkårene er godtatt
	Egen       bool // brukeren har målt selv minst én gang, og har dermed valgt å kontakte datasentrene
	Pause      bool // målingene står på pause
	Linja      bool // linja svarer på ping nå
	AnnenLinje bool // trafikken går over VPN eller reservelinje
	Fart       bool // en fartstest pågår
	Kjorer     bool // en runde pågår alt
}

// jordaHinder sier hvorfor runden må vente. Tom = den kan gå.
func jordaHinder(f jordaForhold) string {
	switch {
	case !f.Godtatt:
		return "Oppsettet er ikke godtatt"
	case !f.Egen:
		return "Du har ikke målt selv ennå. Trykk «Mål ping jorda rundt» én gang, så måles det hver dag"
	case f.Pause:
		return "Målingene står på pause"
	case !f.Linja:
		return "Linja svarer ikke"
	case f.AnnenLinje:
		return "Trafikken går en annen vei enn vanlig"
	case f.Fart:
		return "En hastighetstest pågår"
	case f.Kjorer:
		return "En måling pågår"
	}
	return ""
}

// jordaValg er stedene den daglige runden måler: de brukeren valgte sist de trykket på knappen, ellers alle.
func jordaValg(runder []JordaRunde) []string {
	var ut []string
	for i := len(runder) - 1; i >= 0 && ut == nil; i-- {
		if runder[i].Auto {
			continue
		}
		for _, r := range regioner {
			if _, ok := runder[i].Res[r.ID]; ok {
				ut = append(ut, r.ID)
			}
		}
	}
	if len(ut) == 0 {
		for _, r := range regioner {
			ut = append(ut, r.ID)
		}
	}
	return ut
}

// JordaDag er verdien for ett sted én dag: medianen av det som ble målt den dagen.
type JordaDag struct {
	D string  `json:"d"` // dagen, 2026-12-23
	V float64 `json:"v"` // millisekunder
}

// JordaDagSted er tallene for ett sted, dag for dag.
type JordaDagSted struct {
	N     int        `json:"n"`             // dager med måling
	Midt  float64    `json:"midt"`          // vanlig verdi: medianen av dagene
	Uke   float64    `json:"uke,omitempty"` // medianen av de siste sju dagene
	UkeN  int        `json:"uke_n,omitempty"`
	Best  JordaDag   `json:"best"`
	Verst JordaDag   `json:"verst"`
	P     []JordaDag `json:"p"` // alle dagene, eldst først
}

func rund1(v float64) float64 { return math.Round(v*10) / 10 }

// jordaDagTall gjør rundene om til tall dag for dag. Som i tall() er bare runder over samme linje som den siste med.
// dager er antall dager med minst én måling, fra er den første av dem.
func jordaDagTall(runder []JordaRunde, na time.Time) (dager int, fra string, steder map[string]JordaDagSted) {
	steder = map[string]JordaDagSted{}
	if len(runder) == 0 {
		return 0, "", steder
	}
	al := runder[len(runder)-1].AL
	per := map[string]map[string][]float64{} // sted, dag, verdier
	alle := map[string]bool{}
	for _, r := range runder {
		if r.AL != al || r.T <= 0 || r.T > na.Unix()+86400 {
			continue
		}
		d := time.Unix(r.T, 0).In(na.Location()).Format(jordaDagFmt)
		for id, v := range r.Res {
			if _, ok := finnRegion(id); !ok || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				continue
			}
			if per[id] == nil {
				per[id] = map[string][]float64{}
			}
			per[id][d] = append(per[id][d], v)
			alle[d] = true
		}
	}
	for d := range alle {
		if fra == "" || d < fra {
			fra = d
		}
	}
	ukeFra := na.AddDate(0, 0, -(jordaUke - 1)).Format(jordaDagFmt)
	for id, dagene := range per {
		x := JordaDagSted{N: len(dagene), P: make([]JordaDag, 0, len(dagene))}
		for d, v := range dagene {
			x.P = append(x.P, JordaDag{D: d, V: rund1(median(v))})
		}
		sort.Slice(x.P, func(i, j int) bool { return x.P[i].D < x.P[j].D })
		var v, uke []float64
		x.Best, x.Verst = x.P[0], x.P[0]
		for _, p := range x.P {
			v = append(v, p.V)
			if p.D >= ukeFra {
				uke = append(uke, p.V)
			}
			if p.V < x.Best.V {
				x.Best = p
			}
			if p.V >= x.Verst.V { // den nyeste av flere like
				x.Verst = p
			}
		}
		x.Midt = rund1(median(v))
		if len(uke) > 0 {
			x.Uke, x.UkeN = rund1(median(uke)), len(uke)
		}
		steder[id] = x
	}
	return len(alle), fra, steder
}

// jordaBeskjaer holder loggen innenfor taket: ikke eldre enn jordaDager før den nyeste runden, og høyst jordaMaks runder.
func jordaBeskjaer(runder []JordaRunde) []JordaRunde {
	if len(runder) == 0 {
		return runder
	}
	grense := runder[len(runder)-1].T - jordaDager*86400
	ut := runder[:0:0]
	for _, r := range runder {
		if r.T >= grense {
			ut = append(ut, r)
		}
	}
	if n := len(ut) - jordaMaks; n > 0 {
		ut = ut[n:]
	}
	return ut
}

// kopi gir rundene slik de er nå, til utregning utenfor låsen.
func (j *JordaLogg) kopi() []JordaRunde {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]JordaRunde(nil), j.Runder...)
}

// jordaDaglig er hvorfor dagens runde venter, til visningen.
var jordaDaglig struct {
	sync.Mutex
	hinder string
}

func settJordaHinder(h string) (endret bool) {
	jordaDaglig.Lock()
	defer jordaDaglig.Unlock()
	endret = jordaDaglig.hinder != h
	jordaDaglig.hinder = h
	return endret
}

// jordaForholdNaa leser tilstanden. Linja må ha svart på ping de siste sekundene, som for varslene.
func (a *App) jordaForholdNaa(na int64) jordaForhold {
	n := a.maal.naa()
	f := jordaForhold{
		Godtatt:    a.godtatt(),
		Pause:      maalPause.Load(),
		Linja:      !a.maal.utenNett.Load() && !n.Brudd && (n.A > 0 || n.B > 0) && na-n.Tid < 15,
		AnnenLinje: a.annenLinje(),
		Fart:       a.maal.fart.Load(),
	}
	for _, r := range jordaLogg.kopi() {
		if !r.Auto {
			f.Egen = true
			break
		}
	}
	jorda.Lock()
	f.Kjorer = jorda.kjorer
	jorda.Unlock()
	return f
}

// jordaDagligLokke ser hvert minutt om dagens runde skal gå. Klokka leses uten den monotone delen, så dvale og
// en klokke som stilles, blir oppdaget.
func (a *App) jordaDagligLokke(ctx context.Context) {
	forrige := time.Now().Round(0)
	tidligst := forrige.Add(jordaRo)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
		na := time.Now().Round(0)
		if d := na.Sub(forrige); d > 3*time.Minute || d < 0 { // maskinen har sovet, eller klokka er stilt
			tidligst = na.Add(jordaRo)
		}
		forrige = na
		a.mu.Lock()
		av, id, sist := a.cfg.JordaDagligAv, a.cfg.ID, a.cfg.JordaAuto
		a.mu.Unlock()
		if av || !jordaForfalt(na, sist, id) {
			settJordaHinder("")
			continue
		}
		if na.Before(tidligst) {
			continue
		}
		if h := jordaHinder(a.jordaForholdNaa(na.Unix())); h != "" {
			if settJordaHinder(h) {
				log.Println("Jorda rundt: dagens runde venter:", h)
			}
			tidligst = na.Add(jordaVent)
			continue
		}
		if !a.startJordaDaglig(na.Unix()) {
			tidligst = na.Add(jordaVent)
		}
	}
}

// startJordaDaglig tar dagens runde. Tidspunktet lagres før målingen, så en runde som blir avbrutt eller ikke får
// svar, likevel er dagens eneste.
func (a *App) startJordaDaglig(na int64) bool {
	valgt := jordaValg(jordaLogg.kopi())
	jorda.Lock()
	if jorda.kjorer {
		jorda.Unlock()
		return false
	}
	jorda.kjorer, jorda.res = true, map[string]float64{}
	jorda.Unlock()
	a.mu.Lock()
	a.cfg.JordaAuto = na
	a.mu.Unlock()
	a.lagre()
	settJordaHinder("")
	log.Println("Jorda rundt: dagens runde,", len(valgt), "steder")
	a.kjorJorda(valgt, true)
	return true
}

// apiJordaDaglig gir tallene dag for dag og hvordan det står til med den daglige runden.
// Med ?kort=1 kommer bare tilstanden, til bryteren under Innstillinger.
func (a *App) apiJordaDaglig(w http.ResponseWriter, r *http.Request) {
	na := time.Now()
	a.mu.Lock()
	av, id, sist := a.cfg.JordaDagligAv, a.cfg.ID, a.cfg.JordaAuto
	a.mu.Unlock()
	jordaDaglig.Lock()
	hinder := jordaDaglig.hinder
	jordaDaglig.Unlock()
	if av {
		hinder = ""
	}
	ut := map[string]any{"paa": !av, "kl": jordaTid(id, na).Format("15:04"), "sist": sist, "hinder": hinder}
	if r.URL.Query().Get("kort") == "" {
		ut["dager"], ut["fra"], ut["steder"] = jordaDagTall(jordaLogg.kopi(), na)
	}
	svarJSON(w, ut)
}

// apiJordaDagligSett slår den daglige runden av eller på.
func (a *App) apiJordaDagligSett(w http.ResponseWriter, _ *http.Request, b []byte) {
	var in struct {
		Paa *bool `json:"paa"`
	}
	if json.Unmarshal(b, &in) != nil || in.Paa == nil {
		svarJSON(w, map[string]any{"ok": false, "why": "ugyldig"})
		return
	}
	a.mu.Lock()
	a.cfg.JordaDagligAv = !*in.Paa
	a.mu.Unlock()
	a.lagre()
	svarJSON(w, map[string]any{"ok": true})
}
