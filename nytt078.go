package main

// 0.7.8: snøregnskap, kabelhelse, stormlogg, programvarevakt og «Var det bare meg?».
//
// Alt regnes ut på maskinen fra det programmet alt måler. Det eneste som kommer utenfra, er farevarslene fra
// Meteorologisk institutt og svaret serveren alt gir om hvor mange andre som har hatt brudd den siste timen.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// KabelDag er farten på kabelen mellom antennen og ruteren ett døgn, slik antennen oppgir den.
type KabelDag struct {
	D     string `json:"d"`
	Min   int    `json:"min"`
	Maks  int    `json:"maks"`
	Skift int    `json:"skift"` // så mange ganger farten endret seg
}

// Programvare er én versjon i antennen, og hvordan linja var uka før og uka etter at den kom.
type Programvare struct {
	Sw     string     `json:"sw"`
	Fra    int64      `json:"fra"` // 0: den sto der alt da programmet begynte å følge med
	For    *LinjeTall `json:"for,omitempty"`
	Etter  *LinjeTall `json:"etter,omitempty"`
	Dom    string     `json:"dom,omitempty"`
	Nivaa  string     `json:"nivaa,omitempty"` // bedre, verre eller likt
	Ferdig bool       `json:"ferdig,omitempty"`
}

// Storm er ett farevarsel som har vært i kraft der antennen står, og hvordan linja klarte seg.
type Storm struct {
	Hendelse string     `json:"hendelse"`
	Navn     string     `json:"navn"`
	Niva     int        `json:"niva"`
	Start    int64      `json:"start"`
	Slutt    int64      `json:"slutt"`
	Tall     *LinjeTall `json:"tall,omitempty"`
	For      *LinjeTall `json:"for,omitempty"` // døgnet før
	Vind     float64    `json:"vind,omitempty"`
	Nedbor   float64    `json:"nedbor,omitempty"`
	Ferdig   bool       `json:"ferdig,omitempty"`
}

// LinjeTall er linja i et tidsrom. Brudd i hjemmenettet er holdt utenfor: de sier ingenting om været eller antennen.
type LinjeTall struct {
	Min    int     `json:"min"`
	Ping   float64 `json:"ping"`
	Jitter float64 `json:"jitter"`
	Tap    float64 `json:"tap"`
	Brudd  int     `json:"brudd"`
	Ute    int     `json:"ute"` // sekunder
}

const (
	kabelDager   = 400
	stormMaks    = 100
	swMaks       = 40
	swVindu      = 7 * 86400
	swMinst      = 24 * 60 // minutter som må være målt på hver side før versjonene sammenlignes
	kabelVeksler = 3       // så mange fartsskifter på en uke er ikke vanlig
)

type Innsikt struct {
	mu    sync.Mutex
	fil   string
	Kabel []KabelDag    `json:"kabel"`
	Sw    []Programvare `json:"sw"`
	Trykk string        `json:"trykk,omitempty"` // antennen tallene gjelder, se antenner.go
	Storm []Storm       `json:"storm"`
	Gps   []GpsTime     `json:"gps"`           // se nytt079.go
	Retn  []Programvare `json:"retn"`          // hver gang antennen er justert: Sw er avviket fra det ideelle
	Pek   *Pek          `json:"pek,omitempty"` // retningen antennen sto i sist
	sist  int           // forrige fart på kabelen

	nyPek      *Pek // ny retning som ikke har stått lenge nok ennå
	nyPekFra   int64
	monstre    MonsterSvar
	monsterTid int64
}

var innsikt = &Innsikt{}

func (x *Innsikt) last(fil string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.fil = fil
	lesJSON(fil, 1<<20, x)
}

// lagre kalles med låsen holdt.
func (x *Innsikt) lagre() {
	if x.fil == "" {
		return
	}
	if b, err := json.Marshal(x); err == nil {
		skrivTrygt(x.fil, b)
	}
}

func (x *Innsikt) toem() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.Kabel, x.Sw, x.Storm, x.sist = nil, nil, nil, 0
	x.Gps, x.Retn, x.Pek, x.nyPek, x.monstre, x.monsterTid = nil, nil, nil, nil, MonsterSvar{}, 0
	x.Trykk = "" // nøkkelen avtrykket ble laget med, er også slettet
	if x.fil != "" {
		os.Remove(x.fil)
	}
}

// ---------- Tall for et tidsrom ----------

