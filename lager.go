package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Lager tar vare på målingene lokalt, som tekstfiler med én måling per linje (JSON):
//
//	data/maal/AAAA-MM-DD.jsonl   ett minutt per linje
//	data/brudd.jsonl, data/fart.jsonl
//
// De siste 31 dagene ligger også i minnet. Dagfiler eldre enn 400 dager, eller det brukeren har valgt, slettes.
type Lager struct {
	dir     string
	mu      sync.RWMutex
	startet int64 // siste minutt som var målt da programmet startet
	min     []Minutt
	brudd   []Brudd
	fart    []Fart
	vaer    map[int64]Vaer // været i kommunen per time (fra serveren)
	merk    map[int64]Merknad

	behold  atomic.Int32 // dager dagfilene beholdes, se settBehold
	filLaas sync.Mutex   // fila og lista med brudd og fartstester endres samtidig

	ventMu sync.Mutex
	vent   []Minutt // minutter som ikke er skrevet ennå, se skriving.go

	snittMu sync.Mutex // snittene øverst i oversikten, se snittene.go
	snitt   *snittTall
	snittNr [5]int64
}

const (
	minnetDager = 31
	beholdDager = 400
)

// Fart er én fartstest. Mbit/s og millisekunder.
type Fart struct {
	T    int64   `json:"t"`
	Ned  float32 `json:"ned"`
	Opp  float32 `json:"opp"`
	Ping float32 `json:"ping"`
	MB   float32 `json:"mb"`             // datamengde testen brukte
	PNed float32 `json:"pned,omitempty"` // ping mens nedlastingen pågikk (under last, «bufferbloat»)
	POpp float32 `json:"popp,omitempty"` // ping mens opplastingen pågikk
	Colo string  `json:"colo,omitempty"` // Cloudflare-datasenteret testen gikk mot (f.eks. OSL)
	AL   bool    `json:"al,omitempty"`   // testen gikk en annen vei enn Starlink. Sendes ikke
	// Resten er fra 0.9.11 og blir på maskinen, se fartTilSending
	KO string `json:"ko,omitempty"` // kabel eller wifi
	WS int    `json:"ws,omitempty"` // Wi-Fi: signal i prosent
	WF int    `json:"wf,omitempty"` // Wi-Fi: farten på koblingen til ruteren, Mbit/s
	WB string `json:"wb,omitempty"` // Wi-Fi: båndet
	UB bool   `json:"ub,omitempty"` // langt under det vanlige: testet en gang til
	// Fra 0.9.15, også bare på maskinen: hva selve maskinen og kabelen gjorde under testen
	SB int  `json:"sb,omitempty"` // strømmer som falt ut underveis
	LF int  `json:"lf,omitempty"` // kabel: farten kortet er koblet med, Mbit/s
	LH bool `json:"lh,omitempty"` // kabel: halv dupleks
	RF int  `json:"rf,omitempty"` // feil på vei inn til kortet mens testen gikk
	LT int  `json:"lt,omitempty"` // det meste denne maskinen kan måle, Mbit/s (eldre Raspberry Pi)
	KS bool `json:"ks,omitempty"` // ned langt under opp uten at pingen steg: se på kabelen
}

func nyttLager(dir string) *Lager {
	l := &Lager{dir: dir, vaer: map[int64]Vaer{}}
	os.MkdirAll(filepath.Join(dir, "maal"), 0o700)
	naa := time.Now()
	grense := naa.AddDate(0, 0, -minnetDager)
	for _, d := range dagerTil(grense, naa) {
		lesLinjer(l.dagFil(d), func(b []byte) {
			var m Minutt
			if json.Unmarshal(b, &m) == nil && m.T > 0 {
				l.min = append(l.min, m)
			}
		})
	}
	sort.Slice(l.min, func(i, j int) bool { return l.min[i].T < l.min[j].T })
	if n := len(l.min); n > 0 && l.min[n-1].T <= naa.Unix()+7*86400 {
		l.startet = l.min[n-1].T
	}
	lesLinjer(filepath.Join(dir, "brudd.jsonl"), func(b []byte) {
		var x Brudd
		if json.Unmarshal(b, &x) == nil && x.S > 0 {
			l.brudd = append(l.brudd, x)
		}
	})
	lesLinjer(filepath.Join(dir, "fart.jsonl"), func(b []byte) {
		var x Fart
		if json.Unmarshal(b, &x) == nil && x.T > 0 {
			l.fart = append(l.fart, x)
		}
	})
	gamle := 0
	lesLinjer(filepath.Join(dir, "vaer.jsonl"), func(b []byte) {
		var x Vaer
		if json.Unmarshal(b, &x) == nil && x.T > grense.Unix() {
			l.vaer[x.T] = x
		} else {
			gamle++
		}
	})
	if gamle > 31*24 { // bare den siste måneden brukes: skriv fila på nytt, så den ikke vokser for alltid
		var ny bytes.Buffer
		for _, v := range l.alleVaer(0) {
			if b, err := json.Marshal(v); err == nil {
				ny.Write(append(b, '\n'))
			}
		}
		skrivTrygt(filepath.Join(dir, "vaer.jsonl"), ny.Bytes())
	}
	l.lesMerknader()
	return l
}

