package main

// 0.7.9: GPS-satellitter over tid, hvor langt antennen peker fra det ideelle, og mønstre i linja.
//
// Alt regnes ut og lagres på maskinen. Har brukeren sagt ja, sendes tre tall per time til den felles
// statistikken: snittet av GPS-satellitter, avviket i grader og andelen snøsmelting. Se antenneTall.

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

// ---------- GPS-satellitter ----------

// GpsTime er antall GPS-satellitter antennen brukte, time for time.
type GpsTime struct {
	T    int64 `json:"t"`
	Min  int   `json:"min"`
	Maks int   `json:"maks"`
	Sum  int   `json:"sum"`
	N    int   `json:"n"`

	Avvik *float64 `json:"avvik,omitempty"` // grader fra den ideelle retningen, sist målt i timen
}

const gpsTimer = 90 * 24

func (x *Innsikt) gpsMaalt(sat int, ok bool, na int64) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if sat <= 0 && (ok || len(x.Gps) == 0) {
		return // antennen oppgir ikke antallet. Null teller bare når vi har sett satellitter før
	}
	t := na - na%3600
	if n := len(x.Gps); n == 0 || x.Gps[n-1].T != t {
		x.Gps = append(x.Gps, GpsTime{T: t, Min: sat, Maks: sat})
		if len(x.Gps) > gpsTimer {
			x.Gps = slices.Clone(x.Gps[len(x.Gps)-gpsTimer:])
		}
	}
	g := &x.Gps[len(x.Gps)-1]
	g.Min, g.Maks, g.Sum, g.N = min(g.Min, sat), max(g.Maks, sat), g.Sum+sat, g.N+1
	if g.N == 1 { // én gang i timen. Resten skrives når programmet avsluttes
		x.lagre()
	}
}

// Svarene på om GPS-antall, avvik i retning og snøsmelting kan deles (Config.DelMer). 0 er ikke spurt ennå.
const (
	delMerJa  = 1
	delMerNei = 2
)

// antenneTall legger til tallene brukeren har sagt ja til å dele. Retningen og posisjonen følger aldri med.
func (x *Innsikt) antenneTall(t *Time) {
	t.VM = t.varme
	x.mu.Lock()
	defer x.mu.Unlock()
	i := sort.Search(len(x.Gps), func(i int) bool { return x.Gps[i].T >= t.T })
	if i == len(x.Gps) || x.Gps[i].T != t.T || x.Gps[i].N < 10 {
		return // for få minutter til å si noe om timen
	}
	g := float32(en(float64(x.Gps[i].Sum) / float64(x.Gps[i].N)))
	t.G = &g
	if v := x.Gps[i].Avvik; v != nil {
		f := float32(en(*v))
		t.GV = &f
	}
}

// GpsSnitt er snittet og ytterpunktene i et tidsrom.
type GpsSnitt struct {
	T     int64   `json:"t"`
	Min   int     `json:"min"`
	Maks  int     `json:"maks"`
	Snitt float64 `json:"snitt"`
}

func gpsSnitt(gg []GpsTime, nokkel func(int64) int64) []GpsSnitt {
	ut := []GpsSnitt{}
	var sum, n int
	for _, g := range gg {
		if g.N == 0 {
			continue
		}
		t := nokkel(g.T)
		if len(ut) == 0 || ut[len(ut)-1].T != t {
			ut, sum, n = append(ut, GpsSnitt{T: t, Min: g.Min, Maks: g.Maks}), 0, 0
		}
		u := &ut[len(ut)-1]
		sum, n = sum+g.Sum, n+g.N
		u.Min, u.Maks, u.Snitt = min(u.Min, g.Min), max(u.Maks, g.Maks), en(float64(sum)/float64(n))
	}
	return ut
}

