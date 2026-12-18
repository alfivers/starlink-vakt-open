package main

import (
	"context"
	"math"
	"net"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// De eneste adressene programmet pinger. Faste i koden, kan ikke endres utenfra.
var pingMaal = [2]net.IP{net.IPv4(1, 1, 1, 1).To4(), net.IPv4(8, 8, 8, 8).To4()}

// vg.no pinges i tillegg hvert 10. sekund, som et norsk mål. Navnet slås opp i DNS, og pingen går med den
// samme innebygde ping-funksjonen i operativsystemet som 1.1.1.1 og 8.8.8.8. Svarer vg.no ikke på ping,
// måles tiden til en TCP-tilkobling på port 443 i stedet. Tas ikke med i pakketap og brudd.
const vgVert = "vg.no"

func pingVG(ctx context.Context, p pinger, seq uint16) float32 {
	// Navneoppslaget gjøres 150 ms etter hele sekundet, så det heller ikke går samtidig med en ping.
	if !ventTilFase(ctx, 150*time.Millisecond, time.Second) {
		return 0
	}
	c, stopp := context.WithTimeout(ctx, 2*time.Second)
	defer stopp()
	ips, err := net.DefaultResolver.LookupIP(c, "ip4", vgVert)
	if err != nil || len(ips) == 0 {
		return 0
	}
	ip := ips[0].To4()
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() {
		return 0 // et svar som peker inn på hjemmenettet godtas ikke
	}
	// Navneoppslaget er ferdig. Vent til vg.no sin faste plass i sekundet, så pingen ikke går samtidig med andre.
	if !ventTilFase(ctx, fasePingVG, time.Second) {
		return 0
	}
	d, err := p.ping(ip, seq, pingTimeout)
	if err != nil {
		if d, err = (tcpPinger{}).ping(ip, 0, pingTimeout); err != nil {
			return 0
		}
	}
	return float32(math.Max(d.Seconds()*1000, 0.01))
}

const (
	pingTimeout = 1500 * time.Millisecond
	bruddGrense = 3 // så mange tapte pinger på rad (sekunder) regnes som brudd
)

// pinger sender én ping og returnerer svartiden, eller en feil ved tap.
type pinger interface {
	ping(ip net.IP, seq uint16, timeout time.Duration) (time.Duration, error)
}

// Minutt er sammendraget av ett minutt. Tider i millisekunder. 0 betyr ingen svar.
type Minutt struct {
	T  int64   `json:"t"`            // starten av minuttet, unix-sekunder
	A  float32 `json:"a"`            // median mot 1.1.1.1
	B  float32 `json:"b"`            // median mot 8.8.8.8
	X  float32 `json:"x"`            // 95-persentil (de verste 5 %)
	J  float32 `json:"j"`            // jitter: snittet av endringen fra én ping til neste mot samme adresse
	L  float32 `json:"l"`            // pakketap i prosent
	O  int     `json:"o,omitempty"`  // sekunder med brudd
	N  int     `json:"n"`            // antall pinger sendt
	V  float32 `json:"v,omitempty"`  // median mot vg.no (TCP), 0 = ingen svar
	F  bool    `json:"f,omitempty"`  // fartstest gikk dette minuttet (tas ikke med i det som deles)
	R  float32 `json:"r,omitempty"`  // ruteren: median svartid
	RL float32 `json:"rl,omitempty"` // ruteren: tapte pinger i prosent
	RN bool    `json:"rn,omitempty"` // ruteren ble målt dette minuttet
	H  float32 `json:"h,omitempty"`  // antennen: andel av tiden sikten er hindret, prosent
	PP float32 `json:"pp,omitempty"` // antennen: egen ping til Starlink-punktet
	PD float32 `json:"pd,omitempty"` // antennen: tapte pinger til Starlink-punktet, prosent
	DN bool    `json:"dn,omitempty"` // antennen ble lest dette minuttet
}

// Brudd er en sammenhengende periode uten svar fra noen av adressene.
type Brudd struct {
	S  int64  `json:"s"`            // start, unix
	D  int    `json:"d"`            // varighet i sekunder
	K  string `json:"k,omitempty"`  // årsak: hindring, nett, antenne (fra antennen), lokal (hjemmenettet), ute (etter ruteren)
	KD string `json:"kd,omitempty"` // antennens egen kode, f.eks. OBSTRUCTED
}

type Maaler struct {
	p      pinger
	metode string
	lager  *Lager
	lokal  *Lokal // ruteren og antennen (kan være nil i tester)

	mu       sync.Mutex
	sist     [2]float32 // siste svartid per adresse (ms), 0 = tapt
	sistVG   float32
	sistTid  int64
	rad      int   // tapte pinger på rad
	bruddFra int64 // når pågående brudd startet (0 = ingen)
	radMin   int   // tapte på rad ved slutten av forrige minutt (brudd over minuttskiftet)

	intervall func() int // sekunder mellom pingene, valgt av brukeren (nil = standard)
	forrigeMs [2]float64 // siste svartid per mål, for jitter over minuttskiftet (bare brukt av målerløkken)

	fart     atomic.Bool // fartstest pågår
	fartSett atomic.Bool // fartstest har gått i løpet av minuttet
}

// nyMaaler sender ingenting. Ping-metoden velges først når målingene starter (etter samtykke).
func nyMaaler(l *Lager) *Maaler { return &Maaler{lager: l} }

func (m *Maaler) velgMetode() string {
	p, metode := nyPinger()
	m.mu.Lock()
	m.p, m.metode = p, metode
	m.mu.Unlock()
	return metode
}

func (m *Maaler) hentMetode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.metode
}