// dagerTil gir hver dag fra og med fra til og med til, alle kl. 12. Det klokkeslettet finnes alltid. Mellom kl. 02 og 03
// finnes ikke når klokka stilles fram, og en runde som begynte der, kom en time for sent resten av veien og mistet dagen i dag.
func dagerTil(fra, til time.Time) []time.Time {
	kl12 := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, t.Location()) }
	var ut []time.Time
	for d := kl12(fra); !d.After(kl12(til)); d = d.AddDate(0, 0, 1) {
		ut = append(ut, d)
	}
	return ut
}

func (l *Lager) dagFil(d time.Time) string {
	return filepath.Join(l.dir, "maal", d.Format("2006-01-02")+".jsonl")
}

// lesLinjer går gjennom filen linje for linje. En linje som er ødelagt eller altfor lang (f.eks. etter et
// strømbrudd) hoppes over, og resten av filen leses som vanlig.
func lesLinjer(p string, f func([]byte)) {
	fh, err := os.Open(p)
	if err != nil {
		return
	}
	defer fh.Close()
	r := bufio.NewReaderSize(fh, 64<<10)
	forLang := false
	for {
		b, fortsetter, err := r.ReadLine()
		if err != nil {
			return
		}
		if !fortsetter && !forLang {
			f(bytes.Trim(b, "\x00"))
		}
		forLang = fortsetter
	}
}

// linjeKo holder linjer som ikke kom på disken (full disk, låst fil). De prøves igjen ved neste skriving og ved avslutning.
var linjeKo struct {
	sync.Mutex
	l []ventendeLinje
}

type ventendeLinje struct {
	fil string
	b   []byte
}

const linjeKoMaks = 3000 // to døgn med minutter

func leggTilLinje(p string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	linjeKo.Lock()
	defer linjeKo.Unlock()
	linjeKo.l = append(linjeKo.l, ventendeLinje{p, append(b, '\n')})
	tomLinjeKo()
}

// tomLinjeKo skriver det som venter. Feiler en fil, prøves den ikke igjen i samme runde, og linjene beholdes i rekkefølge.
// Kalles med låsen holdt.
func tomLinjeKo() {
	var igjen []ventendeLinje
	feil := map[string]bool{}
	for _, x := range linjeKo.l {
		if feil[x.fil] || !leggTilBytes(x.fil, x.b) {
			feil[x.fil] = true
			igjen = append(igjen, x)
		}
	}
	linjeKo.l = igjen[max(0, len(igjen)-linjeKoMaks):]
}

func skrivLinjeKo() {
	linjeKo.Lock()
	defer linjeKo.Unlock()
	tomLinjeKo()
}

// leggTilBytes legger hele linjer til slutt i fila. Svaret er usant bare når ingenting kom på disken, så det samme
// trygt kan prøves en gang til.
func leggTilBytes(p string, b []byte) bool {
	skrivLaas.Lock()
	defer skrivLaas.Unlock()
	if skrivStengt {
		return true
	}
	fh, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		meldSkrivefeil(p, err)
		return false
	}
	if st, err := fh.Stat(); err == nil && st.Size() > 0 {
		var siste [1]byte
		if _, err := fh.ReadAt(siste[:], st.Size()-1); err == nil && siste[0] != '\n' {
			b = append([]byte{'\n'}, b...) // forrige linje ble avbrutt: ikke ødelegg denne også
		}
	}
	n, err := fh.Write(b)
	if e := fh.Close(); err == nil {
		err = e
	}
	if err != nil {
		meldSkrivefeil(p, err)
	}
	return err == nil || n > 0
}

func (l *Lager) leggTilMinutt(m Minutt) {
	l.mu.Lock()
	if na := time.Now().Unix(); m.T <= na { // klokka sto en stund i framtida: minuttene derfra er feil
		n := len(l.min)
		for n > 0 && l.min[n-1].T > na+120 {
			n--
		}
		l.min = l.min[:n]
	}
	var forrige int64
	if n := len(l.min); n > 0 {
		forrige = l.min[n-1].T
	}
	l.mu.Unlock()
	if m.T <= forrige {
		return // klokka har gått bakover (f.eks. Raspberry Pi uten klokke ved oppstart): hopp over
	}
	if forrige > 0 && time.Unix(forrige, 0).YearDay() != time.Unix(m.T, 0).YearDay() {
		l.ryddTrygt() // ny dag: også en maskin som står på i årevis, rydder
	}
	l.skrivMinutt(m)
	l.mu.Lock()
	l.min = append(l.min, m)
	grense := time.Now().AddDate(0, 0, -minnetDager).Unix()
	i := 0
	for i < len(l.min) && l.min[i].T < grense {
		i++
	}
	if i > 0 {
		// Bare vinduet flyttes. Før ble hele lista (rundt 45 000 minutter) kopiert hvert minutt etter 31 dagers drift.
		// Plassen foran frigjøres neste gang append må utvide lista. Leserne får alltid egne kopier.
		l.min = l.min[i:]
	}
	l.mu.Unlock()
}