// gpsSvar gir siste døgn time for time, og de siste 30 dagene dag for dag.
func gpsSvar(gg []GpsTime, t time.Time) map[string]any {
	etter := func(fra int64) []GpsTime {
		return gg[sort.Search(len(gg), func(i int) bool { return gg[i].T > fra }):]
	}
	dogn := etter(t.Unix() - 86400)
	ut := map[string]any{
		"timer": gpsSnitt(dogn, func(t int64) int64 { return t }),
		"dager": gpsSnitt(etter(midnatt(t).AddDate(0, 0, -29).Unix()-1), func(t int64) int64 { return midnatt(time.Unix(t, 0)).Unix() }),
	}
	if s := gpsSnitt(dogn, func(int64) int64 { return 0 }); len(s) > 0 {
		ut["dogn"] = s[0]
	}
	return ut
}

// ---------- Retning ----------

// Pek er retningen antennen sto i, i grader.
type Pek struct {
	A float64 `json:"a"` // kompassretning
	H float64 `json:"h"` // over horisonten
}

// vinkel er den ekte vinkelen mellom to retninger på himmelen. Peker antennen nesten rett opp, betyr
// kompassretningen lite: 13° feil på kompasset er da bare rundt 4° på himmelen.
func vinkel(p, q Pek) float64 {
	const r = math.Pi / 180
	c := math.Sin(p.H*r)*math.Sin(q.H*r) + math.Cos(p.H*r)*math.Cos(q.H*r)*math.Cos((p.A-q.A)*r)
	return math.Acos(max(-1, min(1, c))) / r
}

const (
	pekFlyttet = 3  // grader: mindre enn dette er måleslingring, ikke en justering
	pekRolig   = 10 // minutter den nye retningen må stå stille før den regnes som valgt
)

// pekMaalt merker at antennen er justert, så uka før og uka etter kan sammenlignes.
func (x *Innsikt) pekMaalt(d *DishStatus, na int64) {
	if !d.Retning {
		return
	}
	p, avvik := Pek{A: float64(d.Asimut), H: float64(d.Hoyde)}, ""
	x.mu.Lock()
	defer x.mu.Unlock()
	if d.OnsketHoyde > 0 {
		v := vinkel(p, Pek{A: float64(d.OnsketAsimut), H: float64(d.OnsketHoyde)})
		avvik = fmt.Sprintf("%.0f° fra ideelt", v)
		if n := len(x.Gps); n > 0 && x.Gps[n-1].T == na-na%3600 {
			x.Gps[n-1].Avvik = &v
		}
	}
	if x.Pek == nil {
		x.Pek, x.Retn = &p, []Programvare{{Sw: avvik}}
		x.lagre()
		return
	}
	if vinkel(*x.Pek, p) < pekFlyttet {
		x.nyPek = nil
		return
	}
	if x.nyPek == nil || vinkel(*x.nyPek, p) >= pekFlyttet {
		x.nyPek, x.nyPekFra = &p, na
		return
	}
	if na-x.nyPekFra < pekRolig*60 {
		return
	}
	x.Pek, x.nyPek = &p, nil
	x.Retn = append(x.Retn, Programvare{Sw: avvik, Fra: x.nyPekFra})
	if len(x.Retn) > swMaks {
		x.Retn = slices.Clone(x.Retn[len(x.Retn)-swMaks:])
	}
	x.lagre()
}

// retnRegn bruker samme sammenligning som programvarevakta, med egne ord.
func retnRegn(rr []Programvare, mm []Minutt, bb []Brudd, na int64) bool {
	endret := swRegn(rr, mm, bb, na)
	for i := range rr {
		rr[i].Dom = strings.NewReplacer("etter byttet", "etter justeringen", "skyldes versjonen", "skyldes retningen").Replace(rr[i].Dom)
	}
	return endret
}

// ---------- Mønstre ----------

// Monster er noe som gjentar seg så ofte at det neppe er tilfeldig.
type Monster struct {
	Tittel string `json:"tittel"`
	Tekst  string `json:"tekst"`
	Raad   string `json:"raad,omitempty"`
	Kort   string `json:"kort,omitempty"` // kortet som viser mer
}

type MonsterSvar struct {
	Liste []Monster `json:"liste"`
	Timer [24]int   `json:"timer"` // bruddperioder per klokketime, uten brudd i hjemmenettet
	Brudd int       `json:"brudd"`
	Dager int       `json:"dager"`
	// Tidlig er det som kan sies etter tre timer (0.9.0). Borte når det er målt i en uke.
	Tidlig *Tidlig `json:"tidlig,omitempty"`
}

