package main

// Historikk og statistikk over tid: siste time til siste år, med mulighet til å bla bakover.
// Alt regnes ut på maskinen fra minuttmålingene (dagfilene i data/maal), og ingenting sendes noe sted.

import (
	"encoding/json"
	"math"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

const histMaks = 501 // ping samles i ruter på 1 ms, 0 til 500 ms og over

// samling er tallene for en tidsrute. Samlinger kan slås sammen, så en måned og et år regnes likt.
type samling struct {
	min     int // minutter med målinger
	kval    int // minutter som teller i ping, jitter og tap (ikke de der hastighetstesten gikk)
	ute     int // sekunder med brudd
	hakk    int
	pinger  int
	jitter  float64
	tap     float64
	pingSum float64
	pingN   int
	lav     float64
	hoy     float64
	hist    [histMaks]uint32
}

func (s *samling) leggTil(m Minutt) {
	s.min++
	s.ute += m.O
	s.hakk += m.K
	s.pinger += m.N
	if m.F { // vår egen hastighetstest fylte linja: brudd og målt tid teller, svartidene gjør ikke
		return
	}
	s.kval++
	s.jitter += float64(m.J)
	s.tap += float64(m.L)
	p, n := 0.0, 0
	for _, v := range [2]float32{m.A, m.B} {
		if v > 0 {
			p += float64(v)
			n++
		}
	}
	if n == 0 {
		return
	}
	p /= float64(n)
	s.pingSum += p
	s.pingN++
	s.hist[min(int(p+0.5), histMaks-1)]++
	lav, hoy := float64(m.Mi), float64(m.X)
	if lav <= 0 {
		lav = p
	}
	if hoy <= 0 {
		hoy = p
	}
	if s.lav == 0 || lav < s.lav {
		s.lav = lav
	}
	s.hoy = math.Max(s.hoy, hoy)
}

func (s *samling) slaaSammen(o *samling) {
	s.min += o.min
	s.kval += o.kval
	s.ute += o.ute
	s.hakk += o.hakk
	s.pinger += o.pinger
	s.jitter += o.jitter
	s.tap += o.tap
	s.pingSum += o.pingSum
	s.pingN += o.pingN
	if o.lav > 0 && (s.lav == 0 || o.lav < s.lav) {
		s.lav = o.lav
	}
	s.hoy = math.Max(s.hoy, o.hoy)
	for i, v := range o.hist {
		s.hist[i] += v
	}
}

// persentil leser verdien der andelen q av minuttene ligger under, til nærmeste millisekund.
func (s *samling) persentil(q float64) float64 {
	if s.pingN == 0 {
		return 0
	}
	grense, sum := q*float64(s.pingN), 0.0
	for i, v := range s.hist {
		sum += float64(v)
		if sum >= grense && v > 0 {
			return float64(i)
		}
	}
	return histMaks - 1
}

func en(v float64) float64 { return math.Round(v*10) / 10 }
func to(v float64) float64 { return math.Round(v*100) / 100 }

// HistPunkt er én søyle eller ett punkt i grafene.
type HistPunkt struct {
	T      int64   `json:"t"`
	Min    int     `json:"min"` // minutter målt. 0 = programmet målte ikke
	Ping   float64 `json:"ping,omitempty"`
	Lav    float64 `json:"lav,omitempty"`
	Hoy    float64 `json:"hoy,omitempty"`
	Jitter float64 `json:"jitter,omitempty"`
	Tap    float64 `json:"tap,omitempty"`
	Ute    int     `json:"ute,omitempty"`
	Ned    float64 `json:"ned,omitempty"`
	Opp    float64 `json:"opp,omitempty"`
}

// HistSum er nøkkeltallene for hele perioden.
type HistSum struct {
	Min      int     `json:"min"`
	Dekning  float64 `json:"dekning"` // hvor stor del av perioden som er målt, prosent
	Oppe     float64 `json:"oppetid"` // prosent av målt tid uten brudd
	Ute      int     `json:"ute"`
	Brudd    int     `json:"brudd"`
	Lengste  int     `json:"lengste"`
	Rolig    int64   `json:"rolig"` // lengste strekk uten brudd, sekunder
	Hakk     int     `json:"hakk"`
	Pinger   int     `json:"pinger"`
	Ping     float64 `json:"ping"` // typisk (median)
	Snitt    float64 `json:"snitt"`
	P95      float64 `json:"p95"`
	P99      float64 `json:"p99"`
	Lav      float64 `json:"lav"`
	Hoy      float64 `json:"hoy"`
	Jitter   float64 `json:"jitter"`
	Tap      float64 `json:"tap"`
	Tester   int     `json:"tester"`
	Ned      float64 `json:"ned"`
	Opp      float64 `json:"opp"`
	NedMaks  float64 `json:"ned_maks"`
	OppMaks  float64 `json:"opp_maks"`
	LastetMB float64 `json:"test_mb"`
}

// Historikk er svaret til oversikten.
type Historikk struct {
	Periode  string         `json:"periode"`
	Fra      int64          `json:"fra"`
	Til      int64          `json:"til"`
	Rute     int64          `json:"rute"` // sekunder per punkt
	Forste   int64          `json:"forste"`
	Punkter  []HistPunkt    `json:"punkter"`
	Sum      HistSum        `json:"sum"`
	For      *HistSum       `json:"for,omitempty"` // perioden før, til sammenligning
	Timer    []HistPunkt    `json:"timer"`         // døgnrytmen: T er klokketimen 0-23
	Ukedager []HistPunkt    `json:"ukedager"`      // T er 0 = mandag
	Dager    []HistPunkt    `json:"dager"`         // hver dag med målinger i perioden
	Fordelig []int          `json:"fordeling"`     // minutter med ping under 20, 40, 60, 100, 200 og over
	Aarsaker map[string]int `json:"aarsaker"`
}

var histPerioder = map[string]struct {
	lengde time.Duration
	rute   int64
}{
	"1t":  {time.Hour, 60},
	"24t": {24 * time.Hour, 300},
	"7d":  {7 * 24 * time.Hour, 1800},
	"30d": {30 * 24 * time.Hour, 7200},
	"6m":  {183 * 24 * time.Hour, 86400},
	"1aa": {365 * 24 * time.Hour, 86400},
}

// dagSamling er én dag, delt på klokketimer. Dager som er ferdige endres ikke, så de regnes bare ut én gang.
type dagSamling struct{ timer [24]samling }

var histMinne = struct {
	sync.Mutex
	dager map[string]*dagSamling
}{dager: map[string]*dagSamling{}}

var tomDag = &dagSamling{}

func (l *Lager) dag(d, naa time.Time) *dagSamling {
	navn := l.dagFil(d)
	ferdig := d.AddDate(0, 0, 1).Before(naa.Add(-time.Hour))
	histMinne.Lock()
	defer histMinne.Unlock()
	if x, ok := histMinne.dager[navn]; ok && ferdig {
		return x
	}
	if !ferdig {
		l.skrivVentende()
	}
	x := &dagSamling{}
	lesLinjer(navn, func(b []byte) {
		var m Minutt
		if json.Unmarshal(b, &m) == nil && m.T > 0 && !m.AL && !annetSted(m.T) {
			x.timer[time.Unix(m.T, 0).Hour()].leggTil(m)
		}
	})
	if ferdig {
		tom := true
		for i := range x.timer {
			tom = tom && x.timer[i].min == 0
		}
		if tom {
			return tomDag // dager uten målinger huskes ikke, så de ikke kan fylle minnet
		}
		histMinne.dager[navn] = x
	}
	return x
}

// glemHistorikk tømmer mellomlageret når brukeren sletter dataene sine.
func glemHistorikk() {
	histMinne.Lock()
	histMinne.dager = map[string]*dagSamling{}
	histMinne.Unlock()
	dagMinne.Lock()
	dagMinne.dager = map[string]Dag{}
	dagMinne.Unlock()
}

func midnatt(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// maalt er tidsrommene det faktisk ble målt i, i stigende rekkefølge.
type maalt [][2]int64

// legg føyer til et målt tidsrom. Ligger det høyst glippe sekunder etter det forrige, regnes de som ett.
func (m *maalt) legg(fra, til, glippe int64) {
	if n := len(*m); n > 0 && fra-(*m)[n-1][1] <= glippe {
		(*m)[n-1][1] = max((*m)[n-1][1], til)
		return
	}
	*m = append(*m, [2]int64{fra, til})
}

const roligGlippe = 5 * 60 // så lenge kan det mangle målinger uten at strekket regnes som brutt

// lengsteRolig er det lengste sammenhengende strekket som ble målt uten brudd. Tid programmet ikke målte
// (maskinen av, pause, reservelinje), teller ikke: der vet vi ikke hvordan linja var.
func lengsteRolig(mm maalt, brudd []Brudd, fra, til int64) (lengst int64) {
	bb := append([]Brudd(nil), brudd...)
	sort.Slice(bb, func(i, j int) bool { return bb[i].S < bb[j].S })
	for _, x := range mm {
		a, b := max(x[0], fra), min(x[1], til)
		for _, br := range bb {
			slutt := br.S + int64(br.D)
			if slutt <= a || br.S >= b {
				continue
			}
			lengst = max(lengst, br.S-a)
			a = max(a, slutt)
		}
		lengst = max(lengst, b-a)
	}
	return lengst
}

func summer(s *samling, sekunder int64, brudd []Brudd, fart []Fart, fra, til int64, mm maalt) HistSum {
	u := HistSum{Min: s.min, Ute: s.ute, Hakk: s.hakk, Pinger: s.pinger,
		Ping: s.persentil(0.5), P95: s.persentil(0.95), P99: s.persentil(0.99), Lav: en(s.lav), Hoy: en(s.hoy)}
	if sekunder > 0 {
		u.Dekning = en(math.Min(100, float64(s.min*60)/float64(sekunder)*100))
	}
	if s.min > 0 {
		u.Oppe = oppetidPst(float64(s.ute), float64(s.min*60))
		u.Jitter = en(s.jitter / float64(max(s.kval, 1)))
		u.Tap = to(s.tap / float64(max(s.kval, 1)))
	}
	if s.pingN > 0 {
		u.Snitt = en(s.pingSum / float64(s.pingN))
	}
	for _, b := range brudd {
		if b.S < fra || b.S >= til {
			continue // også brudd i hjemmenettet telles: nedetiden og oppetiden regner dem med
		}
		u.Brudd++
		u.Lengste = max(u.Lengste, b.D)
	}
	u.Rolig = lengsteRolig(mm, brudd, fra, til)
	var ned, opp []float64 // vanlig fart er midten av testene, som ellers i programmet. Én treg test skal ikke trekke den ned
	for _, f := range fart {
		if f.T < fra || f.T >= til || f.AL {
			continue
		}
		u.Tester++
		ned, opp = append(ned, float64(f.Ned)), append(opp, float64(f.Opp))
		u.NedMaks = math.Max(u.NedMaks, float64(f.Ned))
		u.OppMaks = math.Max(u.OppMaks, float64(f.Opp))
		u.LastetMB += float64(f.MB)
	}
	if u.Tester > 0 {
		u.Ned, u.Opp = en(median(ned)), en(median(opp))
	}
	u.NedMaks, u.OppMaks, u.LastetMB = en(u.NedMaks), en(u.OppMaks), math.Round(u.LastetMB)
	return u
}

func punkt(t int64, s *samling) HistPunkt {
	p := HistPunkt{T: t, Min: s.min}
	if s.min == 0 {
		return p
	}
	p.Ping, p.Lav, p.Hoy = s.persentil(0.5), en(s.lav), en(s.hoy)
	p.Jitter, p.Tap, p.Ute = en(s.jitter/float64(max(s.kval, 1))), to(s.tap/float64(max(s.kval, 1))), s.ute
	return p
}

// hverMinutt går gjennom målingene i [fra, til): fra minnet når det rekker, ellers fra dagfilene.
func (l *Lager) hverMinutt(naa time.Time, fra, til int64, f func(Minutt)) {
	bruk := func(m Minutt) {
		if m.T >= fra && m.T < til {
			f(m)
		}
	}
	if naa.Unix()-fra < (minnetDager-1)*86400 {
		for _, m := range l.minutter(fra) {
			bruk(m)
		}
		return
	}
	l.skrivVentende()
	for d := midnatt(time.Unix(fra, 0)); d.Unix() < til; d = d.AddDate(0, 0, 1) {
		lesLinjer(l.dagFil(d), func(b []byte) {
			var m Minutt
			if json.Unmarshal(b, &m) == nil && !m.AL && !annetSted(m.T) {
				bruk(m)
			}
		})
	}
}

// historikk regner ut perioden som slutter n perioder tilbake i tid.
func (l *Lager) historikk(periode string, n int, naa time.Time) *Historikk {
	def, ok := histPerioder[periode]
	if !ok {
		periode, def = "24t", histPerioder["24t"]
	}
	lengde := int64(def.lengde / time.Second)
	til := naa.Unix() - int64(n)*lengde
	fra := til - lengde
	h := &Historikk{Periode: periode, Rute: def.rute, Aarsaker: map[string]int{}, Fordelig: make([]int, 6), Forste: l.forsteMaaling()}
	if def.rute >= 86400 {
		til = midnatt(time.Unix(til, 0)).AddDate(0, 0, 1).Unix()
		fra = midnatt(time.Unix(til-lengde+43200, 0)).Unix()
	} else {
		til = (til/def.rute + 1) * def.rute
		fra = til - lengde
	}
	h.Fra, h.Til = fra, til
	brudd, fart := l.alleBrudd(0), l.alleFart(0)

	var alt, forrige samling
	var maaltNaa, maaltFor maalt // når det ble målt, til «lengste strekk uten brudd»
	timeStart := func(d time.Time, t int) int64 {
		return time.Date(d.Year(), d.Month(), d.Day(), t, 0, 0, 0, d.Location()).Unix()
	}
	var timer [24]samling
	var uke [7]samling
	dager := map[int64]*samling{}
	ruter := map[int64]*samling{}
	hent := func(m map[int64]*samling, k int64) *samling {
		if m[k] == nil {
			m[k] = &samling{}
		}
		return m[k]
	}
	legg := func(dagStart time.Time, time_ int, s *samling) {
		alt.slaaSammen(s)
		timer[time_].slaaSammen(s)
		uke[(int(dagStart.Weekday())+6)%7].slaaSammen(s)
		hent(dager, dagStart.Unix()).slaaSammen(s)
	}

	if def.rute >= 86400 {
		for d := midnatt(time.Unix(fra, 0)); d.Unix() < til; d = d.AddDate(0, 0, 1) {
			x := l.dag(d, naa)
			for t := range x.timer {
				if x.timer[t].min > 0 {
					legg(d, t, &x.timer[t])
					hent(ruter, d.Unix()).slaaSammen(&x.timer[t])
					maaltNaa.legg(timeStart(d, t), timeStart(d, t)+3600, 0) // de lange periodene kjenner bare timene
				}
			}
		}
		for d := midnatt(time.Unix(fra-lengde+43200, 0)); d.Unix() < fra; d = d.AddDate(0, 0, 1) {
			x := l.dag(d, naa)
			for t := range x.timer {
				forrige.slaaSammen(&x.timer[t])
				if x.timer[t].min > 0 {
					maaltFor.legg(timeStart(d, t), timeStart(d, t)+3600, 0)
				}
			}
		}
	} else {
		l.hverMinutt(naa, fra, til, func(m Minutt) {
			// Minuttet legges rett inn i hver samling. Å slå sammen samlinger koster 501 ruter hver gang, og
			// 30 dager er 43 000 minutter.
			t := time.Unix(m.T, 0)
			d := midnatt(t)
			alt.leggTil(m)
			timer[t.Hour()].leggTil(m)
			uke[(int(d.Weekday())+6)%7].leggTil(m)
			hent(dager, d.Unix()).leggTil(m)
			hent(ruter, m.T/def.rute*def.rute).leggTil(m)
			maaltNaa.legg(m.T, m.T+60, roligGlippe)
		})
		l.hverMinutt(naa, fra-lengde, fra, func(m Minutt) {
			forrige.leggTil(m)
			maaltFor.legg(m.T, m.T+60, roligGlippe)
		})
	}

	// Alle ruter tas med, også de uten målinger, så hullene synes.
	for t := fra; t < til; {
		s := ruter[t]
		if s == nil {
			s = &samling{}
		}
		p := punkt(t, s)
		neste := t + def.rute
		if def.rute >= 86400 {
			neste = time.Unix(t, 0).AddDate(0, 0, 1).Unix() // sommertid: et døgn er ikke alltid 24 timer
		}
		var ned, opp float64
		k := 0.0
		for _, f := range fart {
			if f.T >= t && f.T < neste && !f.AL { // som i summer: tester over reservelinja holdes utenfor
				ned, opp, k = ned+float64(f.Ned), opp+float64(f.Opp), k+1
			}
		}
		if k > 0 {
			p.Ned, p.Opp = en(ned/k), en(opp/k)
		}
		h.Punkter = append(h.Punkter, p)
		t = neste
	}
	h.Sum = summer(&alt, min(til, naa.Unix())-fra, brudd, fart, fra, min(til, naa.Unix()), maaltNaa)
	if forrige.min > 0 {
		f := summer(&forrige, lengde, brudd, fart, fra-lengde, fra, maaltFor)
		h.For = &f
	}
	for i := range timer {
		h.Timer = append(h.Timer, punkt(int64(i), &timer[i]))
	}
	for i := range uke {
		h.Ukedager = append(h.Ukedager, punkt(int64(i), &uke[i]))
	}
	for t, s := range dager {
		h.Dager = append(h.Dager, punkt(t, s))
	}
	sort.Slice(h.Dager, func(i, j int) bool { return h.Dager[i].T < h.Dager[j].T })
	for i, v := range alt.hist {
		g := 5
		for j, grense := range []int{20, 40, 60, 100, 200} {
			if i < grense {
				g = j
				break
			}
		}
		h.Fordelig[g] += int(v)
	}
	for _, b := range brudd {
		if b.S >= fra && b.S < til {
			k := b.K
			if k == "" {
				k = "ukjent"
			}
			h.Aarsaker[k]++
		}
	}
	return h
}

// forsteMaaling er starten på den eldste dagfila, så oversikten vet hvor langt tilbake det går an å bla.
func (l *Lager) forsteMaaling() int64 {
	navn, _ := filepath.Glob(filepath.Join(l.dir, "maal", "????-??-??.jsonl"))
	sort.Strings(navn)
	for _, p := range navn {
		var forste int64
		lesLinjer(p, func(b []byte) {
			var m Minutt
			if forste == 0 && json.Unmarshal(b, &m) == nil {
				forste = m.T
			}
		})
		if forste > 0 {
			return forste
		}
	}
	return 0
}

func (a *App) apiHistorikk(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.URL.Query().Get("n"))
	if err != nil || n < 0 || n > 9000 {
		n = 0
	}
	svarJSON(w, a.lager.historikk(r.URL.Query().Get("p"), n, time.Now()))
}