type pingSvar struct {
	maal int
	ms   float32 // 0 = tapt
	tid  time.Time
}

// maalPause er sann når brukeren har satt målingene på pause (systemfeltet eller innstillingene). Ingenting pinges,
// leses eller fartstestes da. Pausen oppheves når programmet startes på nytt, så den aldri blir glemt for alltid.
var maalPause atomic.Bool

func (m *Maaler) kjor(ctx context.Context) {
	svar := make(chan pingSvar, 8)
	// Pingene sendes aldri i samme øyeblikk, så de ikke påvirker hverandre: 1.1.1.1 og 8.8.8.8 annenhver gang
	// på hele sekundet, vg.no 330 ms etter, og ruteren 660 ms etter (se lokal.go).
	// Tidspunktet regnes ut fra klokka for hver runde (ikke med en fast takt som kan gli), så rekkefølgen holder
	// seg også etter dvale og når klokka justeres.
	neste := func() <-chan time.Time { return time.After(tilFase(0, time.Second)) }
	tick := neste()
	var sistSek int64
	var seq uint16
	var i int
	var buf []pingSvar
	vsvar := make(chan float32, 2)
	var vbuf []float64
	minuttStart := time.Now().Truncate(time.Minute)
	for {
		select {
		case <-ctx.Done():
			m.lagreMinutt(minuttStart, buf, vbuf)
			return
		case <-tick:
			tick = neste()
			t := time.Now()
			if maalPause.Load() {
				sistSek = t.Unix()
				continue
			}
			// Brukeren velger hvor ofte hvert mål pinges (2, 5, 10, 30 eller 60 sekunder). 1.1.1.1 pinges på
			// starten av hver periode og 8.8.8.8 midt i den, så de aldri går samtidig. Uteblir et svar, pinges det
			// hvert sekund (annenhver gang mot hvert mål) til linja svarer igjen, så et brudd som er oppdaget, måles
			// på sekundet. Et brudd som både starter og slutter mellom to pinger, kan ikke oppdages.
			sek, hver := t.Unix(), int64(m.hver())
			m.mu.Lock()
			hurtig := m.rad > 0
			m.mu.Unlock()
			fra := sistSek + 1
			if sek-fra > 5 || fra > sek {
				fra = sek // etter dvale eller klokkejustering: ikke ta igjen gamle runder
			}
			sistSek = sek
			maal, sendVG := -1, false
			for s := fra; s <= sek; s++ { // har vi mistet et sekund, tas runden som skulle gått der, nå
				if s%hver == 0 {
					maal = 0
				} else if s%hver == hver/2 {
					maal = 1
				}
				if s%max(hver, 10) == 0 { // vg.no: like ofte som valgt, men aldri oftere enn hvert 10. sekund
					sendVG = true
				}
			}
			if hurtig {
				maal = i % 2
			}
			if sendVG {
				go func(seq uint16) {
					v := pingVG(ctx, m.p, seq+0x8000)
					select {
					case vsvar <- v:
					case <-ctx.Done():
					}
				}(seq + 1)
			}
			if maal < 0 {
				continue
			}
			seq++
			i++
			go func(maal int, seq uint16, t time.Time) {
				d, err := m.p.ping(pingMaal[maal], seq, pingTimeout)
				s := pingSvar{maal: maal, tid: t}
				if err == nil {
					s.ms = float32(d.Seconds() * 1000)
					if s.ms < 0.01 {
						s.ms = 0.01
					}
				}
				select {
				case svar <- s:
				case <-ctx.Done():
				}
			}(maal, seq, t)
		case v := <-vsvar:
			m.mu.Lock()
			m.sistVG = v
			m.mu.Unlock()
			if v > 0 {
				vbuf = append(vbuf, float64(v))
			}
		case s := <-svar:
			m.registrer(s)
			if s.tid.Truncate(time.Minute).After(minuttStart) {
				m.lagreMinutt(minuttStart, buf, vbuf)
				buf, vbuf = buf[:0], vbuf[:0]
				minuttStart = s.tid.Truncate(time.Minute)
			}
			buf = append(buf, s)
		}
	}
}

