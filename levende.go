// Den levende forsiden (0.8.3): ett tall per sekund for de siste 15 minuttene, til ringene og grafene øverst i
// oversikten. Mens vinduet er åpent på denne maskinen, måles det hvert sekund. Lukkes det, stopper den tette
// målingen etter noen sekunder, og programmet går tilbake til takten brukeren har valgt.
//
// De ekstra målingene brukes bare på skjermen. De lagres ikke, teller ikke i statistikken og sendes aldri.
package main

import (
	"context"
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	levSek     = 900 // så mange sekunder huskes
	levHold    = 6 * time.Second
	levHistSek = 10 // så ofte leses antennens egen historikk mens vinduet er åpent
	levVGSek   = 10
	levDishSek = 2
	faseLev    = 120 * time.Millisecond // etter hele sekundet, der de vanlige pingene går
)

// Feltene, i samme rekkefølge som i web/levende.js.
const (
	levNed  = iota // trafikk gjennom antennen, Mbit/s
	levOpp         //
	levPCN         // trafikk på denne maskinen, Mbit/s
	levPCO         //
	levRut         // ping til ruteren, ms (0 = ikke svar)
	levWatt        // antennens strømforbruk
	levPop         // antennens ping til Starlink-punktet, ms (0 = ikke svar)
	levPtap        // antennens pakketap, prosent
	levA           // ping til 1.1.1.1
	levB           // ping til 8.8.8.8
	levV           // ping til vg.no
	levFelt
)

type levPunkt struct {
	t int64
	v [levFelt]float32 // -1 = ikke målt
}

type Levende struct {
	mu   sync.Mutex
	p    [levSek]levPunkt
	rev  int // øker når eldre sekunder er fylt inn, så siden henter alt på nytt
	dish *DishStatus
	til  atomic.Int64 // siden ble sist spurt etter, pluss levHold (levNaa)
	gaar atomic.Bool
}

var levende = &Levende{}

// levNaa er tiden siden programmet startet, i nanosekunder. Den følger ikke klokka på maskinen, så den tette målingen
// stopper som den skal også når klokka stilles.
var levStart = time.Now()

func levNaa() int64 { return int64(time.Since(levStart)) }

func (l *Levende) legg(felt int, t int64, v float32) {
	l.mu.Lock()
	l.sett(felt, t, v)
	l.mu.Unlock()
}

// sett krever at l.mu er låst. Gir true når feltet ikke hadde noen verdi fra før.
func (l *Levende) sett(felt int, t int64, v float32) bool {
	if t <= 0 || math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return false
	}
	p := &l.p[t%levSek]
	// Plassen er brukt av et nyere sekund når den ligger én runde foran. Ligger den lenger foran, er klokka stilt
	// tilbake, og da gjelder det nye.
	if d := p.t - t; d > 0 && d < 2*levSek {
		return false
	}
	if p.t != t {
		p.t = t
		for i := range p.v {
			p.v[i] = -1
		}
	}
	ny := p.v[felt] < 0
	p.v[felt] = v
	return ny
}

// fraStatus fører tallene fra antennens status.
func (l *Levende) fraStatus(s DishStatus) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.dish = &s
	l.sett(levNed, s.Tid, s.Ned)
	l.sett(levOpp, s.Tid, s.Opp)
	l.sett(levPtap, s.Tid, s.PopTap)
	if s.PopPing > 0 || s.PopTap >= 100 {
		l.sett(levPop, s.Tid, s.PopPing)
	}
}

// dishSekunder er listene i antennens historikk: ett tall per sekund, i en ringbuffer.
type dishSekunder struct {
	teller                    uint64
	tap, ping, ned, opp, watt []float32
}