const (
	monsterMinst = 4    // så mange bruddperioder må det være i mønsteret
	monsterSikre = 0.02 // høyst så stor sjanse for at det er tilfeldig, når vi regner med alt vi leter etter
)

// binomHale er sjansen for minst k treff av n når hvert treff har sjansen p.
func binomHale(n, k int, p float64) float64 {
	if k <= 0 || p >= 1 {
		return 1
	}
	if p <= 0 {
		return 0
	}
	sum := 0.0
	for i := k; i <= n; i++ {
		a, _ := math.Lgamma(float64(n + 1))
		b, _ := math.Lgamma(float64(i + 1))
		c, _ := math.Lgamma(float64(n - i + 1))
		sum += math.Exp(a - b - c + float64(i)*math.Log(p) + float64(n-i)*math.Log(1-p))
	}
	return min(1, sum)
}

// perioder slår sammen brudd som kommer tett. Ti brudd på en halvtime er én hendelse, ikke et mønster.
func perioder(bb []Brudd, lokal bool) []int64 {
	var tt, ut []int64
	for _, b := range bb {
		if (b.K == "lokal") == lokal {
			tt = append(tt, b.S)
		}
	}
	slices.Sort(tt)
	for i, t := range tt {
		if i == 0 || t-tt[i-1] > 3600 {
			ut = append(ut, t)
		}
	}
	return ut
}

func ulikeDager(tt []int64, sone *time.Location) int {
	d := map[string]bool{}
	for _, t := range tt {
		d[time.Unix(t, 0).In(sone).Format("2006-01-02")] = true
	}
	return len(d)
}

var ukedagNavn = [7]string{"søndager", "mandager", "tirsdager", "onsdager", "torsdager", "fredager", "lørdager"}

// finnMonstre leter etter det som gjentar seg. Hvor lenge det er målt i hvert tidsrom, er regnet med: en maskin
// som bare er på om kvelden, skal ikke få vite at «bruddene kommer om kvelden».
func finnMonstre(mm []Minutt, bb []Brudd, ff []Fart, vaer []Vaer, sone *time.Location) MonsterSvar {
	ut := MonsterSvar{Liste: []Monster{}}
	if len(mm) == 0 {
		return ut
	}
	fra := mm[0].T
	var maaltTime [24]int
	var maaltUke [7]int
	dager := map[string]bool{}
	for _, m := range mm {
		t := time.Unix(m.T, 0).In(sone)
		maaltTime[t.Hour()]++
		maaltUke[t.Weekday()]++
		dager[t.Format("2006-01-02")] = true
	}
	ut.Dager = len(dager)
	nye := slices.DeleteFunc(slices.Clone(bb), func(b Brudd) bool { return b.S < fra })

	for _, lokal := range []bool{false, true} {
		pp := perioder(nye, lokal)
		hva, kort := "Bruddene", "k-brudd"
		raad := "Se om noe skjer fast da, for eksempel mye trafikk i huset, strømsparing på antennen eller et tidsur på strømmen."
		if lokal {
			hva, kort = "Feilene i hjemmenettet", "lokalkort"
			raad = "Se etter noe som skjer fast hjemme da: et tidsur, en omstart av ruteren eller en maskin som tar mye nett."
		} else {
			ut.Brudd = len(pp)
			for _, p := range pp {
				ut.Timer[time.Unix(p, 0).In(sone).Hour()]++
			}
		}
		ut.Liste = append(ut.Liste, fasteTider(pp, maaltTime, maaltUke, len(mm), ut.Dager, hva, raad, kort, sone)...)
	}
	ut.Liste = append(ut.Liste, vaerMonstre(mm, perioder(nye, false), vaer, sone)...)
	if m := kveldsPing(mm, sone); m != nil {
		ut.Liste = append(ut.Liste, *m)
	}
	if m := kveldsFart(ff, fra, sone); m != nil {
		ut.Liste = append(ut.Liste, *m)
	}
	hindret, kjent := 0, 0
	for _, b := range nye {
		if b.K != "" && b.K != "lokal" {
			kjent++
			if b.K == "hindring" {
				hindret++
			}
		}
	}
	if kjent >= 5 && hindret*10 >= kjent*6 {
		ut.Liste = append(ut.Liste, Monster{Tittel: "De fleste bruddene skyldes at noe står i veien", Kort: "lokalkort",
			Tekst: fmt.Sprintf("%d av %d brudd med kjent årsak er hindring.", hindret, kjent),
			Raad:  "Se på hindringskartet hvor det er sperret, og om antennen kan flyttes høyere."})
	}
	return ut
}

