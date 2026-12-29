package main

// 0.8.7: spol tilbake, bruddvisning, linja fortalt, månedsrapport, uværet over landet og antennens øyne over tid.
// Alt regnes ut på maskinen fra det programmet alt har. Ingenting herfra sendes.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- Spol tilbake og bruddvisning ----------

const spolMaks = 26 * 3600

// SpolPunkt er ett minutt, med bare det tidslinjene viser.
type SpolPunkt struct {
	T  int64   `json:"t"`
	A  float32 `json:"a"`
	X  float32 `json:"x,omitempty"`
	L  float32 `json:"l,omitempty"`
	O  int     `json:"o,omitempty"`
	R  float32 `json:"r,omitempty"`
	RN bool    `json:"rn,omitempty"`
	PP float32 `json:"pp,omitempty"`
	PD float32 `json:"pd,omitempty"`
	DN bool    `json:"dn,omitempty"`
	VS bool    `json:"vs,omitempty"`
}

func innenfor(t, fra, til int64) bool { return t >= fra && t < til }

func (a *App) apiSpol(w http.ResponseWriter, r *http.Request) {
	na := time.Now()
	q := r.URL.Query()
	fra, _ := strconv.ParseInt(q.Get("fra"), 10, 64)
	til, _ := strconv.ParseInt(q.Get("til"), 10, 64)
	if til <= 0 || til > na.Unix() {
		til = na.Unix()
	}
	if fra <= 0 || fra >= til {
		fra = til - 86400
	}
	if til-fra > spolMaks || na.Unix()-fra > 400*86400 {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	punkter := []SpolPunkt{}
	a.lager.hverMinutt(na, fra-fra%60, til, func(m Minutt) {
		punkter = append(punkter, SpolPunkt{T: m.T, A: m.A, X: m.X, L: m.L, O: m.O, R: m.R, RN: m.RN, PP: m.PP, PD: m.PD, DN: m.DN, VS: m.VS})
	})
	brudd := []Brudd{}
	for _, b := range a.lager.alleBrudd(fra - 86400) {
		if b.S < til && b.S+int64(b.D) > fra {
			brudd = append(brudd, b)
		}
	}
	vaer := []Vaer{}
	for _, v := range a.lager.alleVaer(fra - 3600) {
		if v.T < til+3600 {
			vaer = append(vaer, v)
		}
	}
	trafikk := []ForbrukTid{}
	if fraMaskinen(r) { // forbruket er stengt for andre på hjemmenettet, slik som i /api/forbruk
		forbruket.mu.Lock()
		for _, t := range forbruket.Timer {
			if innenfor(t.T, fra-3600, til) {
				trafikk = append(trafikk, t)
			}
		}
		forbruket.mu.Unlock()
	}
	ant := []DishBrudd{}
	if h := a.lokal.status().Hist; h != nil {
		for _, b := range h.Brudd {
			if innenfor(b.S, fra, til) {
				ant = append(ant, b)
			}
		}
	}
	ut := map[string]any{"fra": fra, "til": til, "punkter": punkter, "vaer": vaer, "trafikk": trafikk, "antenne": ant, "land": landet.mellom(fra-3600, til+3600)}
	if fraMaskinen(r) {
		hh := []Hendelse{}
		for _, h := range hendelser.alle() {
			if innenfor(h.T, fra, til) {
				hh = append(hh, h)
			}
		}
		ut["hendelser"] = hh
	} else {
		brudd = utenMerknad(brudd)
	}
	ut["brudd"] = brudd
	svarJSON(w, ut)
}

// ---------- Linja fortalt ----------

var (
	maanednvn = [...]string{"januar", "februar", "mars", "april", "mai", "juni", "juli", "august", "september", "oktober", "november", "desember"}
)

func komma(v float64, des int) string {
	s := strconv.FormatFloat(v, 'f', des, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return strings.Replace(s, ".", ",", 1)
}

// vaerOrd sier hvordan været var, bare når det var noe å si om det.
func vaerOrd(v *Vaer) string {
	if v == nil {
		return ""
	}
	var ord []string
	if v.Sym != nil {
		s := *v.Sym
		switch {
		case strings.Contains(s, "thunder"):
			ord = append(ord, "det tordnet")
		case strings.Contains(s, "sleet"):
			ord = append(ord, "det kom sludd")
		case strings.Contains(s, "snow"):
			ord = append(ord, "det snødde")
		case strings.Contains(s, "rain"):
			ord = append(ord, "det regnet")
		}
	}
	if v.Vind != nil && *v.Vind >= 8 {
		ord = append(ord, "vinden var "+komma(*v.Vind, 0)+" m/s")
	}
	return strings.Join(ord, " og ")
}

func vaerDa(vv []Vaer, t int64) *Vaer {
	var best *Vaer
	for i := range vv {
		if d := vv[i].T - t; d > -3600 && d <= 0 && (best == nil || vv[i].T > best.T) {
			best = &vv[i]
		}
	}
	return best
}

func gigabyte(b float64) string {
	if b >= 1e9 {
		return komma(b/1e9, 1) + " GB"
	}
	return komma(b/1e6, 0) + " MB"
}

type fortellInn struct {
	mm      []Minutt // fra i går kl. 00 og til nå
	brudd   []Brudd
	vaer    []Vaer
	trafikk []ForbrukTid // per time
}

// fortell skriver høyst tre setninger om i går og natta. Tomt når det er målt for lite til å si noe.
func fortell(x fortellInn, na time.Time) []string {
	idag := midnatt(na)
	igaar := idag.AddDate(0, 0, -1)
	fra, til := igaar.Unix(), idag.Unix()
	maalt := 0
	timer := map[int][]float64{}
	for _, m := range x.mm {
		if !innenfor(m.T, fra, til) || m.N == 0 {
			continue
		}
		maalt++
		if m.A > 0 && !m.F {
			t := time.Unix(m.T, 0).In(na.Location()).Hour()
			timer[t] = append(timer[t], float64(m.A))
		}
	}
	if maalt < 180 {
		return nil
	}
	var antall, ute int
	var verst *Brudd
	natt := 0
	for i := range x.brudd {
		b := &x.brudd[i]
		if b.K == "lokal" {
			continue // hjemmenettet, ikke linja
		}
		if b.S >= til {
			natt++
		}
		if innenfor(b.S, fra, til) {
			antall++
			ute += b.D
			if verst == nil || b.D > verst.D {
				verst = b
			}
		}
	}
	dag := "I går, " + ukedager[igaar.Weekday()]
	var s1 string
	switch {
	case antall == 0 && maalt >= 1380:
		s1 = dag + ", var linja oppe hele døgnet, uten et eneste brudd."
	case antall == 0:
		s1 = dag + ", var det ingen brudd i de " + strconv.Itoa(max(1, (maalt+30)/60)) + " timene programmet målte."
	case antall == 1:
		s1 = dag + ", var det ett brudd på " + varselVarighet(ute) + "."
	default:
		s1 = fmt.Sprintf("%s, var det %d brudd, til sammen %s.", dag, antall, varselVarighet(ute))
	}
	var s2 string
	if verst != nil {
		s2 = "Det kom kl. "
		if antall > 1 {
			s2 = "Det lengste varte i " + varselVarighet(verst.D) + " og kom kl. "
		}
		s2 += time.Unix(verst.S, 0).In(na.Location()).Format("15:04")
		if t := varselAarsak[verst.K]; t != "" {
			s2 += ". Trolig årsak: " + t
		}
		if v := vaerOrd(vaerDa(x.vaer, verst.S)); v != "" {
			s2 += ". Da var det slik ute: " + v
		}
		s2 += "."
	} else {
		best, treg := -1, -1
		var pb, pt float64
		for t := range 24 {
			if len(timer[t]) < 20 {
				continue
			}
			p := median(timer[t])
			if best < 0 || p < pb {
				best, pb = t, p
			}
			if treg < 0 || p > pt {
				treg, pt = t, p
			}
		}
		if best >= 0 && pt-pb >= 3 {
			s2 = fmt.Sprintf("Nettet svarte raskest i timen fra kl. %02d (%s ms) og tregest fra kl. %02d (%s ms).", best, komma(pb, 0), treg, komma(pt, 0))
		} else if best >= 0 {
			s2 = "Det svarte jevnt hele dagen, på rundt " + komma(pb, 0) + " ms."
		}
	}
	var ned, mest float64
	mestT := -1
	for _, t := range x.trafikk {
		if innenfor(t.T, fra, til) {
			ned += t.Ned
			if t.Ned > mest {
				mest, mestT = t.Ned, time.Unix(t.T, 0).In(na.Location()).Hour()
			}
		}
	}
	var s3 string
	if ned >= 1e8 {
		s3 = fmt.Sprintf("Dere lastet ned %s, mest mellom kl. %02d og %02d", gigabyte(ned), mestT, (mestT+1)%24)
	}
	naa := "siden midnatt har det vært rolig"
	if natt == 1 {
		naa = "siden midnatt har det vært ett brudd"
	} else if natt > 1 {
		naa = "siden midnatt har det vært " + strconv.Itoa(natt) + " brudd"
	}
	if s3 != "" {
		s3 += ", og " + naa + "."
	} else {
		s3 = strings.ToUpper(naa[:1]) + naa[1:] + "."
	}
	ut := []string{s1}
	if s2 != "" {
		ut = append(ut, s2)
	}
	return append(ut, s3)
}

func (a *App) apiFortelling(w http.ResponseWriter, r *http.Request) {
	na := time.Now()
	fra := midnatt(na).AddDate(0, 0, -1).Unix()
	var timer []ForbrukTid
	if fraMaskinen(r) {
		forbruket.mu.Lock()
		timer = slices.Clone(forbruket.Timer)
		forbruket.mu.Unlock()
	}
	ss := fortell(fortellInn{a.lager.minutter(fra), a.lager.alleBrudd(fra), a.lager.alleVaer(fra - 3600), timer}, na)
	if ss == nil {
		ss = []string{}
	}
	svarJSON(w, map[string]any{"setninger": ss, "dag": midnatt(na).Unix()})
}

// ---------- Månedsrapport ----------

// Maaned er én kalendermåned i tall.
type Maaned struct {
	M     string      `json:"m"`
	Navn  string      `json:"navn"`
	Sum   HistSum     `json:"sum"`
	Dager []HistPunkt `json:"dager"` // hver dag i måneden, også de uten målinger
	Verst *HistPunkt  `json:"verst,omitempty"`
	Kost  []Kostnad   `json:"kost"` // tiden uten nett etter årsak, den dyreste først (0.9.13)
}

func (l *Lager) maaned(m, na time.Time) *Maaned {
	fra := time.Date(m.Year(), m.Month(), 1, 0, 0, 0, 0, na.Location())
	til := fra.AddDate(0, 1, 0)
	slutt := min(til.Unix(), na.Unix())
	x := &Maaned{M: fra.Format("2006-01"), Navn: maanednvn[fra.Month()-1] + " " + strconv.Itoa(fra.Year()), Dager: []HistPunkt{}}
	var alt samling
	var mm maalt
	for d := fra; d.Unix() < slutt; d = d.AddDate(0, 0, 1) {
		var dag samling
		s := l.dag(d, na)
		for t := range s.timer {
			if s.timer[t].min > 0 {
				dag.slaaSammen(&s.timer[t])
				ts := time.Date(d.Year(), d.Month(), d.Day(), t, 0, 0, 0, d.Location()).Unix()
				mm.legg(ts, ts+3600, 0)
			}
		}
		alt.slaaSammen(&dag)
		p := punkt(d.Unix(), &dag)
		x.Dager = append(x.Dager, p)
		if p.Ute > 0 && (x.Verst == nil || p.Ute > x.Verst.Ute) {
			v := p
			x.Verst = &v
		}
	}
	bb := l.alleBrudd(fra.Unix())
	x.Sum = summer(&alt, slutt-fra.Unix(), bb, l.alleFart(fra.Unix()), fra.Unix(), slutt, mm)
	x.Kost = kostnader(bb, fra.Unix(), slutt)
	return x
}

var reMaaned = regexp.MustCompile(`^20[0-9]{2}-(0[1-9]|1[0-2])$`)

func (a *App) apiMaaned(w http.ResponseWriter, r *http.Request) {
	na := time.Now()
	m := time.Date(na.Year(), na.Month(), 1, 0, 0, 0, 0, na.Location())
	if q := r.URL.Query().Get("m"); reMaaned.MatchString(q) {
		if t, err := time.ParseInLocation("2006-01", q, na.Location()); err == nil && !t.After(m) && t.After(m.AddDate(-2, 0, 0)) {
			m = t
		}
	}
	svarJSON(w, map[string]any{"naa": a.lager.maaned(m, na), "for": a.lager.maaned(m.AddDate(0, -1, 0), na), "forste": a.lager.forsteMaaling()})
}

// ---------- Uværet over landet ----------

// LandFylke er ett fylke i ett øyeblikk. Nettsiden gir bare fylker der minst tre måler.
type LandFylke struct {
	Navn  string `json:"navn"`
	Av    int    `json:"av"`
	Brudd int    `json:"brudd"`
	Vaer  string `json:"vaer,omitempty"`
}

type LandBilde struct {
	T int64       `json:"t"`
	F []LandFylke `json:"f"`
}

const (
	landAlder = 48 * 3600
	landHvert = 20 * 60
)

// Landet samler områderadaren fra nettsiden, så man kan se været flytte seg. Bare det som alt følger med i svaret
// når programmet sender målinger: ingenting hentes i tillegg.
type Landet struct {
	mu  sync.Mutex
	fil string
	l   []LandBilde
}

var landet = &Landet{}

func lesFil(fil string, v any) {
	lesJSON(fil, 8<<20, v)
}

func (x *Landet) last(fil string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.fil = fil
	lesFil(fil, &x.l)
}

func (x *Landet) toem() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.l = nil
}

var landVaer = map[string]bool{"": true, "tort": true, "vind": true, "regn": true, "sno": true}

// nytt tar imot «sammen» fra nettsiden og legger til et bilde når det er gått en stund siden forrige.
func (x *Landet) nytt(sammen json.RawMessage, na int64) {
	var s struct {
		Radar struct {
			Laget  int64       `json:"laget"`
			Fylker []LandFylke `json:"fylker"`
		} `json:"radar"`
	}
	if json.Unmarshal(sammen, &s) != nil || len(s.Radar.Fylker) == 0 || len(s.Radar.Fylker) > 20 {
		return
	}
	t := s.Radar.Laget
	if t < na-7200 || t > na+300 {
		t = na
	}
	b := LandBilde{T: t}
	for _, f := range s.Radar.Fylker {
		f.Navn = rensTekst(f.Navn, 30)
		if f.Navn != "" && f.Av >= 0 && f.Brudd >= 0 && f.Brudd <= f.Av && landVaer[f.Vaer] {
			b.F = append(b.F, f)
		}
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if n := len(x.l); len(b.F) == 0 || n > 0 && t < x.l[n-1].T+landHvert {
		return
	}
	x.l = append(x.l, b)
	for len(x.l) > 0 && x.l[0].T < na-landAlder {
		x.l = x.l[1:]
	}
	if x.fil != "" {
		if d, err := json.Marshal(x.l); err == nil {
			skrivTrygt(x.fil, d)
		}
	}
}

func (x *Landet) mellom(fra, til int64) []LandBilde {
	x.mu.Lock()
	defer x.mu.Unlock()
	ut := []LandBilde{}
	for _, b := range x.l {
		if innenfor(b.T, fra, til) {
			ut = append(ut, b)
		}
	}
	return ut
}

func (a *App) apiLandet(w http.ResponseWriter, _ *http.Request) {
	na := time.Now().Unix()
	svarJSON(w, map[string]any{"bilder": landet.mellom(na-landAlder, na+600)})
}

// ---------- Antennens øyne over tid ----------

// HimmelDag er hindringskartet slik det sto sist en dag.
type HimmelDag struct {
	Dag string `json:"dag"`
	R   int    `json:"r"`
	C   int    `json:"c"`
	D   []byte `json:"d"` // som Himmel.D: 0 = ikke målt, 1 til 101 = andel fri sikt
}

const (
	himmelDaglig = 14 // så mange dager beholdes hver dag, eldre beholdes én per uke
	himmelUker   = 26
)

type HimmelHist struct {
	mu     sync.Mutex
	fil    string
	l      []HimmelDag
	skrevt int64
}

var himmelHist = &HimmelHist{}

func (x *HimmelHist) last(fil string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.fil = fil
	lesFil(fil, &x.l)
	x.l = slices.DeleteFunc(x.l, func(h HimmelDag) bool { return h.R < 8 || h.C < 8 || h.R > himmelMaks || len(h.D) != h.R*h.C })
}

func (x *HimmelHist) toem() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.l = nil
}

// maalt tar vare på dagens kart, og tynner ut de gamle. Fila skrives høyst hver sjette time, og når dagen er ny.
func (x *HimmelHist) maalt(h *Himmel, t time.Time) {
	if h == nil || len(h.D) == 0 {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	ny := HimmelDag{t.Format("2006-01-02"), h.R, h.C, slices.Clone(h.D)}
	n := len(x.l)
	nyDag := n == 0 || x.l[n-1].Dag != ny.Dag
	if nyDag {
		x.l = append(x.l, ny)
	} else {
		x.l[n-1] = ny
	}
	if !nyDag && t.Unix()-x.skrevt < 6*3600 {
		return
	}
	x.l = himmelTynn(x.l, t)
	x.skrevt = t.Unix()
	if x.fil != "" {
		if b, err := json.Marshal(x.l); err == nil {
			skrivTrygt(x.fil, b)
		}
	}
}

func himmelTynn(l []HimmelDag, t time.Time) (ut []HimmelDag) {
	sett := map[string]bool{}
	for _, h := range l {
		d, err := time.ParseInLocation("2006-01-02", h.Dag, t.Location())
		if err != nil || t.Sub(d) > himmelUker*7*24*time.Hour {
			continue
		}
		if t.Sub(d) > himmelDaglig*24*time.Hour {
			aar, uke := d.ISOWeek()
			k := fmt.Sprint(aar, "-", uke)
			if sett[k] {
				continue
			}
			sett[k] = true
		}
		ut = append(ut, h)
	}
	return ut
}

// himmelTall teller rutene: hvor stor del av himmelen som er målt, og hvor stor del av det målte som er hindret.
func himmelTall(d []byte) (maalt, hindret float64) {
	var m, h int
	for _, v := range d {
		if v > 0 {
			m++
			if v <= 50 {
				h++
			}
		}
	}
	if m == 0 {
		return 0, 0
	}
	return en(100 * float64(m) / float64(len(d))), to(100 * float64(h) / float64(m))
}

func (a *App) apiHimmelDager(w http.ResponseWriter, r *http.Request) {
	himmelHist.mu.Lock()
	defer himmelHist.mu.Unlock()
	if q := r.URL.Query().Get("d"); q != "" {
		for _, h := range himmelHist.l {
			if h.Dag == q {
				svarJSON(w, map[string]any{"r": h.R, "c": h.C, "d": intListe(h.D)})
				return
			}
		}
		svarJSON(w, map[string]any{"r": 0})
		return
	}
	dager := []map[string]any{}
	for _, h := range himmelHist.l {
		m, hi := himmelTall(h.D)
		dager = append(dager, map[string]any{"d": h.Dag, "maalt": m, "hindret": hi})
	}
	svarJSON(w, map[string]any{"dager": dager})
}

// ---------- Programvarevakt: si fra når dommen er klar ----------

func swFerdigLogg(for_, etter []Programvare, na int64) (ut []Hendelse) {
	for i := range etter {
		if i < len(for_) && for_[i].Sw == etter[i].Sw && !for_[i].Ferdig && etter[i].Ferdig && etter[i].Nivaa != "" {
			t := map[string]string{"bedre": "Linja ble bedre etter ny programvare", "verre": "Linja ble dårligere etter ny programvare"}[etter[i].Nivaa]
			if t == "" {
				t = "Ny programvare ga ingen merkbar forskjell"
			}
			ut = append(ut, Hendelse{T: na, Gruppe: "antenne", Tittel: t, Tekst: "Versjon " + etter[i].Sw + ", målt uka før og uka etter. " + etter[i].Dom, Slag: "sw_dom"})
		}
	}
	return ut
}

// start087 leser filene fra forrige kjøring.
func (a *App) start087() {
	landet.last(filepath.Join(a.dir, "landet.json"))
	himmelHist.last(filepath.Join(a.dir, "himmel.json"))
	a.startJorda(filepath.Join(a.dir, "jorda.json"))
}