func linjeTall(mm []Minutt, bb []Brudd, fra, til int64) *LinjeTall {
	l := &LinjeTall{}
	var ping []float64
	for _, m := range mm {
		if m.T < fra || m.T >= til {
			continue
		}
		l.Min++
		l.Tap += float64(m.L)
		l.Jitter += float64(m.J)
		if m.A > 0 && !m.F {
			ping = append(ping, float64(m.A))
		}
	}
	for _, b := range bb {
		if b.S >= fra && b.S < til && b.K != "lokal" {
			l.Brudd++
			l.Ute += int(min(b.S+int64(b.D), til) - b.S)
		}
	}
	if l.Min > 0 {
		l.Tap, l.Jitter, l.Ping = to(l.Tap/float64(l.Min)), en(l.Jitter/float64(l.Min)), en(median(ping))
	}
	return l
}

// ---------- Kabelhelse ----------

// kabelMaalt fører farten på kabelen. Gir true når noe ble endret.
func (x *Innsikt) kabelMaalt(mbit int, t time.Time) bool {
	if mbit <= 0 {
		return false
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	d := t.Format("2006-01-02")
	endret := false
	if n := len(x.Kabel); n == 0 || x.Kabel[n-1].D != d {
		if x.sist == 0 && n > 0 && x.Kabel[n-1].Min == x.Kabel[n-1].Maks {
			x.sist = x.Kabel[n-1].Maks // etter en omstart: vi vet hva farten var
		}
		x.Kabel = append(x.Kabel, KabelDag{D: d, Min: mbit, Maks: mbit})
		if len(x.Kabel) > kabelDager {
			x.Kabel = slices.Clone(x.Kabel[len(x.Kabel)-kabelDager:])
		}
		endret = true
	}
	k := &x.Kabel[len(x.Kabel)-1]
	if x.sist != 0 && x.sist != mbit {
		k.Skift++
		endret = true
	}
	if mbit < k.Min || mbit > k.Maks {
		k.Min, k.Maks, endret = min(k.Min, mbit), max(k.Maks, mbit), true
	}
	x.sist = mbit
	if endret {
		x.lagre()
	}
	return endret
}

// kabelDom vurderer kabelen ut fra de siste sju døgnene mot det beste den har klart.
func kabelDom(dager []KabelDag, t time.Time) (nivaa, tekst string) {
	if len(dager) == 0 {
		return "", ""
	}
	grense := t.AddDate(0, 0, -7).Format("2006-01-02")
	best, uke, lav, skift := 0, 0, 0, 0
	for _, d := range dager {
		best = max(best, d.Maks)
		if d.D > grense {
			uke, skift = max(uke, d.Maks), skift+d.Skift
			if lav == 0 || d.Min < lav {
				lav = d.Min
			}
		}
	}
	switch {
	case uke == 0:
		return "", ""
	case skift >= kabelVeksler:
		return "bad", fmt.Sprintf("Farten på kabelen har skiftet %d ganger den siste uka, mellom %d og %d Mbit/s. Det er et vanlig tegn på en plugg med dårlig kontakt, fukt eller en skadet kabel. Sjekk pluggene i begge ender.", skift, lav, uke)
	case uke < best:
		return "middels", fmt.Sprintf("Kabelen gir nå %d Mbit/s, men har gitt %d før. Sjekk pluggene, og bytt kabel hvis det varer.", uke, best)
	case uke < 1000:
		return "middels", fmt.Sprintf("Kabelen gir %d Mbit/s. Det kan begrense farten. Sjekk kabelen og det den er koblet til.", uke)
	}
	return "godt", fmt.Sprintf("Kabelen har holdt %d Mbit/s den siste uka.", uke)
}

// ---------- Programvarevakt ----------

var reSwSkift = regexp.MustCompile(`^Fra (.+) til (.+)\.$`)

// swFraLogg henter tidligere bytter fra hendelsesloggen, så vakta har noe å vise fra første dag.
func swFraLogg(hh []Hendelse) []Programvare {
	var ut []Programvare
	for _, h := range hh {
		if h.Tittel != "Ny programvare i antennen" {
			continue
		}
		if m := reSwSkift.FindStringSubmatch(h.Tekst); m != nil {
			if len(ut) == 0 {
				ut = append(ut, Programvare{Sw: m[1]})
			}
			ut = append(ut, Programvare{Sw: m[2], Fra: h.T})
		}
	}
	return ut
}

// riktigAntenne sier om målingene av programvare, kabel, GPS og retning hører til antennen innsikten følger. På et annet sted
// tas de ikke med, ellers ser forskjellen på to antenner ut som en oppdatering eller en dårlig plugg.
func (x *Innsikt) riktigAntenne(trykk, sw string, na int64) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	switch {
	case trykk == "" || trykk == x.Trykk:
		return true
	case x.Trykk == "" || !antenner.harSett(x.Trykk): // første gang, eller nøkkelen er ny: det er trolig den samme antennen
		x.Trykk = trykk
		x.lagre()
		return true
	case !antenner.sammeSted(x.Trykk, trykk, na):
		return false
	}
	x.Trykk, x.Sw = trykk, nil // byttet antenne på samme sted: begynn på nytt med den nye
	if sw != "" {
		x.Sw = []Programvare{{Sw: sw}}
	}
	x.lagre()
	return true
}

