package main

// Små regler som holder tallene riktige (0.9.7).

import (
	"encoding/json"
	"math"
	"sort"
	"sync"
	"time"
)

// ---------- Oppetid dag for dag, lenger tilbake enn minnet ----------

var dagMinne = struct {
	sync.Mutex
	dager  map[string]Dag // ferdige dager, regnet ut fra dagfilene
	henter bool
}{dager: map[string]Dag{}}

// dagerBak gir de siste n dagene. Den siste måneden ligger i minnet. Eldre dager leses fra filene i bakgrunnen
// første gang, så oversikten aldri venter på dem. De kommer med neste gang den spør.
func (l *Lager) dagerBak(naa time.Time, n int) []Dag {
	const iMinnet = minnetDager - 2
	var ut []Dag
	mangler := false
	dagMinne.Lock()
	for i := n - 1; i >= iMinnet; i-- {
		d, ok := dagMinne.dager[l.dagFil(midnatt(naa).AddDate(0, 0, -i))]
		mangler = mangler || !ok
		if d.Min > 0 {
			ut = append(ut, d)
		}
	}
	if mangler && !dagMinne.henter {
		dagMinne.henter = true
		go l.lesEldreDager(naa, iMinnet, n)
	}
	dagMinne.Unlock()
	return append(ut, dager(l.minutter(midnatt(naa).AddDate(0, 0, 1-iMinnet).Unix()))...)
}

func (l *Lager) lesEldreDager(naa time.Time, fra, til int) {
	defer func() {
		dagMinne.Lock()
		dagMinne.henter = false
		dagMinne.Unlock()
	}()
	for i := fra; i < til; i++ {
		t := midnatt(naa).AddDate(0, 0, -i)
		navn := l.dagFil(t)
		dagMinne.Lock()
		_, har := dagMinne.dager[navn]
		dagMinne.Unlock()
		if har {
			continue
		}
		var mm []Minutt
		utgave := antUtgave.Load()
		lesLinjer(navn, func(b []byte) {
			var m Minutt
			if json.Unmarshal(b, &m) == nil && m.T > 0 && !m.AL && !annetSted(m.T) {
				mm = append(mm, m)
			}
		})
		d := Dag{D: t.Format("2006-01-02")}
		for _, x := range dager(mm) {
			if x.D == d.D {
				d = x
			}
		}
		dagMinne.Lock()
		nyttSted := antUtgave.Load() != utgave
		if !nyttSted {
			dagMinne.dager[navn] = d
		}
		dagMinne.Unlock()
		if nyttSted { // stedet ble byttet imens. Dagene leses på nytt neste gang oversikten spør
			return
		}
		time.Sleep(20 * time.Millisecond) // skånsomt mot en liten maskin
	}
}

// ---------- Brudd antennen så mens maskinen sov ----------

// maalteVed sier om programmet målte da bruddet begynte. Sto maskinen i dvale, har det ikke oversett noe.
func (l *Lager) maalteVed(s int64) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	i := sort.Search(len(l.min), func(i int) bool { return l.min[i].T > s-120 })
	return i < len(l.min) && l.min[i].T <= s+60
}

// ---------- Data brukt av fartstester som feilet ----------

// feiledeTester teller det som ble lastet ned før testen feilet. Det er brukt, og skal med i datataket.
type feiledeTester struct {
	mu  sync.Mutex
	mnd int64
	mb  float64
}

var fartFeilet feiledeTester

func (x *feiledeTester) legg(mnd int64, mb float32) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.mnd != mnd {
		x.mnd, x.mb = mnd, 0
	}
	x.mb += float64(mb)
}

func (x *feiledeTester) mbI(mnd int64) float64 {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.mnd != mnd {
		return 0
	}
	return x.mb
}

// ---------- Strømpris ----------

// prisNaa gir prisen for timen t er i. Den kan være null eller under. Døgnet klokka stilles, har 23 eller 25 timer, og
// da telles timene fra midnatt.
func prisNaa(tt []float64, t time.Time) (float64, bool) {
	i := t.Hour()
	if len(tt) != 24 {
		i = int(t.Sub(midnatt(t)) / time.Hour)
	}
	if i >= len(tt) {
		return 0, false
	}
	return tt[i], true
}

func ned2(x float64) float64 { return math.Floor(x*100+1e-6) / 100 }

// egneTimer er værvarselet for adressen, uten timene som er over. Tomt når adressen mangler eller varselet er for gammelt.
func egneTimer(na int64) []VaerTime {
	mittVaer.mu.Lock()
	defer mittVaer.mu.Unlock()
	ut := []VaerTime{}
	if mittVaer.adr == nil {
		return ut
	}
	for _, t := range mittVaer.timer {
		if t.T > na-3600 {
			ut = append(ut, t)
		}
	}
	return ut
}