func (m *Maaler) registrer(s pingSvar) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sist[s.maal] = s.ms
	m.sistTid = s.tid.Unix()
	if s.ms == 0 {
		m.rad++
		if m.rad == bruddGrense {
			m.bruddFra = s.tid.Unix() - int64(bruddGrense-1)
		}
		return
	}
	if m.bruddFra > 0 {
		k, kd := m.lokal.aarsak(m.bruddFra, s.tid.Unix())
		m.lager.leggTilBrudd(Brudd{S: m.bruddFra, D: int(s.tid.Unix() - m.bruddFra), K: k, KD: kd})
		m.bruddFra = 0
	}
	m.rad = 0
}

// Naa er det oversikten viser øverst.
type Naa struct {
	A, B, V  float32
	Tid      int64
	Brudd    bool
	BruddFra int64
	Aarsak   string // årsak til pågående brudd, så langt vi vet
	Kode     string
}

func (m *Maaler) naa() Naa {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := Naa{A: m.sist[0], B: m.sist[1], V: m.sistVG, Tid: m.sistTid, Brudd: m.bruddFra > 0, BruddFra: m.bruddFra}
	if n.Brudd {
		n.Aarsak, n.Kode = m.lokal.aarsak(m.bruddFra, time.Now().Unix())
	}
	return n
}

func (m *Maaler) lagreMinutt(start time.Time, buf []pingSvar, vbuf []float64) {
	if len(buf) < max(1, 60/m.hver()) { // hvert mål pinges én gang per periode, altså to pinger per periode
		return // for lite til et ærlig minutt (oppstart, dvale): under halvparten av pingene som skulle gått
	}
	mn, rad := sammendrag(buf, m.radMin, &m.forrigeMs)
	m.radMin = rad
	mn.T = start.Unix()
	mn.V = float32(math.Round(median(vbuf)*10) / 10)
	mn.F = m.fartSett.Swap(m.fart.Load())
	mn.R, mn.RL, mn.H, mn.PP, mn.PD, mn.RN, mn.DN = m.lokal.minuttTall(start.Unix())
	m.lager.leggTilMinutt(mn)
}