// fasteTider ser etter et vindu på tre timer og en ukedag der bruddene hoper seg opp.
func fasteTider(pp []int64, maaltTime [24]int, maaltUke [7]int, minutter, dager int, hva, raad, kort string, sone *time.Location) (ut []Monster) {
	velg := func(er func(time.Time) bool) (inne []int64) {
		for _, p := range pp {
			if er(time.Unix(p, 0).In(sone)) {
				inne = append(inne, p)
			}
		}
		return inne
	}
	best, bestNr := 1.0, 0
	var treff []int64
	for h := range 24 {
		inne := velg(func(t time.Time) bool { return (t.Hour()-h+24)%24 < 3 })
		andel := float64(maaltTime[h]+maaltTime[(h+1)%24]+maaltTime[(h+2)%24]) / float64(minutter)
		if s := binomHale(len(pp), len(inne), andel) * 24; len(inne) >= monsterMinst && ulikeDager(inne, sone) >= monsterMinst && s < best {
			best, bestNr, treff = s, h, inne
		}
	}
	if best < monsterSikre {
		ut = append(ut, Monster{Tittel: fmt.Sprintf("%s kommer oftest mellom kl. %02d og %02d", hva, bestNr, (bestNr+3)%24), Raad: raad, Kort: kort,
			Tekst: fmt.Sprintf("%d av %d de siste %d dagene, på %d ulike dager.", len(treff), len(pp), dager, ulikeDager(treff, sone))})
	}
	if dager < 21 {
		return ut
	}
	best, treff = 1, nil
	for d := range 7 {
		inne := velg(func(t time.Time) bool { return int(t.Weekday()) == d })
		if s := binomHale(len(pp), len(inne), float64(maaltUke[d])/float64(minutter)) * 7; len(inne) >= monsterMinst && ulikeDager(inne, sone) >= 3 && s < best {
			best, bestNr, treff = s, d, inne
		}
	}
	if best < monsterSikre {
		ut = append(ut, Monster{Tittel: hva + " kommer oftest på " + ukedagNavn[bestNr], Kort: kort,
			Tekst: fmt.Sprintf("%d av %d de siste %d dagene, på %d ulike %s.", len(treff), len(pp), dager, ulikeDager(treff, sone), ukedagNavn[bestNr])})
	}
	return ut
}

// vaerMonstre: kommer bruddene oftere når det snør, regner eller blåser enn tiden skulle tilsi?
func vaerMonstre(mm []Minutt, pp []int64, vaer []Vaer, sone *time.Location) (ut []Monster) {
	vt := map[int64]Vaer{}
	for _, v := range vaer {
		vt[v.T/3600] = v
	}
	for _, x := range []struct {
		tittel, under, raad string
		er                  func(Vaer) bool
	}{
		{"Linja faller oftere ut når det snør", "det snødde", "Sjekk at snøsmelting står på automatisk i Starlink-appen, og at det ikke samler seg snø på antennen.",
			func(v Vaer) bool { return v.Temp != nil && v.Nedbor != nil && *v.Temp <= 0.5 && *v.Nedbor >= 0.1 }},
		{"Linja faller oftere ut i kraftig regn", "det regnet kraftig", "Tett regn demper signalet. Korte hakk da er vanlige og går over av seg selv.",
			func(v Vaer) bool { return v.Temp != nil && v.Nedbor != nil && *v.Temp > 0.5 && *v.Nedbor >= 1 }},
		{"Linja faller oftere ut når det blåser mye", "det blåste mye", "Sjekk at antennen og festet står støtt, og at ikke greiner svaier inn i sikten.",
			func(v Vaer) bool { return v.Vind != nil && *v.Vind >= 10.8 }},
	} {
		var med, kjent, n int
		for _, m := range mm {
			if v, ok := vt[m.T/3600]; ok {
				kjent++
				if x.er(v) {
					med++
				}
			}
		}
		var treff []int64
		for _, p := range pp {
			if v, ok := vt[p/3600]; ok {
				n++
				if x.er(v) {
					treff = append(treff, p)
				}
			}
		}
		// Minst ti timer med slikt vær og to døgn uten, ellers er det for lite å sammenligne.
		if med < 600 || kjent-med < 2*1440 || len(treff) < monsterMinst || ulikeDager(treff, sone) < 2 {
			continue
		}
		if p := float64(med) / float64(kjent); float64(len(treff)) >= 2*p*float64(n) && binomHale(n, len(treff), p)*3 < monsterSikre {
			ut = append(ut, Monster{Tittel: x.tittel, Raad: x.raad, Kort: "vaerkort",
				Tekst: fmt.Sprintf("%d av %d brudd kom mens %s, men det gjorde det bare %.0f %% av tiden.", len(treff), n, x.under, 100*p)})
		}
	}
	return ut
}

