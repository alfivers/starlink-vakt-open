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

// vg.no pinges i tillegg hvert 30. sekund, som et norsk mål. Det er en vanlig nettside og ikke en måletjeneste, så den
// belastes mindre enn de to andre når mange bruker programmet (0.9.7). Navnet slås opp i DNS, og pingen går med den
// samme innebygde ping-funksjonen i operativsystemet som 1.1.1.1 og 8.8.8.8. Svarer vg.no ikke på ping,
// måles tiden til en TCP-tilkobling på port 443 i stedet. Tas ikke med i pakketap og brudd.
const (
	vgVert = "vg.no"
	vgHver = 30 // sekunder
)

func pingVG(ctx context.Context, p pinger, seq uint16) float32 {
	// Navneoppslaget gjøres 430 ms etter hele sekundet, i luka mellom pingen til vg.no og det tredje målet, så det
	// heller ikke går samtidig med en ping (heller ikke de tette pingene mens vinduet er åpent, se levende.go).
	if !ventTilFase(ctx, faseOppslagVG, time.Second) {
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
	K  int     `json:"k,omitempty"`  // hakk: korte utfall (én eller to pinger på rad) som ikke ble til brudd
	S  int     `json:"s,omitempty"`  // sene svar: kom fram, men etter ventetiden. Telles ikke som pakketap
	LA float32 `json:"la,omitempty"` // pakketap mot 1.1.1.1, prosent
	LB float32 `json:"lb,omitempty"` // pakketap mot 8.8.8.8, prosent
	D  float32 `json:"d,omitempty"`  // navneoppslag (DNS), ms
	TL float32 `json:"tl,omitempty"` // kryptert tilkobling til vg.no (TCP og TLS), ms
	Mi float32 `json:"mi,omitempty"` // raskeste ping (0.7.0), til spredningsbåndet i grafen
	Q1 float32 `json:"q1,omitempty"` // 25-persentil
	Q3 float32 `json:"q3,omitempty"` // 75-persentil
	KS int     `json:"ks,omitempty"` // av hakkene: så mange begynte da Starlink bytter satellitt
	VS bool    `json:"vs,omitempty"` // antennen varmet (snøsmelting) dette minuttet
	Mx float32 `json:"mx,omitempty"` // den tregeste pingen (0.8.1), så toppene ikke forsvinner i snittet
	AL bool    `json:"al,omitempty"` // linja gikk en annen vei enn Starlink, se reserve.go
	SN bool    `json:"sn,omitempty"` // antennen var uten nett mens reservelinja bar trafikken (0.9.13)
	SP bool    `json:"sp,omitempty"` // maskinen sparte strøm, så svartidene kan være for høye (0.9.11)
	WS int     `json:"ws,omitempty"` // Wi-Fi: signalet i prosent (0 = kabel eller ukjent). Blir på maskinen, bortsett fra det vanlige for døgnet når brukeren har sagt ja, se delhjem.go
	WF int     `json:"wf,omitempty"` // Wi-Fi: farten på koblingen til ruteren, Mbit/s
	IN bool    `json:"in,omitempty"` // IPv4 og IPv6 ble sammenlignet dette minuttet
	I4 float32 `json:"i4,omitempty"` // tilkobling over IPv4, ms (0 = ikke noe svar)
	I6 float32 `json:"i6,omitempty"` // tilkobling over IPv6, ms (0 = ikke noe svar)
}

// Brudd er en sammenhengende periode uten svar fra noen av adressene.
type Brudd struct {
	S  int64  `json:"s"`            // start, unix
	D  int    `json:"d"`            // varighet i sekunder
	K  string `json:"k,omitempty"`  // årsak: hindring, nett, antenne (fra antennen), lokal (hjemmenettet), ute (etter ruteren)
	KD string `json:"kd,omitempty"` // antennens egen kode, f.eks. OBSTRUCTED
	AL bool   `json:"al,omitempty"` // linja gikk over en reserve (ikke Starlink) da bruddet begynte, se reserve.go (0.8.5)
	// Andre: hvor mange andre vakter som hadde brudd i samme time (se nytt078.go)
	Andre *Andre `json:"andre,omitempty"`
	// Fra merknadene (merknad.go), aldri skrevet til brudd.jsonl:
	Logg bool   `json:"logg,omitempty"` // årsaken kommer fra antennens bruddlogg
	Plan bool   `json:"plan,omitempty"` // antennen fikk ny programvare under bruddet: planlagt, teller ikke i dommen (0.9.5)
	Str  string `json:"str,omitempty"`  // antennen mistet strømmen: «hus» eller «antenne», se strombrudd.go (0.9.7)
	Egen string `json:"egen,omitempty"` // brukerens valg
	Merk string `json:"merk,omitempty"` // brukerens egne ord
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
	rad      int       // tapte pinger på rad
	bruddFra int64     // når pågående brudd startet (0 = ingen)
	tapFra   int64     // når den første tapte pingen i raden ble sendt
	tapTid   time.Time // det samme med en klokke som ikke lar seg stille
	tapSist  int64     // og den siste
	lagrer   bool      // bruddet er på vei til disken: en annen tråd skal ikke lagre det en gang til
	radMin   int       // tapte på rad ved slutten av forrige minutt (brudd over minuttskiftet)
	alSist   bool      // det siste minuttet som ble lagret, gikk over en reservelinje
	bruddAL  bool      // og slik var det da bruddet som pågår, begynte

	reserve   func() bool     // går linja en annen vei enn Starlink nå?
	slNede    func() bool     // er Starlink nede mens en reservelinje bærer trafikken? (0.9.13)
	intervall func() int      // sekunder mellom pingene, valgt av brukeren (nil = standard)
	tredjeOk  atomic.Int64    // når det tredje målet sist svarte (levNaa, 0 = aldri). Følger ikke klokka på maskinen
	sendtSek  [2]atomic.Int64 // sekundet hvert mål sist ble pinget i, så den tette målingen ikke pinger det samme en gang til
	uroTil    atomic.Int64    // etter en tapt ping pinges det tettere til dette tidspunktet (levNaa)
	bareTLS   int             // så mange ganger på rad en kryptert tilkobling virket mens pingene uteble (se pingmetode.go)
	doedt     int             // 1 eller 2: målet som ikke svarer i det hele tatt mens det andre er friskt. 0 = begge svarer
	byttet    atomic.Bool     // ping-metoden er nettopp byttet: tapet fram til nå sier ingenting om linja
	vedMetode func(string)    // får beskjed når metoden byttes (nil i tester)
	starter   atomic.Bool     // venter på det første svaret etter oppstart, dvale eller bytte av nett: tapte pinger teller ikke
	utenNett  atomic.Bool     // maskinen har ikke noe nett (flymodus, kabel ute): ingenting pinges og ingenting telles som brudd
	forrigeMs [2]float64      // siste svartid per mål, for jitter over minuttskiftet (bare brukt av målerløkken)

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

// pingeren gir metoden som er valgt, eller nil før målingene har startet.
func (m *Maaler) pingeren() (pinger, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.p, m.metode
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
	sent bool // svaret kom, men etter ventetiden: regnes som sent, ikke som tapt
	oppe bool // et tredje mål svarte samtidig: linja var oppe, det var målet som ikke svarte
}

// senGrense er hvor lenge det ventes på et svar som er for sent til å telle (pingTimeout), før pingen regnes som tapt.
const senGrense = 3 * time.Second

// tredjeMaal (Quad9) pinges bare når de to vanlige målene ikke svarer. Svarer det, er linja oppe, og det erklæres ikke brudd.
var tredjeMaal = net.IPv4(9, 9, 9, 9)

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
	var klokke klokkeVakt
	var seq uint16
	var i int
	vsvar := make(chan float32, 2)
	var rekke pingRekke
	samler := minuttSamler{start: time.Now().Truncate(time.Minute)}
	lagre := func(ff []ferdigMinutt) {
		for _, f := range ff {
			m.lagreMinutt(f.start, f.buf, f.v)
		}
	}
	var start oppstart
	start.begynn(time.Now()) // rett etter innlogging er ikke Wi-Fi alltid klar
	m.starter.Store(true)
	behandle := func(ss []pingSvar) {
		for _, s := range ss {
			hopp := start.hopp(s)
			m.starter.Store(start.venter)
			if hopp {
				continue
			}
			m.registrer(&s)
			monster15.legg(s.tid, s.ms)
			levende.legg(levA+s.maal, s.tid.Unix(), s.ms)
			lagre(samler.legg(s))
		}
	}
	// stans kalles når maskinen selv har stått stille eller byttet nett. Pingene som gikk tapt på vei inn i det, sier
	// ingenting om linja, og de første etterpå telles ikke før nettet har svart.
	stans := func(t time.Time) {
		if !m.avbrytUtenNett() {
			samler.glemTap()
		}
		m.radMin, m.forrigeMs = 0, [2]float64{}
		m.mu.Lock()
		m.bareTLS = 0 // tellingen gjaldt nettet maskinen var på
		m.mu.Unlock()
		start.begynn(t)
		m.starter.Store(true)
	}
	adr, pauset := "", false
	var tlsSist, icmpIgjen time.Time
	for {
		select {
		case <-ctx.Done():
			// Et brudd som pågår når programmet stopper (avslutning, omstart, oppdatering), er målt fram til siste
			// tapte ping. Uten dette forsvant det fra loggen, typisk når brukeren startet på nytt fordi nettet var nede.
			m.avbryt(true)
			lagre(samler.alt())
			return
		case <-tick:
			tick = neste()
			t := time.Now()
			behandle(rekke.foreldet(t)) // skal ikke skje: en ping som aldri ble meldt, får ikke holde de andre igjen
			lagre(samler.moden(t))
			if d := t.Unix() - sistSek; sistSek > 0 && (d > dvaleGrense || d < -5) { // sov maskinen, eller ble klokka stilt?
				if s := klokke.steg(t.Unix(), oppeSek()); s != 0 {
					m.flyttBrudd(s)
					sistSek += s
				}
			} else if sistSek == 0 || t.Unix()%3600 == 0 {
				klokke.steg(t.Unix(), oppeSek())
			}
			if sistSek > 0 && t.Unix()-sistSek > dvaleGrense {
				// Maskinen sov: et brudd som pågikk, er bare målt fram til den sovnet. Resten vet vi ikke noe om.
				stans(t)
				nettPaaNytt()
			}
			if maalPause.Load() {
				m.avbryt(!pauset)
				if !pauset {
					pauset = true
					lagre(samler.alt())
					m.radMin, m.forrigeMs = 0, [2]float64{}
				}
				sistSek = t.Unix()
				continue
			}
			pauset = false
			m.mu.Lock()
			if m.rad > 0 { // en ping uteble: er det maskinen som er koblet fra?
				nettPaaNytt()
			}
			m.mu.Unlock()
			if !harNett() { // maskinen selv er uten nett: det er ikke et brudd på linja
				if !m.utenNett.Swap(true) {
					stans(t)
				} else {
					start.begynn(t) // svar som kommer inn etterpå, skal heller ikke telle
				}
				sistSek = t.Unix()
				continue
			}
			m.utenNett.Store(false)
			if ny := egenAdr(); ny != adr { // Wi-Fi til kabel, et annet nett, eller VPN av og på
				if adr != "" {
					stans(t)
				}
				m.nyLinje()
				adr, icmpIgjen = ny, t.Add(10*time.Second)
			}
			if m.byttet.Swap(false) {
				stans(t)
			}
			p, metode := m.pingeren()
			if metode == "tcp" && t.After(icmpIgjen) { // er vanlig ping sluppet fri igjen?
				icmpIgjen = t.Add(icmpProevHver)
				go m.proevIcmp()
			}
			// Brukeren velger hvor ofte hvert mål pinges (2, 5, 10, 30 eller 60 sekunder). 1.1.1.1 pinges på
			// starten av hver periode og 8.8.8.8 midt i den, så de aldri går samtidig. Uteblir et svar, pinges det
			// hvert sekund (annenhver gang mot hvert mål) til linja svarer igjen, så et brudd som er oppdaget, måles
			// på sekundet. Et brudd som både starter og slutter mellom to pinger, kan ikke oppdages.
			sek, hver := t.Unix(), int64(m.hver())
			if levNaa() < m.uroTil.Load() && hver > 2 {
				hver = 2 // urolig linje: ping tettere i fem minutter, så hakk og brudd måles nøyaktig
			}
			m.mu.Lock()
			hurtig := m.rad > 0 || start.venter // finn raskt ut om nettet er oppe
			iBrudd := m.bruddFra > 0
			m.mu.Unlock()
			// Er det linja, eller er det pingen som er sperret? Det sees det etter også mens oppstarten venter på det første
			// svaret, ellers rekker et nett som sperrer ping, å stå som brudd i loggen før metoden byttes.
			if (iBrudd || start.venter && t.Sub(start.fra) >= sperretHver) && metode == "icmp" && t.Sub(tlsSist) >= sperretHver {
				tlsSist = t
				go m.sjekkSperret(ctx, tlsSvarer)
			}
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
				if s%max(hver, vgHver) == 0 { // vg.no: like ofte som valgt, men aldri oftere enn hvert 30. sekund
					sendVG = true
				}
			}
			if hurtig {
				maal = i % 2
				go func(seq uint16) { // det tredje målet, et halvt sekund etter, aldri samtidig med de andre
					select {
					case <-time.After(500 * time.Millisecond):
					case <-ctx.Done():
						return
					}
					if _, err := p.ping(tredjeMaal, seq, pingTimeout); err == nil {
						m.tredjeOk.Store(levNaa())
					}
				}(seq + 0x2000)
			}
			if sendVG {
				go func(seq uint16) {
					v := pingVG(ctx, p, seq+0x8000)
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
			rekke.sendt(t)
			m.sendtSek[maal].Store(sek)
			go func(maal int, seq uint16, t time.Time) {
				// Det ventes lenger enn ventetiden på svaret. Kommer det for sent, meldes pingen først som uteblitt
				// (så brudd oppdages like raskt som før) og deretter som sen, så den ikke telles som pakketap.
				type utfall struct {
					d   time.Duration
					err error
				}
				uc := make(chan utfall, 1)
				go func() { d, err := p.ping(pingMaal[maal], seq, senGrense); uc <- utfall{d, err} }()
				s := pingSvar{maal: maal, tid: t}
				meld := func() bool {
					select {
					case svar <- s:
						return true
					case <-ctx.Done():
						return false
					}
				}
				var u utfall
				select {
				case u = <-uc:
				case <-time.After(pingTimeout):
					if !meld() {
						return
					}
					if u = <-uc; u.err == nil {
						s.sent = true
						meld()
					}
					return
				}
				if u.err == nil && u.d > pingTimeout {
					if meld() {
						s.sent = true
						meld()
					}
					return
				}
				if u.err == nil {
					s.ms = float32(u.d.Seconds() * 1000)
					if s.ms < 0.01 {
						s.ms = 0.01
					}
				}
				meld()
			}(maal, seq, t)
		case v := <-vsvar:
			m.mu.Lock()
			m.sistVG = v
			m.mu.Unlock()
			levende.legg(levV, time.Now().Unix(), v)
			if v > 0 {
				samler.v = append(samler.v, float64(v))
			}
		case s := <-svar:
			if s.sent { // etterslep: pingen som alt er meldt som uteblitt, kom likevel fram
				samler.merkSen(s)
				continue
			}
			// Et tapt svar meldes først etter ventetiden, et godt med en gang. Svarene behandles i den rekkefølgen
			// pingene ble sendt, ellers nullstiller et godt svar tellingen før tapet rett foran det er kommet inn.
			behandle(rekke.inn(s))
		}
	}
}

// dvaleGrense: så mange sekunder uten en eneste runde betyr at maskinen sov eller sto stille. Rundene går hvert sekund
// også under et brudd, så linja kan ikke være årsaken. Var 90 før 0.9.0, og da kunne en kort lur bli et brudd.
const dvaleGrense = 10

// oppstartVent er hvor lenge nettet får på seg etter dvale, oppstart eller et bytte av nett. Har det ikke svart da, telles
// det som vanlig, så et ekte brudd likevel kommer med.
const oppstartVent = 30 * time.Second

// oppstart holder tapte pinger utenfor til nettet har svart første gang etter at maskinen våknet eller byttet nett.
type oppstart struct {
	venter bool
	fra    time.Time
}

func (o *oppstart) begynn(t time.Time) { o.venter, o.fra = true, t }

// hopp sier om svaret skal holdes utenfor. Første svar som kommer fram, avslutter ventingen.
func (o *oppstart) hopp(s pingSvar) bool {
	if !o.venter {
		return false
	}
	if s.ms > 0 || s.tid.Sub(o.fra) >= oppstartVent {
		o.venter = false
		return false
	}
	return true
}

// bruddGlippe: lenger enn dette (sekunder) teller ikke én tapt ping i et brudd. Under et brudd pinges det hvert sekund.
const bruddGlippe = 5

// pingRekke sørger for at svarene behandles i den rekkefølgen pingene ble sendt. Et tapt svar meldes først etter
// ventetiden (1,5 s), et godt med en gang. Uten dette kom det gode svaret etter et utfall inn før det siste tapet,
// og et utfall på 3 til 5 sekunder ble aldri et brudd, selv om minuttet fikk nedetid.
type pingRekke struct {
	ute  []time.Time // pinger som er sendt, men ikke meldt ennå
	vent []pingSvar  // svar som venter på en eldre ping
}

func (r *pingRekke) sendt(t time.Time) { r.ute = append(r.ute, t) }

// inn tar imot den første meldingen om en ping og gir svarene som nå kan behandles, eldst først.
func (r *pingRekke) inn(s pingSvar) []pingSvar {
	for i, t := range r.ute {
		if t.Equal(s.tid) {
			r.ute = append(r.ute[:i], r.ute[i+1:]...)
			break
		}
	}
	r.vent = append(r.vent, s)
	return r.klare()
}

// foreldet glemmer pinger som burde vært meldt for lengst, så de ikke holder resten igjen.
func (r *pingRekke) foreldet(na time.Time) []pingSvar {
	grense := na.Add(-pingTimeout - 2*time.Second)
	n := 0
	for _, t := range r.ute {
		if t.After(grense) {
			r.ute[n] = t
			n++
		}
	}
	if n == len(r.ute) {
		return nil
	}
	r.ute = r.ute[:n]
	return r.klare()
}

func (r *pingRekke) klare() []pingSvar {
	sort.SliceStable(r.vent, func(i, j int) bool { return r.vent[i].tid.Before(r.vent[j].tid) })
	n := 0
	for n < len(r.vent) {
		eldre := false
		for _, t := range r.ute {
			eldre = eldre || t.Before(r.vent[n].tid)
		}
		if eldre {
			break
		}
		n++
	}
	ut := append([]pingSvar(nil), r.vent[:n]...)
	r.vent = append(r.vent[:0], r.vent[n:]...)
	return ut
}

// ferdigMinutt er pingene og vg.no-tallene for ett minutt, klare til å regnes sammen.
type ferdigMinutt struct {
	start time.Time
	buf   []pingSvar
	v     []float64
}

// minuttSamler samler svarene minutt for minutt. Minuttet som nettopp er over, holdes igjen i tre sekunder (senGrense):
// et svar som kommer for sent, skal merkes i minuttet pingen ble sendt i, og ikke stå igjen som pakketap der.
type minuttSamler struct {
	start, gmlStart time.Time
	buf, gml        []pingSvar
	v, gmlV         []float64
}

func (x *minuttSamler) legg(s pingSvar) (ut []ferdigMinutt) {
	mn := s.tid.Truncate(time.Minute)
	if mn.Before(x.start.Add(-time.Minute)) && !(x.gml != nil && mn.Equal(x.gmlStart)) {
		// Klokka er stilt tilbake. Uten dette ble ingenting lagret før den var kommet dit den sto.
		*x = minuttSamler{start: mn}
	}
	if mn.After(x.start) {
		ut = x.moden(time.Time{})
		if len(x.buf) > 0 {
			x.gml, x.gmlV, x.gmlStart = x.buf, x.v, x.start
		}
		x.buf, x.v, x.start = nil, nil, mn
	}
	if x.gml != nil && mn.Equal(x.gmlStart) { // en etternøler fra minuttet som nettopp er over
		x.gml = append(x.gml, s)
		return ut
	}
	x.buf = append(x.buf, s)
	return ut
}

// merkSen: pingen er alt meldt som uteblitt, men svaret kom likevel fram.
func (x *minuttSamler) merkSen(s pingSvar) {
	for _, l := range [][]pingSvar{x.buf, x.gml} {
		for k := len(l) - 1; k >= 0; k-- {
			if l[k].maal == s.maal && l[k].tid.Equal(s.tid) {
				l[k].sent = true
				return
			}
		}
	}
}

// moden gir minuttet som er over, når det ikke lenger kan komme sene svar til det. Null-tid betyr «nå uansett».
func (x *minuttSamler) moden(na time.Time) []ferdigMinutt {
	if x.gml == nil || (!na.IsZero() && na.Before(x.gmlStart.Add(time.Minute+senGrense))) {
		return nil
	}
	ut := []ferdigMinutt{{x.gmlStart, x.gml, x.gmlV}}
	x.gml, x.gmlV = nil, nil
	return ut
}

// glemTap fjerner de tapte pingene på slutten: de gikk tapt fordi maskinen selv mistet nettet eller sovnet.
func (x *minuttSamler) glemTap() {
	kutt := func(l []pingSvar) []pingSvar {
		for len(l) > 0 && l[len(l)-1].ms == 0 {
			l = l[:len(l)-1]
		}
		return l
	}
	if x.buf = kutt(x.buf); len(x.buf) == 0 && x.gml != nil {
		x.gml = kutt(x.gml)
	}
}

// alt gir det som er samlet, også minuttet som pågår (når målingene stopper).
func (x *minuttSamler) alt() []ferdigMinutt {
	ut := x.moden(time.Time{})
	if len(x.buf) > 0 {
		ut = append(ut, ferdigMinutt{x.start, x.buf, x.v})
	}
	x.buf, x.v = nil, nil
	return ut
}

// avbryt nullstiller tellingen når målingene stopper. Et brudd som pågikk da brukeren trykket pause, er målt og
// tas vare på fram til siste ping. Mister maskinen selv nettet, vet vi ikke om linja var nede, og det forkastes.
func (m *Maaler) avbryt(taVare bool) {
	m.mu.Lock()
	var b *Brudd
	if m.lagrer {
		m.mu.Unlock()
		return
	}
	if taVare && m.bruddFra > 0 && m.tapSist > m.bruddFra {
		k, kd := m.lokal.aarsak(m.bruddFra, m.tapSist)
		b = &Brudd{S: m.bruddFra, D: int(m.tapSist - m.bruddFra), K: k, KD: kd, AL: m.bruddAL}
	}
	m.lagrer = true
	m.mu.Unlock()
	m.bruddSlutt(b)
}

// bruddSlutt lagrer bruddet (nil = ingenting å lagre) og avslutter det. Disken røres uten låsen, ellers står
// oversikten stille så lenge. Bruddet er ikke over for de andre før det ligger i lista.
func (m *Maaler) bruddSlutt(b *Brudd) {
	if b != nil {
		m.lager.leggTilBrudd(*b)
	}
	m.mu.Lock()
	m.rad, m.bruddFra, m.lagrer = 0, 0, false
	m.mu.Unlock()
}

// Ett dødt mål: minst så mange pinger mot hvert mål i minuttet, tap over doedtMaalTap prosent mot det ene og
// under friskMaalTap mot det andre.
const (
	doedtMaalMin = 5
	doedtMaalTap = 90
	friskMaalTap = 10
)

// bruddSikkert: har et brudd vart så lenge (sekunder) mens maskinen selv hadde nett, er det linja som var nede.
const bruddSikkert = 15

// avbrytUtenNett brukes når maskinen selv mister nettet (Wi-Fi eller kabel). De første sekundene går pingene tapt
// uten at linja er nede, så et kort brudd forkastes. Et brudd som alt var bekreftet over lengre tid, er målt og tas
// vare på fram til siste ping. Ellers ville et ekte brudd forsvunnet når brukeren startet ruteren på nytt.
func (m *Maaler) avbrytUtenNett() (tattVare bool) {
	m.mu.Lock()
	sikkert := m.bruddFra > 0 && m.tapSist-m.bruddFra >= bruddSikkert
	m.mu.Unlock()
	m.avbryt(sikkert)
	return sikkert
}

// klokkeVakt skiller en klokke som ble stilt, fra en maskin som sov. Tiden maskinen har vært på, går også i dvale, men følger ikke
// klokka. Flytter tidspunktet den ble slått på seg, er det altså klokka som ble stilt.
type klokkeVakt struct{ paa int64 }

// steg gir hvor mange sekunder klokka ble stilt siden sist (0 = ikke stilt, eller ukjent).
func (k *klokkeVakt) steg(na, oppe int64) int64 {
	if oppe <= 0 {
		return 0
	}
	forr := k.paa
	k.paa = na - oppe
	if s := k.paa - forr; forr != 0 && (s > 5 || s < -5) {
		return s
	}
	return 0
}

func oppeSek() int64 { return int64(maskinOppe().Seconds()) }

// flyttBrudd retter tidspunktene i et brudd som pågår, når klokka stilles.
func (m *Maaler) flyttBrudd(sek int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rad == 0 && m.bruddFra == 0 {
		return
	}
	if m.bruddFra > 0 {
		m.bruddFra += sek
	}
	m.tapFra += sek
	m.tapSist += sek
}

// nyLinje ser etter på nytt om linja går en annen vei enn Starlink, når maskinen har byttet adresse. Ellers ble et brudd
// rett etter at VPN ble slått av eller på, ført på linja det forrige minuttet gikk over.
func (m *Maaler) nyLinje() {
	if m.reserve == nil {
		return
	}
	glemVpn()
	al := m.reserve() // spør måleren selv, så låsen kan ikke være holdt
	m.mu.Lock()
	m.alSist = al
	m.mu.Unlock()
}

func (m *Maaler) registrer(s *pingSvar) {
	if b, over := m.tell(s); over {
		m.bruddSlutt(b)
	}
}

// tell fører én ping. over er sann når pingen avslutter et brudd, og b er bruddet som skal lagres.
func (m *Maaler) tell(s *pingSvar) (b *Brudd, over bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sist[s.maal] = s.ms
	m.sistTid = s.tid.Unix()
	if s.ms == 0 {
		if m.doedt != s.maal+1 { // et mål som aldri svarer, er ikke et tegn på en urolig linje
			m.uroTil.Store(levNaa() + int64(5*time.Minute))
		}
		// Svarte det tredje målet nettopp, er linja oppe: da er det målet som ikke svarer, ikke linja.
		sist := m.tredjeOk.Load()
		s.oppe = sist != 0 && levNaa()-sist < int64(3*time.Second)
	} else {
		m.bareTLS = 0
		if m.doedt == s.maal+1 {
			m.doedt = 0
		}
	}
	if s.ms == 0 && !s.oppe {
		m.rad++
		t := s.tid.Unix()
		if m.rad == 1 || t < m.tapFra {
			m.tapFra, m.tapTid = t, s.tid
		}
		m.tapSist = t
		if m.rad == bruddGrense {
			// Den første tapte pingen kan være flere sekunder eldre enn de neste: da gjelder den.
			m.bruddFra, m.bruddAL = m.tapFra, m.alSist
		}
		return nil, false
	}
	m.rad = 0
	if m.bruddFra > 0 && !m.lagrer {
		// Ble klokka stilt under bruddet (en Raspberry Pi får riktig tid først når nettet er oppe), regnes starten ut fra lengden.
		if varte := int64(s.tid.Sub(m.tapTid).Seconds()); m.bruddFra == m.tapFra && varte > 0 && (s.tid.Unix()-m.bruddFra-varte > 5 || s.tid.Unix()-m.bruddFra-varte < -5) {
			m.bruddFra = s.tid.Unix() - varte
		}
		if d := int(s.tid.Unix() - m.bruddFra); d > 0 { // er klokka stilt tilbake under bruddet, vet vi ikke hvor lenge det varte
			k, kd := m.lokal.aarsak(m.bruddFra, s.tid.Unix())
			b = &Brudd{S: m.bruddFra, D: d, K: k, KD: kd, AL: m.bruddAL}
		}
		m.lagrer = true
		return b, true
	}
	return nil, false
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
	mn.D, mn.TL = ekstra.minutt()
	mn.IN, mn.I4, mn.I6 = ekstra.minuttVeier()
	if m.reserve != nil {
		mn.AL = m.reserve()
		mn.SN = mn.AL && m.slNede != nil && m.slNede()
	}
	m.mu.Lock()
	m.alSist = mn.AL // et brudd som begynner nå, hører til linja dette minuttet gikk over
	switch {
	case doedtMaal(mn.LA, mn.LB, buf):
		m.doedt = 1
	case doedtMaal(mn.LB, mn.LA, buf):
		m.doedt = 2
	default:
		m.doedt = 0
	}
	m.mu.Unlock()
	mn.VS = m.lokal.varmer()
	mn.SP = stromSpar.Load()
	mn.WS, mn.WF = m.lokal.wifiMinutt()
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
	var tapt, hakk, sene, bytte int
	var o, herSek float64 // sekunder med brudd, og sekundene i raden av tapte pinger så langt i dette minuttet
	// Hver tapt ping i et brudd teller for tiden fram til neste ping, så summen blir like lang som bruddet selv.
	// (Før ble pingene talt. Den første tapte ligger ofte flere sekunder før de neste, og da ble summen for lav.)
	glippe := func(i int) float64 {
		if i+1 >= len(buf) {
			return 1
		}
		return math.Min(math.Max(buf[i+1].tid.Sub(buf[i].tid).Seconds(), 0), bruddGlippe)
	}
	var radFra time.Time // når raden av tapte pinger begynte
	var nMaal, tMaal [2]int
	var jsum float64
	var jn int
	var forrige [2]float64
	if forrigeInn != nil {
		forrige = *forrigeInn
	}
	her := 0 // tapte på rad i dette minuttet (resten av raden er alt telt i forrige minutt)
	for i, s := range buf {
		vSum += vekt(i)
		nMaal[s.maal]++
		if s.ms == 0 && s.oppe { // målet svarte ikke, men linja var oppe: pakketap mot målet, ikke brudd
			tMaal[s.maal]++
			vTapt += vekt(i)
			rad, her, herSek = 0, 0, 0
			continue
		}
		if s.ms == 0 {
			if s.sent {
				sene++ // kom fram for sent: teller i bruddet, men ikke som tapt pakke
			} else {
				tapt++
				tMaal[s.maal]++
				vTapt += vekt(i)
			}
			if rad == 0 {
				radFra = s.tid
			}
			rad++
			her++
			herSek += glippe(i)
			if rad == bruddGrense {
				o += herSek
			} else if rad > bruddGrense {
				o += glippe(i)
			}
			continue
		}
		if rad > 0 && rad < bruddGrense {
			hakk++
			if vedSatellittbytte(radFra) {
				bytte++
			}
		}
		rad, her, herSek = 0, 0, 0
		v := float64(s.ms)
		alle = append(alle, v)
		per[s.maal] = append(per[s.maal], v)
		if forrige[s.maal] > 0 {
			jsum += math.Abs(v - forrige[s.maal])
			jn++
		}
		forrige[s.maal] = v
	}
	mn := Minutt{N: len(buf), L: float32(100 * vTapt / vSum), O: int(math.Round(o)), K: hakk, S: sene, KS: bytte}
	if len(alle) > 0 {
		mn.Mi, mn.Q1, mn.Q3 = float32(persentil(alle, 0)), float32(persentil(alle, 25)), float32(persentil(alle, 75))
		mn.Mx = float32(persentil(alle, 100))
	}
	if nMaal[0] > 0 {
		mn.LA = float32(100 * float64(tMaal[0]) / float64(nMaal[0]))
	}
	if nMaal[1] > 0 {
		mn.LB = float32(100 * float64(tMaal[1]) / float64(nMaal[1]))
	}
	// Svarer det ene målet nesten aldri mens det andre svarer nesten alltid, er det målet som er borte (sperret,
	// nede eller kapret av ruteren), ikke linja. Da gjelder tapet mot det friske målet, så ingen får falskt varsel.
	if nMaal[0] >= doedtMaalMin && nMaal[1] >= doedtMaalMin {
		frisk := -1
		if mn.LA >= doedtMaalTap && mn.LB <= friskMaalTap {
			mn.L, frisk = mn.LB, 1
		} else if mn.LB >= doedtMaalTap && mn.LA <= friskMaalTap {
			mn.L, frisk = mn.LA, 0
		}
		if frisk >= 0 { // hver tapte ping mot det døde målet så ut som et hakk på linja
			mn.K = min(mn.K, tMaal[frisk])
			mn.KS = min(mn.KS, mn.K)
		}
	}
	mn.A = float32(median(per[0]))
	mn.B = float32(median(per[1]))
	if mn.A == 0 && mn.B > 0 && mn.LA >= doedtMaalTap && mn.LB <= friskMaalTap {
		mn.A = mn.B // 1.1.1.1 er sperret på dette nettet: pingen til 8.8.8.8 er pingen på linja. LA sier fortsatt fra
	}
	mn.X = float32(persentil(alle, 95))
	if jn > 0 {
		mn.J = float32(jsum / float64(jn))
	}
	if forrigeInn != nil {
		*forrigeInn = forrige
	}
	return mn, rad
}

// vedSatellittbytte: Starlink legger om hvilke satellitter som brukes på sekund 12, 27, 42 og 57 i hvert
// minutt. Et hakk som begynner innen ett sekund fra disse, er trolig et bytte og ikke en feil.
func vedSatellittbytte(t time.Time) bool {
	if t.IsZero() {
		return false
	}
	r := t.Unix() % 15
	return r >= 11 && r <= 13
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
	faseOppslagVG = 430 * time.Millisecond // og navnet slås opp her, sekundet før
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

// pingetNaa sier om den vanlige målingen har pinget dette målet i dette sekundet. Den tette målingen (levende.go)
// spør før den sender, så samme mål aldri får to pinger rett etter hverandre, heller ikke når linja er urolig.
func (m *Maaler) pingetNaa(maal int, sek int64) bool { return m.sendtSek[maal].Load() == sek }

// pingValg er hvor ofte brukeren kan velge å pinge, i sekunder. Standard er hvert 5. sekund.
var pingValg = map[int]bool{2: true, 5: true, 10: true, 30: true, 60: true}

const standardPingHver = 5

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