func tolkDishSekunder(b []byte) (d dishSekunder) {
	var h []byte
	if !pbLes(b, func(nr, wt int, v uint64, x []byte) {
		if nr == 2006 && wt == 2 {
			h = x
		}
	}) || h == nil {
		return d
	}
	var inn []float32
	pbLes(h, func(nr, wt int, v uint64, x []byte) {
		switch nr {
		case 1:
			if wt == 0 {
				d.teller = v
			}
		case 1001:
			d.tap = pbFloater(d.tap, wt, v, x, 4000)
		case 1002:
			d.ping = pbFloater(d.ping, wt, v, x, 4000)
		case 1003:
			d.ned = pbFloater(d.ned, wt, v, x, 4000)
		case 1004:
			d.opp = pbFloater(d.opp, wt, v, x, 4000)
		case 1010:
			inn = pbFloater(inn, wt, v, x, 4000)
		case 1012:
			d.watt = pbFloater(d.watt, wt, v, x, 4000)
		}
	})
	if len(d.watt) == 0 {
		d.watt = inn
	}
	return d
}

// fraHistorikk fyller inn sekundene antennen husker. na er tidspunktet for det siste av dem.
func (l *Levende) fraHistorikk(na int64, d dishSekunder) {
	l.mu.Lock()
	defer l.mu.Unlock()
	eldre := false
	les := func(felt int, liste []float32, lag func(x float32, i uint64) (float32, bool)) {
		n := uint64(len(liste))
		if n == 0 {
			return
		}
		for k := uint64(0); k < min(d.teller, n, levSek); k++ { // k sekunder tilbake
			i := (d.teller - 1 - k) % n
			v, ok := lag(liste[i], i)
			if ok && l.sett(felt, na-int64(k), v) && k > 20 {
				eldre = true
			}
		}
	}
	mbit := func(x float32, _ uint64) (float32, bool) { return x / 1e6, x >= 0 && x < 1e10 }
	les(levNed, d.ned, mbit)
	les(levOpp, d.opp, mbit)
	les(levWatt, d.watt, func(x float32, _ uint64) (float32, bool) { return x, x > 0.5 && x < 1000 })
	// Tap og ping godtas bare når tallene er rimelige: en annen programvare kan legge noe annet i feltene.
	les(levPtap, d.tap, func(x float32, _ uint64) (float32, bool) { return x * 100, x >= 0 && x <= 1 })
	les(levPop, d.ping, func(x float32, i uint64) (float32, bool) {
		if i < uint64(len(d.tap)) && d.tap[i] == 1 {
			return 0, true // alt gikk tapt dette sekundet
		}
		return x, x > 0 && x < 10000
	})
	if eldre {
		l.rev++
	}
}

// siden gir sekundene fra og med fra, eldst først. Tomme sekunder hoppes over.
func (l *Levende) siden(fra, na int64) [][]float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	ut := [][]float64{}
	for t := max(fra, na-levSek+1); t <= na; t++ {
		p := &l.p[t%levSek]
		if t < 0 || p.t != t {
			continue
		}
		rad := make([]float64, 1, levFelt+1)
		rad[0] = float64(t)
		for _, v := range p.v {
			rad = append(rad, math.Round(float64(v)*10)/10)
		}
		ut = append(ut, rad)
	}
	return ut
}

// byteSiden legger sammen trafikken etter et tidspunkt, så «i dag» teller videre mellom avlesningene.
func (l *Levende) byteSiden(t, na int64) (ned, opp float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range l.p {
		if p.t > t && p.t <= na {
			ned += math.Max(0, float64(p.v[levNed])) * 1e6 / 8
			opp += math.Max(0, float64(p.v[levOpp])) * 1e6 / 8
		}
	}
	return ned, opp
}