// klokkeSikker er sann når et svar fra nettet har vist at klokka på maskinen går riktig. Da gjelder ikke vernet under: det siste
// lagrede minuttet kan ligge fram i tid fordi klokka gikk feil den gangen.
var klokkeSikker atomic.Bool

// sjekkKlokke leser klokkeslettet i svaret fra en nettjener.
func sjekkKlokke(dato string, na time.Time) {
	if t, err := http.ParseTime(dato); err == nil && na.Sub(t).Abs() < 2*time.Minute {
		klokkeSikker.Store(true)
	}
}

// leggTilBrudd lagrer et brudd. Er det over før siste minutt som var målt da programmet startet, går klokka feil (en Raspberry Pi
// uten nett etter strømbrudd). Da vet vi ikke når bruddet var, og et brudd på feil tid er verre enn ett som mangler.
func (l *Lager) leggTilBrudd(b Brudd) {
	if b.S+int64(b.D) < l.startet && !klokkeSikker.Load() {
		log.Println("Et brudd ble ikke lagret: klokka på maskinen går trolig feil.")
		return
	}
	l.filLaas.Lock()
	defer l.filLaas.Unlock()
	leggTilLinje(filepath.Join(l.dir, "brudd.jsonl"), b)
	l.mu.Lock()
	l.brudd = append(l.brudd, b)
	l.mu.Unlock()
}

func (l *Lager) leggTilFart(f Fart) {
	l.filLaas.Lock()
	defer l.filLaas.Unlock()
	leggTilLinje(filepath.Join(l.dir, "fart.jsonl"), f)
	l.mu.Lock()
	l.fart = append(l.fart, f)
	l.mu.Unlock()
}

// leggTilVaer tar vare på været for én time. Samme time kommer bare én gang til fila.
func (l *Lager) leggTilVaer(v Vaer) {
	l.mu.Lock()
	_, finnes := l.vaer[v.T]
	if !finnes {
		l.vaer[v.T] = v
	}
	l.mu.Unlock()
	if !finnes {
		leggTilLinje(filepath.Join(l.dir, "vaer.jsonl"), v)
	}
}

func (l *Lager) alleVaer(fra int64) []Vaer {
	l.mu.RLock()
	defer l.mu.RUnlock()
	var ut []Vaer
	for t, v := range l.vaer {
		if t >= fra {
			ut = append(ut, v)
		}
	}
	sort.Slice(ut, func(i, j int) bool { return ut[i].T < ut[j].T })
	return ut
}

// minutter returnerer en kopi av minuttene fra og med tidspunktet, uten dem som gikk over en reservelinje.
func (l *Lager) minutter(fra int64) []Minutt { return utenReserve(l.alleMinutter(fra)) }

// alleMinutter tar også med minuttene over en reservelinje. Bare til grafen og eksporten.
func (l *Lager) alleMinutter(fra int64) []Minutt {
	l.mu.RLock()
	defer l.mu.RUnlock()
	i := sort.Search(len(l.min), func(i int) bool { return l.min[i].T >= fra })
	return append([]Minutt(nil), l.min[i:]...)
}

// alleBrudd gir bruddene fra og med tidspunktet, uten dem som kom mens linja gikk over en reservelinje. Slik
// holdes de utenfor tallene for Starlink, på samme måte som minuttene (se minutter og alleMinutter).
func (l *Lager) alleBrudd(fra int64) []Brudd { return l.bruddFra(fra, false) }

// hvertBrudd tar også med bruddene over en reservelinje. Til loggen og varslene, der alt som skjedde skal med.
func (l *Lager) hvertBrudd(fra int64) []Brudd { return l.bruddFra(fra, true) }

// sisteBrudd gir start og slutt på det siste bruddet som er lagret, også over en reservelinje. 0 = ingen.
func (l *Lager) sisteBrudd() (fra, til int64) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if n := len(l.brudd); n > 0 {
		b := l.brudd[n-1]
		return b.S, b.S + int64(b.D)
	}
	return 0, 0
}