// gjelderHer er sann når det som er ført om kabel og programvare, hører til antennen vi er på nå.
func (x *Innsikt) gjelderHer() bool {
	naa := antenner.naa()
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.Trykk == "" || naa == "" || x.Trykk == naa
}

func (x *Innsikt) swMaalt(sw string, na int64, logg func() []Hendelse) {
	if sw == "" {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if len(x.Sw) == 0 {
		x.Sw = swFraLogg(logg())
	}
	if n := len(x.Sw); n > 0 && x.Sw[n-1].Sw == sw {
		return
	} else if n == 0 {
		x.Sw = []Programvare{{Sw: sw}}
	} else {
		x.Sw = append(x.Sw, Programvare{Sw: sw, Fra: na})
	}
	if len(x.Sw) > swMaks {
		x.Sw = slices.Clone(x.Sw[len(x.Sw)-swMaks:])
	}
	x.lagre()
}

// swRegn sammenligner uka før og uka etter hvert bytte. Et bytte som er ferdig regnet, røres ikke igjen.
func swRegn(sw []Programvare, mm []Minutt, bb []Brudd, na int64) (endret bool) {
	for i := range sw {
		p := &sw[i]
		if p.Ferdig || p.Fra == 0 {
			continue
		}
		fra, til := p.Fra-swVindu, min(p.Fra+swVindu, na)
		if i > 0 {
			fra = max(fra, sw[i-1].Fra+1800)
		}
		if i+1 < len(sw) {
			til = min(til, sw[i+1].Fra)
		}
		f, e := linjeTall(mm, bb, fra, p.Fra-600), linjeTall(mm, bb, p.Fra+1800, til) // omstarten selv holdes utenfor
		if p.For != nil && p.For.Min > f.Min {
			f = p.For // minuttene er borte fra minnet, men tallene er tatt vare på
		}
		p.For, p.Etter = f, e
		p.Nivaa, p.Dom = swDom(f, e)
		p.Ferdig = na >= p.Fra+swVindu || (i+1 < len(sw) && na >= sw[i+1].Fra)
		endret = true
	}
	return endret
}

func swDom(f, e *LinjeTall) (nivaa, tekst string) {
	if f.Min < swMinst || e.Min < swMinst {
		return "", "Trenger minst ett døgn med målinger både før og etter for å sammenligne."
	}
	dogn := func(l *LinjeTall) float64 { return float64(l.Ute) / (float64(l.Min) / 1440) }
	merkbart := func(a, b, pst, minst float64) int { // -1 bedre, 1 verre
		d := b - a
		if math.Abs(d) < minst || math.Abs(d) < a*pst {
			return 0
		}
		if d > 0 {
			return 1
		}
		return -1
	}
	p, t, u := merkbart(f.Ping, e.Ping, 0.15, 4), merkbart(f.Tap, e.Tap, 0.5, 0.3), merkbart(dogn(f), dogn(e), 0.5, 60)
	verst, best := max(p, t, u), min(p, t, u)
	switch {
	case verst > 0 && best < 0:
		return "likt", "Blandet: noe ble bedre og noe dårligere. Vær og trafikk spiller også inn."
	case verst > 0:
		return "verre", "Linja har vært dårligere etter byttet. Det kan skyldes versjonen, men også vær og trafikk."
	case best < 0:
		return "bedre", "Linja har vært bedre etter byttet. Det kan skyldes versjonen, men også vær og trafikk."
	}
	return "likt", "Ingen merkbar forskjell."
}

// ---------- Stormlogg ----------

// stormMaalt fører farevarsler som er i kraft nå. Samme varsel med justerte tider slås sammen til én linje.
func (x *Innsikt) stormMaalt(ff []Fare, na int64) {
	x.mu.Lock()
	defer x.mu.Unlock()
	endret := false
	for _, f := range ff {
		if f.Start > na || f.Slutt <= na {
			continue
		}
		funnet := false
		for i := range x.Storm {
			s := &x.Storm[i]
			if s.Hendelse != f.Hendelse || f.Start > s.Slutt+3600 || annetSted(s.Start) {
				continue
			}
			funnet = true
			navn := s.Navn
			if f.Uvaer != "" {
				navn = f.Uvaer
			}
			if s.Slutt != f.Slutt || s.Niva < f.Niva || s.Navn != navn {
				s.Slutt, s.Niva, s.Navn, s.Ferdig, endret = f.Slutt, max(s.Niva, f.Niva), navn, false, true
			}
			break
		}
		if !funnet {
			navn := f.Navn
			if f.Uvaer != "" {
				navn = f.Uvaer
			}
			start := f.Start
			if annetSted(start) { // uværet var her før brukeren kom
				start = na
			}
			x.Storm = append(x.Storm, Storm{Hendelse: f.Hendelse, Navn: navn, Niva: f.Niva, Start: start, Slutt: f.Slutt})
			endret = true
		}
	}
	if len(x.Storm) > stormMaks {
		x.Storm = slices.Clone(x.Storm[len(x.Storm)-stormMaks:])
	}
	if endret {
		x.lagre()
	}
}

func stormRegn(ss []Storm, l *Lager, na int64) (endret bool) {
	for i := range ss {
		s := &ss[i]
		if s.Ferdig {
			continue
		}
		til := min(s.Slutt, na)
		mm, bb, _ := l.forSted(antenner.stedVed(s.Start), s.Start-86400)
		s.Tall, s.For = linjeTall(mm, bb, s.Start, til), linjeTall(mm, bb, s.Start-86400, s.Start)
		vaer := l.alleVaer(s.Start - 3599)
		if annetSted(s.Start) { // været som er lagret nå, kan gjelde stedet brukeren er på. Det som er regnet ut, står
			vaer = nil
		} else {
			s.Vind, s.Nedbor = 0, 0
		}
		for _, v := range vaer {
			if v.T >= til {
				break
			}
			if v.Vind != nil {
				s.Vind = max(s.Vind, *v.Vind)
			}
			if v.Nedbor != nil {
				s.Nedbor += *v.Nedbor
			}
		}
		s.Nedbor = en(s.Nedbor)
		s.Ferdig = na > s.Slutt+3*3600 // været for de siste timene kommer litt etter
		endret = true
	}
	return endret
}

// ---------- Snøregnskap ----------

// SnoMnd er én måned i snøregnskapet.
type SnoMnd struct {
	M     string  `json:"m"` // 2026-12
	Timer float64 `json:"timer"`
	Kwh   float64 `json:"kwh"`
	Kr    float64 `json:"kr"`
}

type SnoRegnskap struct {
	Fra   string     `json:"fra"` // første dag i vinteren
	Timer float64    `json:"timer"`
	Dager int        `json:"dager"` // dager med varme
	Maalt int        `json:"maalt"` // dager med målt forbruk
	Kwh   float64    `json:"kwh"`   // ekstra strøm, utover det antennen ellers bruker
	KrN   float64    `json:"kr_norge"`
	KrS   float64    `json:"kr_spot"` // 0 når timepris mangler for mer enn halvparten
	Mnd   []SnoMnd   `json:"mnd"`     // kronene følger Norgespris
	Varmt *LinjeTall `json:"varmt,omitempty"`
	Kaldt *LinjeTall `json:"kaldt,omitempty"` // snø uten varme
	Hjelp string     `json:"hjelp,omitempty"`
}

// vinterStart er 1. oktober i vinteren t ligger i. Sommeren hører til vinteren som var.
func vinterStart(t time.Time) time.Time {
	aar := t.Year()
	if t.Month() < time.October {
		aar--
	}
	return time.Date(aar, time.October, 1, 0, 0, 0, 0, t.Location())
}

func snoRegnskap(dager []StromDag, sone string, nettOre int, na time.Time) *SnoRegnskap {
	r := &SnoRegnskap{Fra: vinterStart(na).Format("2006-01-02"), Mnd: []SnoMnd{}}
	mva := 1.25
	if sone == "NO4" {
		mva = 1
	}
	nett := float64(nettOre) / 100
	var whUten float64
	var sekUten int64
	for _, d := range dager {
		if d.D >= r.Fra {
			whUten, sekUten = whUten+d.Wh-d.WhV, sekUten+d.Sek-d.SekV
		}
	}
	if sekUten < 3600 {
		return r // vet ikke hva antennen bruker uten varme
	}
	watt := whUten / (float64(sekUten) / 3600)
	var kwhSpot, krSpot float64
	for _, d := range dager {
		if d.D < r.Fra || len(d.D) != 10 {
			continue
		}
		r.Maalt++
		if d.SekV <= 0 {
			continue
		}
		timer := float64(d.SekV) / 3600
		kwh := max(0, d.WhV-watt*timer) / 1000
		var aar int
		fmt.Sscanf(d.D[:4], "%d", &aar)
		kr := kwh * (satsFor(aar).norge*mva + nett)
		r.Timer, r.Dager, r.Kwh, r.KrN = r.Timer+timer, r.Dager+1, r.Kwh+kwh, r.KrN+kr
		if d.WhP > 0 {
			kwhSpot += kwh
			krSpot += kwh * ((d.Spot-d.Stot)/(d.WhP/1000)*mva + nett)
		}
		if n := len(r.Mnd); n == 0 || r.Mnd[n-1].M != d.D[:7] {
			r.Mnd = append(r.Mnd, SnoMnd{M: d.D[:7]})
		}
		m := &r.Mnd[len(r.Mnd)-1]
		m.Timer, m.Kwh, m.Kr = m.Timer+timer, m.Kwh+kwh, m.Kr+kr
	}
	if r.Kwh > 0 && kwhSpot >= r.Kwh/2 {
		r.KrS = krSpot * r.Kwh / kwhSpot
	}
	return r
}

// snoHjelp sammenligner linja i timer med snø, med og uten varme på antennen. Bygger på de siste 30 dagene.
func snoHjelp(mm []Minutt, bb []Brudd, vaer []Vaer) (varmt, kaldt *LinjeTall, tekst string) {
	sno := map[int64]bool{}
	for _, v := range vaer {
		if v.Temp != nil && v.Nedbor != nil && *v.Temp <= 0.5 && *v.Nedbor >= 0.1 {
			sno[v.T/3600] = true
		}
	}
	var mv, mk []Minutt
	var bv, bk []Brudd
	varmer := map[int64]bool{}
	for _, m := range mm {
		if m.VS {
			varmer[m.T/60] = true
		}
		switch {
		case !sno[m.T/3600]:
		case m.VS:
			mv = append(mv, m)
		default:
			mk = append(mk, m)
		}
	}
	for _, b := range bb {
		switch {
		case !sno[b.S/3600]:
		case varmer[b.S/60] || varmer[b.S/60-1]:
			bv = append(bv, b)
		default:
			bk = append(bk, b)
		}
	}
	varmt, kaldt = linjeTall(mv, bv, 0, math.MaxInt64), linjeTall(mk, bk, 0, math.MaxInt64)
	if varmt.Min < 60 || kaldt.Min < 60 {
		return varmt, kaldt, "Vi kan si om varmen hjelper når det har snødd minst en time både med og uten varme."
	}
	ute := func(l *LinjeTall) float64 { return float64(l.Ute) / float64(l.Min) } // sekunder per minutt
	switch {
	case varmt.Tap <= kaldt.Tap-0.3 || ute(varmt) <= ute(kaldt)-0.3:
		return varmt, kaldt, "Linja har vært bedre i snøvær når varmen var på. Det tyder på at den hjelper."
	case varmt.Tap >= kaldt.Tap+0.3 || ute(varmt) >= ute(kaldt)+0.3:
		return varmt, kaldt, "Linja har vært dårligere i snøvær når varmen var på. Det betyr som regel at varmen slo seg på da det snødde mest."
	}
	return varmt, kaldt, "Linja har vært like god i snøvær med og uten varme."
}

// ---------- Var det bare meg? ----------

// Andre er hvor mange andre vakter som også hadde brudd i timen rundt et brudd.
type Andre struct {
	Brudd int    `json:"brudd"`
	Av    int    `json:"av"`
	Hvor  string `json:"hvor"`
}

// andreVedBrudd knytter svaret fra serveren til siste brudd. De andre sender hvert kvarter, så svaret er
// først å stole på litt etter at bruddet er over, og gjelder timen rundt. Gir bruddet som fikk svar.
func (l *Lager) andreVedBrudd(x *Andre, na int64) *Brudd {
	if x == nil || x.Av < 3 || x.Brudd < 0 || x.Brudd > x.Av || (x.Hvor != "i fylket ditt" && x.Hvor != "i Norge") {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.brudd) == 0 {
		return nil
	}
	b := l.medMerknad(l.brudd[len(l.brudd)-1])
	slutt := b.S + int64(b.D)
	if b.Andre != nil || b.AL || b.D < 60 || b.K == "lokal" || na-slutt < 16*60 || na-slutt > 50*60 {
		return nil
	}
	m := l.merk[b.S]
	m.S, m.Andre = b.S, x
	l.merk[b.S] = m
	leggTilLinje(l.merknadFil(), m)
	b.Andre = x
	return &b
}

func andreTekst(x *Andre) string {
	switch {
	case x.Brudd == 0:
		return fmt.Sprintf("Ingen av %d andre vakter %s hadde brudd i samme time. Da ligger feilen trolig hos deg: sikt, kabel eller antenne.", x.Av, x.Hvor)
	case x.Brudd >= 2 && x.Brudd*2 >= x.Av:
		return fmt.Sprintf("Nei: %d av %d andre vakter %s hadde også brudd i samme time. Det kan tyde på noe hos Starlink eller uvær i området.", x.Brudd, x.Av, x.Hvor)
	}
	return fmt.Sprintf("%d av %d andre vakter %s hadde også brudd i samme time.", x.Brudd, x.Av, x.Hvor)
}

// ---------- Løkke og svar til oversikten ----------

func (a *App) innsiktLokke(ctx context.Context) {
	innsikt.last(filepath.Join(a.dir, "innsikt.json"))
	runde := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
		if !a.godtatt() {
			continue
		}
		t := time.Now()
		if d := a.lokal.status().Dish; d != nil && t.Unix()-d.Tid < 180 && innsikt.riktigAntenne(d.Trykk, d.Sw, t.Unix()) {
			innsikt.kabelMaalt(d.Kabel, t)
			innsikt.swMaalt(d.Sw, t.Unix(), hendelser.alle)
			innsikt.gpsMaalt(d.GpsSat, d.GpsOk, t.Unix())
			innsikt.pekMaalt(d, t.Unix())
			himmelHist.maalt(a.lokal.himmelKart(), t)
		}
		if runde++; runde%30 == 0 {
			a.innsiktRegn(t.Unix())
			if n, tekst := innsikt.kabelNaa(t); n == "bad" && innsikt.gjelderHer() {
				v := Varsel{Type: "kabel_veksler", Tittel: "Kabelen til antennen er ustabil", Tekst: tekst, Kort: hendelseKort(t.Unix())}
				if a.meld(v) {
					a.loggMedTall(Hendelse{T: t.Unix(), Gruppe: "antenne", Tittel: v.Tittel, Tekst: v.Tekst, Alvor: true, Slag: v.Type})
				}
			}
		}
	}
}