func (a *App) apiLevende(ctx context.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if fraMaskinen(r) && a.godtatt() && r.URL.Query().Get("hvil") == "" { // bare vinduet på maskinen selv setter i gang den tette målingen
			levende.til.Store(levNaa() + int64(levHold))
			a.startLevende(ctx)
		}
		na := time.Now().Unix()
		fra, _ := strconv.ParseInt(r.URL.Query().Get("siden"), 10, 64)
		rev, _ := strconv.Atoi(r.URL.Query().Get("rev"))
		levende.mu.Lock()
		naaRev, d := levende.rev, levende.dish
		levende.mu.Unlock()
		if rev != naaRev {
			fra = 0
		}
		p := levende.siden(fra-20, na)
		ut := map[string]any{"na": na, "rev": naaRev, "p": p}
		if fraMaskinen(r) { // forbruket vises bare på maskinen selv, som i /api/forbruk
			kn, ko, _ := a.linjeKap(na)
			ut["data"] = forbruket.idag(time.Unix(na, 0), kn, ko)
		} else { // og trafikken sekund for sekund er det samme som forbruket
			for _, rad := range p {
				for _, f := range []int{levNed, levOpp, levPCN, levPCO} {
					rad[1+f] = -1
				}
			}
		}
		if d != nil && na-d.Tid < 30 {
			ut["dish"] = map[string]any{"hindret": d.HindretNaa || d.Aarsak == "OBSTRUCTED", "aarsak": d.Aarsak, "hindring": d.Hindring, "signal": d.Signal}
		}
		svarJSON(w, ut)
	}
}

// tettMaal er det den tette målingen trenger å vite om hjemmenettet.
func (l *Lokal) tettMaal() (ruter net.IP, antenne, web bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.paa {
		return nil, false, false
	}
	return l.ruter, l.dish != nil, l.web
}

// startLevende setter i gang den tette målingen hvis den ikke går. Ble det spurt på nytt akkurat idet løkka ga seg,
// starter den igjen.
func (a *App) startLevende(ctx context.Context) {
	if !levende.gaar.CompareAndSwap(false, true) {
		return
	}
	go func() {
		a.levendeLokke(ctx)
		levende.gaar.Store(false)
		if ctx.Err() == nil && levNaa() <= levende.til.Load() {
			a.startLevende(ctx)
		}
	}()
}

// levendeLokke måler hvert sekund så lenge vinduet er åpent. Pingene spres over sekundet, så de aldri går samtidig
// med hverandre eller med de vanlige.
func (a *App) levendeLokke(ctx context.Context) {
	var seq uint16
	var dishOpptatt, pcOpptatt atomic.Bool
	var teller pcTeller
	nesteHist := time.Time{}
	for ventTilFase(ctx, faseLev, time.Second) {
		na := time.Now()
		if levNaa() > levende.til.Load() {
			return
		}
		sek := na.Unix()
		if maalPause.Load() || !harNett() || a.maal.starter.Load() || batteriSpar.Load() && sek%5 != 0 {
			continue
		}
		p, metode := a.maal.pingeren()
		if p == nil {
			continue
		}
		seq++
		// ping sender én ping litt ut i sekundet. Kommer det ikke svar, føres 0.
		ping := func(felt int, etter time.Duration, f func() (time.Duration, error)) {
			go func() {
				select {
				case <-time.After(etter):
				case <-ctx.Done():
					return
				}
				d, err := f()
				if err != nil {
					levende.legg(felt, sek, 0)
					return
				}
				levende.legg(felt, sek, float32(math.Max(d.Seconds()*1000, 0.1)))
			}()
		}
		nr := 0xC000 + seq%0x1000
		hverInt, hurtig := a.maal.tempo()
		hver := int64(hverInt)
		if metode == "icmp" || sek%2 == 0 { // TCP-måling åpner en tilkobling hver gang, så den går sjeldnere
			if !a.maal.pingetNaa(0, sek) { // ellers har den vanlige pingen nettopp gått
				ping(levA, 0, func() (time.Duration, error) { return p.ping(pingMaal[0], nr, pingTimeout) })
			}
			if !a.maal.pingetNaa(1, sek) {
				ping(levB, 110*time.Millisecond, func() (time.Duration, error) { return p.ping(pingMaal[1], nr, pingTimeout) })
			}
		}
		if sek%levVGSek == 0 && sek%max(hver, vgHver) != 0 {
			go func() {
				levende.legg(levV, sek, pingVG(ctx, p, nr))
			}()
		}
		ruter, antenne, web := a.lokal.tettMaal()
		if ruter != nil && !ruterTur(sek, hverInt, hurtig) {
			go func() {
				select {
				case <-time.After(620 * time.Millisecond):
				case <-ctx.Done():
					return
				}
				if d, svarte, maalt := a.lokal.maalRuter(p, ruter, nr, !hurtig); svarte {
					levende.legg(levRut, sek, float32(math.Max(d.Seconds()*1000, 0.1)))
				} else if maalt {
					levende.legg(levRut, sek, 0)
				}
			}()
		}
		if pcOpptatt.CompareAndSwap(false, true) {
			go func() {
				defer pcOpptatt.Store(false)
				if ned, opp, ok := teller.les(); ok {
					levende.legg(levPCN, sek, ned)
					levende.legg(levPCO, sek, opp)
				}
			}()
		}
		if antenne && sek%levDishSek == 0 && dishOpptatt.CompareAndSwap(false, true) {
			hist := na.After(nesteHist)
			if hist {
				nesteHist = na.Add(levHistSek * time.Second)
			}
			go func() {
				defer dishOpptatt.Store(false)
				if s, err := hentDish(ctx, web); err == nil {
					levende.fraStatus(s)
				}
				if hist {
					if b, err := spoerDish(ctx, web, dishSporHist); err == nil {
						levende.fraHistorikk(time.Now().Unix(), tolkDishSekunder(b))
					}
				}
			}()
		}
	}
}