// kveldsPing sammenligner kvelden med natta, dag for dag.
func kveldsPing(mm []Minutt, sone *time.Location) *Monster {
	type dag struct{ kveld, natt []float64 }
	dd := map[string]*dag{}
	for _, m := range mm {
		t := time.Unix(m.T, 0).In(sone)
		h := t.Hour()
		if m.A <= 0 || m.F || (h < 19 && (h < 2 || h >= 6)) {
			continue
		}
		k := t.Format("2006-01-02")
		if dd[k] == nil {
			dd[k] = &dag{}
		}
		if h >= 19 {
			dd[k].kveld = append(dd[k].kveld, float64(m.A))
		} else {
			dd[k].natt = append(dd[k].natt, float64(m.A))
		}
	}
	var kveld, natt []float64
	hoyere := 0
	for _, d := range dd {
		if len(d.kveld) < 60 || len(d.natt) < 60 {
			continue
		}
		a, b := median(d.kveld), median(d.natt)
		kveld, natt = append(kveld, a), append(natt, b)
		if a > b*1.1+2 {
			hoyere++
		}
	}
	n := len(kveld)
	if n < 7 || hoyere*4 < n*3 {
		return nil
	}
	a, b := median(kveld), median(natt)
	if a < b*1.15 || a-b < 4 {
		return nil
	}
	return &Monster{Tittel: "Pingen er høyere om kvelden enn om natta", Kort: "timekort",
		Tekst: fmt.Sprintf("Rundt %.0f ms fra kl. 19 til midnatt, mot %.0f ms om natta. Slik var det %d av %d dager.", a, b, hoyere, n),
		Raad:  "Det er vanlig når mange er på nett samtidig. Legg store nedlastinger til natta."}
}

// kveldsFart sammenligner fartstester om kvelden med natt og morgen.
func kveldsFart(ff []Fart, fra int64, sone *time.Location) *Monster {
	var kveld, tidlig []float64
	for _, f := range ff {
		if f.AL || f.T < fra || f.Ned <= 0 {
			continue
		}
		switch h := time.Unix(f.T, 0).In(sone).Hour(); {
		case h >= 18 && h < 23:
			kveld = append(kveld, float64(f.Ned))
		case h >= 2 && h < 10:
			tidlig = append(tidlig, float64(f.Ned))
		}
	}
	if len(kveld) < 5 || len(tidlig) < 5 {
		return nil
	}
	a, b, under := median(kveld), median(tidlig), 0
	for _, v := range kveld {
		if v < b {
			under++
		}
	}
	if a > b*0.8 || under*4 < len(kveld)*3 {
		return nil
	}
	return &Monster{Tittel: fmt.Sprintf("Farten er rundt %.0f %% lavere om kvelden", 100*(1-a/b)), Kort: "k-fart",
		Tekst: fmt.Sprintf("%.0f Mbit/s om kvelden mot %.0f Mbit/s om natta og morgenen. Bygger på %d og %d hastighetstester.", a, b, len(kveld), len(tidlig))}
}
