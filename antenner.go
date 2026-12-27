package main

// Flere antenner (0.9.12): hjemme og på hytta, eller en ny antenne i stedet for den gamle.
//
// Programmet kjenner igjen antennen på et avtrykk av ID-en den oppgir. Avtrykket regnes ut med en tilfeldig nøkkel som bare
// finnes på denne maskinen, så det kan ikke føres tilbake til ID-en eller sammenlignes med andre. ID-en selv lagres, vises,
// logges og sendes aldri, og avtrykket forlater ikke maskinen.
//
// Hvert sted har egen adresse, eget abonnement og egne tall. Målingene ligger i de samme filene som før. Her står bare hvilken
// antenne som svarte fra når, og tall fra andre steder enn det brukeren er på, holdes utenfor (annetSted). Er antennen ny, spør
// programmet. Til det er besvart, regnes den som samme sted, så ingenting forsvinner for den som bare har byttet antenne.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

const (
	antRad       = 2   // så mange avlesninger på rad før et bytte gjelder
	antStederMax = 20  // flere enn dette er ikke steder, men noe som er galt
	antPerMax    = 500 // perioder som tas vare på
)

// AntSted er et sted brukeren har en antenne, med det som hører til det.
type AntSted struct {
	ID     int         `json:"id"`
	Navn   string      `json:"navn"`
	Adr    *MinAdresse `json:"adr,omitempty"`
	Postnr string      `json:"postnr,omitempty"`
	Kit    string      `json:"kit,omitempty"`
	Plan   string      `json:"plan,omitempty"`
	Lat    float64     `json:"lat,omitempty"`
	Lon    float64     `json:"lon,omitempty"`
}

type antKjent struct {
	Av   string `json:"av"`
	Sted int    `json:"sted"` // 0 = brukeren har ikke svart ennå
}

type antPeriode struct {
	T  int64  `json:"t"` // fra og med
	Av string `json:"av"`
}

type antBok struct {
	mu   sync.Mutex
	fil  string
	kand string // en annen antenne enn den vi er på, sett kandN ganger på rad
	n    int

	Salt     string       `json:"salt"`
	Naa      string       `json:"naa"`  // antennen vi er på
	Sted     int          `json:"sted"` // stedet vi er på
	Spoer    bool         `json:"spoer,omitempty"`
	Igjen    bool         `json:"igjen,omitempty"` // brukeren ba selv om spørsmålet på nytt. Stedet gjelder til det er besvart
	Antenner []antKjent   `json:"antenner"`
	Steder   []AntSted    `json:"steder"`
	Perioder []antPeriode `json:"perioder"`
}

var antenner antBok

// antSalt er nøkkelen avtrykket regnes ut med. Tom = ikke lest inn ennå, og da lages ikke noe avtrykk.
var antSalt atomic.Pointer[[]byte]

// antennetrykk gjør ID-en fra antennen om til avtrykket. ID-en brukes bare her.
func antennetrykk(id []byte) string {
	s := antSalt.Load()
	if s == nil || len(id) == 0 || len(id) > 200 {
		return ""
	}
	h := hmac.New(sha256.New, *s)
	h.Write(id)
	return hex.EncodeToString(h.Sum(nil)[:8])
}

func (b *antBok) last(dir string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fil = filepath.Join(dir, "antenner.json")
	lesJSON(b.fil, 1<<20, b)
	if len(b.Salt) != 64 {
		b.Salt = tilfeldigHex(32)
		b.Naa, b.Antenner, b.Perioder, b.Spoer, b.Igjen = "", nil, nil, false, false // avtrykkene gjelder bare den gamle nøkkelen
	}
	s := []byte(b.Salt)
	antSalt.Store(&s)
	b.regnUt()
}

func (b *antBok) toem() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Naa, b.kand, b.n, b.Sted, b.Spoer, b.Igjen, b.Antenner, b.Steder, b.Perioder = "", "", 0, 0, false, false, nil, nil, nil
	b.Salt = tilfeldigHex(32)
	s := []byte(b.Salt)
	antSalt.Store(&s)
	b.regnUt()
}

// lagre skriver fila. Med b.mu holdt.
func (b *antBok) lagre() {
	if d, err := json.Marshal(b); err == nil && b.fil != "" {
		skrivTrygt(b.fil, d)
	}
}

func (b *antBok) kjent(av string) *antKjent {
	for i := range b.Antenner {
		if b.Antenner[i].Av == av {
			return &b.Antenner[i]
		}
	}
	return nil
}

func (b *antBok) sted(id int) *AntSted {
	for i := range b.Steder {
		if b.Steder[i].ID == id {
			return &b.Steder[i]
		}
	}
	return nil
}

// ---------- Tallene holdes fra hverandre ----------

type antTid struct{ fra, til int64 }