// ---------- Trafikken på denne maskinen ----------

// pcMaks er byte per sekund (2,4 Gbit/s): mer enn dette er en teller som er nullstilt, ikke trafikk. Grensen er lav
// fordi en nullstilt teller på 32 bit ellers kan se ut som en som har gått rundt.
const pcMaks = 3e8

// pcTeller regner ut farten fra tellerne nettverkskortet selv har. Leses bare, og bare mens vinduet er åpent.
type pcTeller struct {
	navn     string
	indeks   int
	funnet   time.Time
	inn, ut  uint64
	tid      time.Time
	harForst bool
}

func (c *pcTeller) les() (ned, opp float32, ok bool) {
	na := time.Now()
	if na.Sub(c.funnet) > 30*time.Second {
		k := utKortet()
		c.funnet = na
		if k == nil {
			c.navn, c.harForst = "", false
		} else if k.Name != c.navn {
			c.navn, c.indeks, c.harForst = k.Name, k.Index, false
		}
	}
	if c.navn == "" || c.harForst && na.Sub(c.tid) < pcHver {
		return 0, 0, false
	}
	inn, ut, lest := kortTeller(c.indeks, c.navn)
	if !lest {
		c.harForst = false
		return 0, 0, false
	}
	na = time.Now()
	sek := na.Sub(c.tid).Seconds()
	if c.harForst && sek > 0.2 && sek < 30 {
		ned, ok = tellerFart(c.inn, inn, sek)
		var ok2 bool
		opp, ok2 = tellerFart(c.ut, ut, sek)
		ok = ok && ok2
	}
	c.inn, c.ut, c.tid, c.harForst = inn, ut, na, true
	return ned, opp, ok
}

// tellerFart gir Mbit/s mellom to avlesninger. Windows sine tellere er på 32 bit og begynner på nytt etter 4 GB.
func tellerFart(for0, naa uint64, sek float64) (float32, bool) {
	d := naa - for0
	if naa < for0 {
		if for0 >= 1<<32 {
			return 0, false
		}
		d = naa + 1<<32 - for0
	}
	fart := float64(d) / sek
	if fart > pcMaks {
		return 0, false
	}
	return float32(fart * 8 / 1e6), true
}