// forrige er siste svartid per mål fra minuttet før, så jitter også kan regnes når det pinges sjelden.
func sammendrag(buf []pingSvar, rad int, forrigeInn *[2]float64) (Minutt, int) {
	// Svar kan komme i en annen rekkefølge enn pingene ble sendt (et tapt svar meldes først etter ventetiden).
	buf = append([]pingSvar(nil), buf...)
	sort.SliceStable(buf, func(i, j int) bool { return buf[i].tid.Before(buf[j].tid) })
	// Hver ping teller for tiden fram til neste, så pakketapet blir riktig også når det pinges tettere under et brudd.
	vekt := func(i int) float64 {
		if i+1 >= len(buf) {
			i--
		}
		if i < 0 {
			return 1
		}
		return math.Min(math.Max(buf[i+1].tid.Sub(buf[i].tid).Seconds(), 1), 60)
	}
	var vSum, vTapt float64
	var alle []float64
	var per [2][]float64
	var tapt, o int
	var jsum float64
	var jn int
	var forrige [2]float64
	if forrigeInn != nil {
		forrige = *forrigeInn
	}
	her := 0 // tapte på rad i dette minuttet (resten av raden er alt telt i forrige minutt)
	for i, s := range buf {
		vSum += vekt(i)
		if s.ms == 0 {
			tapt++
			vTapt += vekt(i)
			rad++
			her++
			if rad == bruddGrense {
				o += her
			} else if rad > bruddGrense {
				o++
			}
			continue
		}
		rad, her = 0, 0
		v := float64(s.ms)
		alle = append(alle, v)
		per[s.maal] = append(per[s.maal], v)
		if forrige[s.maal] > 0 {
			jsum += math.Abs(v - forrige[s.maal])
			jn++
		}
		forrige[s.maal] = v
	}
	mn := Minutt{N: len(buf), L: float32(100 * vTapt / vSum), O: o}
	mn.A = float32(median(per[0]))
	mn.B = float32(median(per[1]))
	mn.X = float32(persentil(alle, 95))
	if jn > 0 {
		mn.J = float32(jsum / float64(jn))
	}
	if forrigeInn != nil {
		*forrigeInn = forrige
	}
	return mn, rad
}

func median(v []float64) float64 { return persentil(v, 50) }

func persentil(v []float64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if p == 50 && len(s)%2 == 0 {
		return (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	i := int(math.Ceil(p/100*float64(len(s)))) - 1
	if i < 0 {
		i = 0
	}
	if i >= len(s) {
		i = len(s) - 1
	}
	return s[i]
}

// tcpPinger brukes når vanlig ping (ICMP) ikke er tillatt: måler tiden det tar å åpne en forbindelse.
type tcpPinger struct{}

func (tcpPinger) ping(ip net.IP, _ uint16, timeout time.Duration) (time.Duration, error) {
	t0 := time.Now()
	c, err := net.DialTimeout("tcp4", net.JoinHostPort(ip.String(), "443"), timeout)
	if err != nil {
		return 0, err
	}
	d := time.Since(t0)
	c.Close()
	return d, nil
}

const (
	fasePingVG    = 330 * time.Millisecond // vg.no pinges så lenge etter hele sekundet
	fasePingRuter = 660 * time.Millisecond // ruteren pinges så lenge etter hele sekundet
)

// ventTilFase venter til klokka står på et helt antall perioder pluss fasen. Gir false hvis programmet
// avsluttes imens.
func ventTilFase(ctx context.Context, fase, periode time.Duration) bool {
	select {
	case <-time.After(tilFase(fase, periode)):
		return true
	case <-ctx.Done():
		return false
	}
}

// tilFase er tiden fram til klokka neste gang står på et helt antall perioder pluss fasen.
func tilFase(fase, periode time.Duration) time.Duration {
	naa := time.Now()
	neste := naa.Truncate(periode).Add(fase)
	for !neste.After(naa) {
		neste = neste.Add(periode)
	}
	return neste.Sub(naa)
}

// pingValg er hvor ofte brukeren kan velge å pinge, i sekunder. Standard er hvert 10. sekund.
var pingValg = map[int]bool{2: true, 5: true, 10: true, 30: true, 60: true}

const standardPingHver = 10

func (m *Maaler) hver() int {
	if m.intervall != nil {
		if h := m.intervall(); pingValg[h] {
			return h
		}
	}
	return standardPingHver
}

// tempo forteller resten av programmet hvor ofte det pinges, og om det akkurat nå mangler svar.
func (m *Maaler) tempo() (hver int, hurtig bool) {
	hver = m.hver()
	m.mu.Lock()
	defer m.mu.Unlock()
	return hver, m.rad > 0
}