func (x *Innsikt) kabelNaa(t time.Time) (string, string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	return kabelDom(x.Kabel, t)
}

// innsiktRegn regner ut tallene som ikke er endelige ennå.
func (a *App) innsiktRegn(na int64) {
	innsikt.mu.Lock()
	defer innsikt.mu.Unlock()
	trenger := false
	for _, p := range slices.Concat(innsikt.Sw, innsikt.Retn) {
		trenger = trenger || (!p.Ferdig && p.Fra > 0)
	}
	endret := false
	hvert := int64(1800)
	if innsikt.monstre.Dager < 7 { // de første dagene følger teksten med på det som måles
		hvert = 300
	}
	if gammel := na-innsikt.monsterTid >= hvert; trenger || gammel {
		mm, bb := a.lager.minutter(0), a.lager.alleBrudd(0)
		if trenger {
			for_ := slices.Clone(innsikt.Sw)
			am, ab, _ := a.lager.forSted(antenner.stedFor(innsikt.Trykk), 0) // stedet der antennen innsikten følger, står
			s, r := swRegn(innsikt.Sw, am, ab, na), retnRegn(innsikt.Retn, am, ab, na)
			hendelser.legg(swFerdigLogg(for_, innsikt.Sw, na)...)
			endret = s || r
		}
		if gammel {
			innsikt.monstre, innsikt.monsterTid = finnMonstre(mm, bb, a.lager.alleFart(0), a.lager.alleVaer(0), time.Local), na
			if innsikt.monstre.Dager < 7 {
				mm, bb, annen := a.lager.linjeNaa(0, tidligMinst)
				innsikt.monstre.Tidlig = tidligeMonstre(mm, bb, time.Local)
				innsikt.monstre.Tidlig.Annen = annen
			}
		}
	}
	if stormRegn(innsikt.Storm, a.lager, na) {
		endret = true
	}
	if endret {
		innsikt.lagre()
	}
}