func (l *Lager) bruddFra(fra int64, medReserve bool) []Brudd {
	sw, strom := swSkifter(), lesStromMerker() // før låsen tas, så de to låsene aldri holdes samtidig
	l.mu.RLock()
	defer l.mu.RUnlock()
	var ut []Brudd
	for _, b := range l.brudd {
		if b.S >= fra && (medReserve || !b.AL && !annetSted(b.S)) {
			b = l.medMerknad(b)
			if b.Plan = planlagtBrudd(b, sw); !b.Plan {
				b.Str = stromBrudd(b, strom)
			}
			ut = append(ut, b)
		}
	}
	return ut
}

// hverLagret går gjennom alle minuttene som er lagret, eldst først, rett fra dagfilene. Minnet har bare den siste
// måneden, så eksporten leser herfra. Minuttene over en reservelinje er med.
func (l *Lager) hverLagret(f func(Minutt)) {
	l.skrivVentende()
	navn, _ := filepath.Glob(filepath.Join(l.dir, "maal", "????-??-??.jsonl"))
	sort.Strings(navn)
	for _, p := range navn {
		lesLinjer(p, func(b []byte) {
			var m Minutt
			if json.Unmarshal(b, &m) == nil && m.T > 0 {
				f(m)
			}
		})
	}
}

func (l *Lager) alleFart(fra int64) []Fart {
	l.mu.RLock()
	defer l.mu.RUnlock()
	var ut []Fart
	for _, f := range l.fart {
		if f.T >= fra && !annetSted(f.T) {
			ut = append(ut, f)
		}
	}
	return ut
}

func (l *Lager) sisteFart() *Fart {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if len(l.fart) == 0 {
		return nil
	}
	f := l.fart[len(l.fart)-1]
	return &f
}

// ryddMinst: så mange dager må det være målt innenfor tiden som beholdes, før programmet rydder av seg selv.
const ryddMinst = 7

// ryddTrygt er ryddingen som går av seg selv, ved oppstart og hver natt. Står klokka på maskinen langt fram i tid
// (en Pi uten klokkebrikke, feil ved tidssynk), ser alle målingene for gamle ut. Derfor ryddes det bare når det finnes
// minst en uke med ferske dager. Endrer brukeren selv hvor lenge målingene beholdes, ryddes det med en gang (rydd).
func (l *Lager) ryddTrygt() {
	grense := time.Now().AddDate(0, 0, -l.beholdNaa()).Format("2006-01-02")
	ents, _ := os.ReadDir(filepath.Join(l.dir, "maal"))
	ferske := 0
	for _, e := range ents {
		if n := e.Name(); len(n) == 16 && strings.HasSuffix(n, ".jsonl") && n[:10] >= grense {
			ferske++
		}
	}
	if ferske >= ryddMinst {
		l.rydd()
	}
}

// rydd sletter dagfiler som er eldre enn brukeren har valgt. Rører bare filer med riktig navn i egen mappe.
func (l *Lager) rydd() {
	l.mu.Lock()
	gammelt := time.Now().AddDate(0, 0, -minnetDager).Unix()
	for t := range l.vaer {
		if t < gammelt {
			delete(l.vaer, t)
		}
	}
	l.mu.Unlock()
	d := l.beholdNaa()
	if d < beholdDager { // bare den som har valgt kortere tid, mister gamle brudd og fartstester
		l.ryddLister(time.Now().AddDate(0, 0, -d).Unix())
	}
	grense := time.Now().AddDate(0, 0, -d).Format("2006-01-02")
	ents, _ := os.ReadDir(filepath.Join(l.dir, "maal"))
	for _, e := range ents {
		n := e.Name()
		if len(n) == 16 && strings.HasSuffix(n, ".jsonl") && n[:10] < grense {
			os.Remove(filepath.Join(l.dir, "maal", n))
		}
	}
	glemHistorikk() // ellers viser halvåret og året dager som nettopp er slettet
}

// slettAlt fjerner alle lokale målinger (brukes av «Slett dataene mine»).
func (l *Lager) slettAlt() {
	l.ventMu.Lock()
	l.vent = nil
	l.ventMu.Unlock()
	l.mu.Lock()
	l.min, l.brudd, l.fart, l.vaer = nil, nil, nil, map[int64]Vaer{}
	l.merk = map[int64]Merknad{}
	l.mu.Unlock()
	os.RemoveAll(filepath.Join(l.dir, "maal"))
	os.Remove(filepath.Join(l.dir, "brudd.jsonl"))
	os.Remove(filepath.Join(l.dir, "fart.jsonl"))
	os.Remove(filepath.Join(l.dir, "sendt.json"))
	os.Remove(filepath.Join(l.dir, "vaer.jsonl"))
	os.Remove(filepath.Join(l.dir, "kobletest.json"))
	os.Remove(l.merknadFil())
	merkene.toem()
	antenner.toem()
	toemHjemme()
}