var (
	antAndre    atomic.Pointer[[]antTid] // tidene brukeren var et annet sted enn nå, sortert
	antUtgave   atomic.Int64             // teller opp når de endres, så mellomlagrede tall regnes ut på nytt
	antForAlt   = int64(1) << 62
	reSkilletAv = strings.NewReplacer("\r", " ", "\n", " ", "<", "", ">", "")
)

// stedTil er stedet antennen hører til. Er den ukjent eller ikke besvart ennå, gjelder stedet brukeren er på. Med b.mu holdt.
func (b *antBok) stedTil(av string) int {
	if k := b.kjent(av); k != nil && k.Sted != 0 {
		return k.Sted
	}
	return b.Sted
}

// utenom gir tidene som ikke hører til stedet, sortert. Med b.mu holdt.
func (b *antBok) utenom(sted int) []antTid {
	var ut []antTid
	for i, p := range b.Perioder {
		if b.stedTil(p.Av) == sted {
			continue
		}
		til := antForAlt
		if i+1 < len(b.Perioder) {
			til = b.Perioder[i+1].T
		}
		if l := len(ut); l > 0 && ut[l-1].til == p.T {
			ut[l-1].til = til
		} else {
			ut = append(ut, antTid{p.T, til})
		}
	}
	return ut
}

// regnUt lager lista over tider som hører til andre steder enn det brukeren er på. Med b.mu holdt.
func (b *antBok) regnUt() {
	ut := b.utenom(b.Sted)
	antAndre.Store(&ut)
	antUtgave.Add(1)
	glemHistorikk()
}

// annetSted er sann når en måling ble tatt et annet sted enn der brukeren er nå.
func annetSted(t int64) bool {
	p := antAndre.Load()
	return p != nil && iTidene(*p, t)
}

func iTidene(l []antTid, t int64) bool {
	i := sort.Search(len(l), func(i int) bool { return l[i].til > t })
	return i < len(l) && t >= l[i].fra
}

// stedVed er stedet målingene på et tidspunkt hører til.
func (b *antBok) stedVed(t int64) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	ut := b.Sted
	for _, p := range b.Perioder {
		if p.T > t {
			break
		}
		ut = b.stedTil(p.Av)
	}
	return ut
}

func (b *antBok) stedFor(av string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.stedTil(av)
}

// forSted gir minuttene, bruddene og fartstestene som hører til ett sted, uansett hvor brukeren er nå. Til tall som lagres
// for godt: de skal bygge på stedet de gjelder, også når de blir ferdige mens brukeren er et annet sted.
func (l *Lager) forSted(sted int, fra int64) ([]Minutt, []Brudd, []Fart) {
	antenner.mu.Lock()
	andre := antenner.utenom(sted)
	antenner.mu.Unlock()
	mm := slices.DeleteFunc(l.alleMinutter(fra), func(m Minutt) bool { return m.AL || iTidene(andre, m.T) })
	bb := slices.DeleteFunc(l.hvertBrudd(fra), func(b Brudd) bool { return b.AL || iTidene(andre, b.S) })
	l.mu.RLock()
	ff := slices.Clone(l.fart)
	l.mu.RUnlock()
	return mm, bb, slices.DeleteFunc(ff, func(f Fart) bool { return f.T < fra || iTidene(andre, f.T) })
}

// herMinutter og herBrudd er alt som er målt på dette stedet, også over en reservelinje.
func (l *Lager) herMinutter(fra int64) []Minutt {
	return slices.DeleteFunc(l.alleMinutter(fra), func(m Minutt) bool { return annetSted(m.T) })
}

func (l *Lager) herBrudd(fra int64) []Brudd {
	return slices.DeleteFunc(l.hvertBrudd(fra), func(b Brudd) bool { return annetSted(b.S) })
}

// ---------- Hvilken antenne svarer? ----------

// naa er avtrykket av antennen vi er på, også fra før programmet ble startet på nytt.
func (b *antBok) naa() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.Naa
}

type antHva int

const (
	antSamme   antHva = iota
	antNy             // en ukjent antenne: spør brukeren
	antTilbake        // en kjent antenne et annet sted
)