var innsiktSvar struct {
	sync.Mutex
	tid int64
	v   map[string]any
}

// apiInnsikt gir kortene Snøregnskap, Kabelhelse, Stormlogg og Programvarevakt. Regnes høyst én gang i minuttet.
func (a *App) apiInnsikt(w http.ResponseWriter, _ *http.Request) {
	t := time.Now()
	innsiktSvar.Lock()
	defer innsiktSvar.Unlock()
	if innsiktSvar.v == nil || t.Unix()-innsiktSvar.tid >= 60 {
		innsiktSvar.v, innsiktSvar.tid = a.innsiktNaa(t), t.Unix()
	}
	svarJSON(w, innsiktSvar.v)
}

func (a *App) innsiktNaa(t time.Time) map[string]any {
	a.innsiktRegn(t.Unix())
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()
	sone, nett := stromValgSone(cfg), stromNettStd
	if cfg.StromNett != nil {
		nett = *cfg.StromNett
	}
	stromen.mu.Lock()
	dager := slices.Clone(stromen.Dager)
	stromen.mu.Unlock()
	sno := snoRegnskap(dager, sone, nett, t)
	if sno.Timer > 0 {
		sno.Varmt, sno.Kaldt, sno.Hjelp = snoHjelp(a.lager.minutter(0), a.lager.alleBrudd(t.Unix()-31*86400), a.lager.alleVaer(0))
	}
	innsikt.mu.Lock()
	defer innsikt.mu.Unlock()
	kabel := innsikt.Kabel
	if len(kabel) > 90 {
		kabel = kabel[len(kabel)-90:]
	}
	nivaa, dom := kabelDom(innsikt.Kabel, t)
	return map[string]any{
		"sno":      sno,
		"kabel":    map[string]any{"dager": slices.Clone(kabel), "nivaa": nivaa, "dom": dom, "naa": innsikt.sist},
		"sw":       slices.Clone(innsikt.Sw),
		"retn":     slices.Clone(innsikt.Retn),
		"gps":      gpsSvar(innsikt.Gps, t),
		"monstre":  innsikt.monstre,
		"storm":    slices.Clone(innsikt.Storm),
		"storm_av": cfg.VarselAv || cfg.VarselVaerAv,
	}
}

// swHusk er tidspunktene antennen har byttet programvare, sist de lot seg lese.
var swHusk atomic.Pointer[[]int64]

// swSkifter gir tidspunktene antennen har byttet programvare. Er innsikten opptatt akkurat nå, brukes forrige svar.
func swSkifter() []int64 {
	if innsikt.mu.TryLock() {
		var ut []int64
		for _, x := range innsikt.Sw {
			if x.Fra > 0 {
				ut = append(ut, x.Fra)
			}
		}
		innsikt.mu.Unlock()
		swHusk.Store(&ut)
		return ut
	}
	if p := swHusk.Load(); p != nil {
		return *p
	}
	return nil
}

// planlagtBrudd sier om et brudd skyldes at antennen oppdaterte seg: den meldte ny programvare rett etter bruddet.
// Bytte av programvare oppdages når antennen svarer igjen, så tidspunktet ligger ved slutten av bruddet. Brudd i
// hjemmenettet og brudd over en halv time regnes aldri som planlagt.
func planlagtBrudd(b Brudd, sw []int64) bool {
	if b.K == "lokal" || b.D > 1800 {
		return false
	}
	for _, t := range sw {
		if t >= b.S-120 && t <= b.S+int64(b.D)+900 {
			return true
		}
	}
	return false
}