// sett tar imot avtrykket fra hver avlesning. sted er stedet brukeren er kommet til (ved antTilbake).
func (b *antBok) sett(av string, na int64) (hva antHva, sted int) {
	if av == "" {
		return antSamme, 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if av == b.Naa {
		b.kand, b.n = "", 0
		return antSamme, 0
	}
	if b.Naa == "" { // første gang: alt som er målt til nå, hører til her
		if b.Sted == 0 || b.sted(b.Sted) == nil {
			b.Sted = 1
			b.Steder = []AntSted{{ID: 1, Navn: "Hjemme"}}
		}
		b.Naa, b.Antenner, b.Perioder = av, []antKjent{{av, b.Sted}}, []antPeriode{{0, av}}
		b.regnUt()
		b.lagre()
		return antSamme, 0
	}
	if av != b.kand {
		b.kand, b.n = av, 0
	}
	if b.n++; b.n < antRad {
		return antSamme, 0
	}
	b.kand, b.n = "", 0
	k := b.kjent(av)
	if k == nil {
		if len(b.Antenner) >= 4*antStederMax {
			return antSamme, 0
		}
		b.Antenner = append(b.Antenner, antKjent{Av: av})
		k = &b.Antenner[len(b.Antenner)-1]
	}
	b.Naa, b.Spoer, b.Igjen = av, k.Sted == 0, false
	t := na - na%60 // minuttet som pågår, hører til den nye
	if n := len(b.Perioder); n > 0 && b.Perioder[n-1].T >= t {
		b.Perioder[n-1].Av = av // klokka er stilt, eller to bytter i samme minutt
	} else {
		b.Perioder = append(b.Perioder, antPeriode{t, av})
	}
	if n := len(b.Perioder); n > antPerMax {
		b.Perioder = slices.Clone(b.Perioder[n-antPerMax:])
	}
	switch {
	case k.Sted == 0:
		hva = antNy
	case k.Sted != b.Sted:
		hva, sted = antTilbake, k.Sted
	}
	if hva != antTilbake { // ellers regnes det ut når stedet er byttet
		b.regnUt()
	}
	b.lagre()
	return hva, sted
}

// settAntenne kalles fra antenneløkka etter hver avlesning.
func (a *App) settAntenne(av string, na int64) {
	switch hva, id := antenner.sett(av, na); hva {
	case antNy:
		log.Println("En annen antenne svarer. Brukeren blir spurt om stedet.")
		a.meld(Varsel{Type: "antenne_ny", Tittel: "Er du et nytt sted?", Tekst: "En annen antenne svarer nå. Åpne Linjevakt og svar, så blir været og tallene riktige.", Kort: "antennekort"})
	case antTilbake:
		navn := a.byttSted(id)
		hendelser.legg(Hendelse{T: na, Gruppe: "antenne", Tittel: "Nytt sted: " + navn, Tekst: "Antennen der er kjent fra før. Været og statistikken følger stedet."})
		a.meld(Varsel{Type: "antenne_sted", Tittel: "Du er på plass: " + navn, Tekst: "Været og statistikken gjelder nå dette stedet.", Kort: "k-ping"})
	}
}

// byttSted tar vare på det som gjelder stedet vi forlater, og tar i bruk det som gjelder det nye. Gir navnet på det nye.
func (a *App) byttSted(id int) string {
	mittVaer.mu.Lock()
	adr := mittVaer.adr
	mittVaer.mu.Unlock()

	antenner.mu.Lock()
	defer antenner.mu.Unlock()
	ny := antenner.sted(id)
	if ny == nil {
		return ""
	}
	til := *ny
	a.mu.Lock()
	if g := antenner.sted(antenner.Sted); g != nil && g.ID != id {
		g.Adr, g.Postnr, g.Kit, g.Plan, g.Lat, g.Lon = adr, a.cfg.Postnr, a.cfg.Kit, a.cfg.Plan, a.cfg.Lat, a.cfg.Lon
	}
	a.cfg.Postnr, a.cfg.Kit, a.cfg.Plan, a.cfg.Lat, a.cfg.Lon = til.Postnr, til.Kit, til.Plan, til.Lat, til.Lon
	a.punkt, a.sammen = nil, nil // gjelder kommunen vi forlot. Kommer på nytt ved neste sending
	a.mu.Unlock()
	antenner.Sted = id
	antenner.regnUt()
	settVarsel(nil) // varslene om været gjelder også stedet vi forlot
	settFarer(nil)
	antenner.lagre() // først: her ligger adressen til stedet vi forlater
	if err := mittVaer.sett(til.Adr); err != nil {
		log.Println("Fikk ikke byttet adresse:", err)
	}
	a.lagre()
	a.bestillSending()
	return til.Navn
}

// ---------- Svaret fra brukeren ----------

func stedNavn(s string) string {
	s = strings.TrimSpace(reSkilletAv.Replace(s))
	if r := []rune(s); len(r) > 40 {
		s = strings.TrimSpace(string(r[:40]))
	}
	if !utf8.ValidString(s) {
		return ""
	}
	return s
}

// svar tar imot svaret på kortet. nytt er stedet som skal tas i bruk (0 = bli der vi er).
func (b *antBok) svar(valg, navn string, id int) (nytt int, why string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := b.kjent(b.Naa)
	navn = stedNavn(navn)
	if valg == "navn" {
		s := b.sted(b.Sted)
		if s == nil || navn == "" {
			return 0, "Skriv et navn på stedet."
		}
		s.Navn = navn
		b.lagre()
		return 0, ""
	}
	if k == nil {
		return 0, "Antennen er ikke lest ennå."
	}
	switch valg {
	case "byttet": // ny antenne på samme sted
		k.Sted = b.Sted
	case "sted": // et sted vi kjenner fra før, med ny antenne
		if b.sted(id) == nil {
			return 0, "Fant ikke stedet."
		}
		k.Sted, nytt = id, id
	case "nytt":
		if navn == "" {
			return 0, "Skriv et navn på stedet, for eksempel Hytta."
		}
		if len(b.Steder) >= antStederMax {
			return 0, "Det er ikke plass til flere steder."
		}
		for _, s := range b.Steder {
			nytt = max(nytt, s.ID)
		}
		nytt++
		b.Steder = append(b.Steder, AntSted{ID: nytt, Navn: navn})
		k.Sted = nytt
	case "angre": // bare spørsmålet åpnes. Ingenting endres før brukeren har svart
		if len(b.Antenner) < 2 {
			return 0, "Programmet har bare sett én antenne."
		}
		b.Spoer, b.Igjen = true, true
		b.lagre()
		return 0, ""
	default:
		return 0, "Ukjent valg."
	}
	b.Spoer, b.Igjen = false, false
	if nytt == b.Sted {
		nytt = 0
	}
	b.regnUt()
	b.lagre()
	return nytt, ""
}

// ryddSteder fjerner steder ingen antenne hører til, etter et svar som retter på et tidligere svar.
func (b *antBok) ryddSteder() {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(b.Steder)
	b.Steder = slices.DeleteFunc(b.Steder, func(s AntSted) bool {
		return s.ID != b.Sted && !slices.ContainsFunc(b.Antenner, func(k antKjent) bool { return k.Sted == s.ID })
	})
	if len(b.Steder) != n {
		b.lagre()
	}
}

// antSvarFrist er hvor lenge sendingen venter på svar om en ny antenne. Etterpå regnes den som samme sted.
const antSvarFrist = 24 * 3600

// manglerSted sier hvorfor sendingen må vente: målinger fra et nytt sted skal ikke føres på kommunen vi kom fra.
func (a *App) manglerSted(na int64) string {
	a.mu.Lock()
	tomt := a.cfg.Postnr == ""
	a.mu.Unlock()
	antenner.mu.Lock()
	defer antenner.mu.Unlock()
	if n := len(antenner.Perioder); antenner.Spoer && n > 0 && na-antenner.Perioder[n-1].T < antSvarFrist {
		return "venter på svar: er du et nytt sted? Målingene ligger i kø"
	}
	if tomt && len(antenner.Steder) > 1 {
		return "venter på at du velger stedet. Målingene ligger i kø"
	}
	return ""
}

// sammeSted sier om de to antennene står på samme sted. Har brukeren ikke svart om den nye, er svaret nei det første døgnet.
func (b *antBok) sammeSted(gammel, ny string, na int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	m := b.kjent(ny)
	if m == nil {
		return false
	}
	if n := len(b.Perioder); m.Sted == 0 && (n == 0 || na-b.Perioder[n-1].T < antSvarFrist) {
		return false
	}
	return b.stedTil(gammel) == b.stedTil(ny)
}

// harSett er usann når avtrykket ble laget med en nøkkel som ikke finnes lenger.
func (b *antBok) harSett(av string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.kjent(av) != nil
}

// status er det oversikten på maskinen selv viser.
func (b *antBok) status() map[string]any {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Naa == "" {
		return nil
	}
	navn, andre := "", []map[string]any{}
	for _, s := range b.Steder {
		if s.ID == b.Sted {
			navn = s.Navn
		} else {
			andre = append(andre, map[string]any{"id": s.ID, "navn": s.Navn})
		}
	}
	return map[string]any{"id": b.Sted, "spoer": b.Spoer, "igjen": b.Igjen, "navn": navn, "andre": andre, "flere": len(b.Antenner) > 1}
}

func (a *App) apiAntenne(w http.ResponseWriter, _ *http.Request, b []byte) {
	var inn struct {
		Valg string `json:"valg"`
		Navn string `json:"navn"`
		ID   int    `json:"id"`
	}
	if json.Unmarshal(b, &inn) != nil {
		svarJSON(w, map[string]any{"ok": false, "why": "Ugyldig svar."})
		return
	}
	nytt, why := antenner.svar(inn.Valg, inn.Navn, inn.ID)
	if why != "" {
		svarJSON(w, map[string]any{"ok": false, "why": why})
		return
	}
	if nytt != 0 {
		a.byttSted(nytt)
	}
	if inn.Valg != "angre" && inn.Valg != "navn" {
		antenner.ryddSteder()
	}
	svarJSON(w, map[string]any{"ok": true, "velg_sted": inn.Valg == "nytt"})
}
