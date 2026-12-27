package main

// Hendelsesloggen (0.7.0): alt som skjer med linja, antennen, hjemmenettet og programmet, samlet på ett sted.
// Loggen ligger bare på maskinen. Ingenting av den sendes til starlink.iversenonline.no.

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	hendelseMaks  = 3000       // linjer som huskes
	hendelseAlder = 90 * 86400 // eldre enn dette kastes
	hendelseHull  = 30 * 86400 // er det så langt mellom to hendelser, kan klokka ha stått feil
)

// Hendelse er én linje i loggen. Gruppe er brudd, kvalitet, antenne, nett eller program.
type Hendelse struct {
	T      int64  `json:"t"`
	Gruppe string `json:"g"`
	Tittel string `json:"tittel"`
	Tekst  string `json:"tekst,omitempty"`
	Alvor  bool   `json:"alvor,omitempty"`
	Slag   string `json:"slag,omitempty"` // hva slags hendelse fra antennen (se anthendelser.go)
	Raad   string `json:"raad,omitempty"` // hva det betyr, og hva man bør gjøre
	Tall   []Tall `json:"tall,omitempty"` // det vi visste om linja og antennen akkurat da
}

type Logg struct {
	mu  sync.Mutex
	fil string
	l   []Hendelse

	nye  int   // linjer i fila med de nyeste hendelsene, se skriving.go
	tomt int64 // når brukeren sist tømte loggen (også i innstillingene, så det huskes etter omstart)
}

var hendelser = &Logg{}

func (g *Logg) last(fil string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.fil = fil
	var l []Hendelse
	if b, err := lesDatafil(fil); err == nil && len(b) < 4<<20 && json.Unmarshal(b, &l) != nil {
		l = nil
	}
	n := len(l)
	lesLinjer(g.nyFil(), func(b []byte) {
		var h Hendelse
		if json.Unmarshal(b, &h) != nil || h.T == 0 {
			return
		}
		g.nye++
		// Gikk strømmen rett etter at hele loggen var skrevet, står hendelsen begge steder.
		if !slices.ContainsFunc(l[:n], func(x Hendelse) bool { return x.T == h.T && x.Tittel == h.Tittel && x.Tekst == h.Tekst }) {
			l = append(l, h)
		}
	})
	if len(l) > n {
		slices.SortStableFunc(l, func(a, b Hendelse) int { return cmp.Compare(a.T, b.T) })
	}
	g.l = append(l, g.l...)
}

// skrivHele skriver hele loggen på nytt og tømmer fila med de nyeste. Kalles med låsen holdt.
func (g *Logg) skrivHele() {
	if b, err := json.Marshal(g.l); err == nil && skrivTrygt(g.fil, b) == nil {
		os.Remove(g.nyFil())
		g.nye = 0
	}
}

func (g *Logg) legg(x ...Hendelse) { g.leggInn(x, false) }

// leggSortert er for hendelser vi får vite om i ettertid: de skal stå på sitt eget klokkeslett.
func (g *Logg) leggSortert(x []Hendelse) { g.leggInn(x, true) }

func (g *Logg) leggInn(x []Hendelse, sorter bool) {
	if len(x) == 0 {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.l = append(g.l, x...)
	if sorter {
		slices.SortStableFunc(g.l, func(a, b Hendelse) int { return cmp.Compare(a.T, b.T) })
	}
	grense := g.l[len(g.l)-1].T - hendelseAlder
	if g.l[0].T < grense && harHull(g.l, grense) {
		grense = 0
	}
	for len(g.l) > 0 && (len(g.l) > hendelseMaks || g.l[0].T < grense) {
		g.l = g.l[1:]
	}
	if g.fil == "" {
		return
	}
	// Bare de nye linjene skrives. Hele loggen er stor, og skrives først når det har samlet seg en del.
	if g.nye += len(x); g.nye > hendelseNye {
		g.skrivHele()
		return
	}
	for _, h := range x {
		leggTilLinje(g.nyFil(), h)
	}
}

// harHull er sann når det er et langt hull i den delen av loggen som skal beholdes. Sto klokka langt fram en stund, ser
// alt fra før gammelt ut, og da kastes ingenting for alderens skyld. Har maskinen bare vært av lenge, ryddes det igjen
// når hullet selv er gammelt.
func harHull(l []Hendelse, grense int64) bool {
	for i := 1; i < len(l); i++ {
		if d := l[i].T - l[i-1].T; l[i].T >= grense && (d > hendelseHull || d < -hendelseHull) {
			return true
		}
	}
	return false
}

// husk setter når loggen sist ble tømt, slik det står i innstillingene fra forrige kjøring.
func (g *Logg) husk(tomt int64) {
	g.mu.Lock()
	g.tomt = max(g.tomt, tomt)
	g.mu.Unlock()
}

func (g *Logg) alle() []Hendelse {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]Hendelse{}, g.l...)
}

func (g *Logg) toem() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.l, g.nye, g.tomt = nil, 0, time.Now().Unix()
	if g.fil != "" {
		os.Remove(g.fil)
		os.Remove(g.nyFil())
	}
}

// antenneNavn er antennens egne varsler på norsk. Ukjente vises med navnet antennen bruker.
var antenneNavn = map[string]string{
	"motors_stuck": "motorene står fast", "thermal_shutdown": "slått av på grunn av varme", "thermal_throttle": "bremser på grunn av varme",
	"unexpected_location": "antennen er et annet sted enn ventet", "mast_not_near_vertical": "masta står skjevt",
	"slow_ethernet_speeds": "kabelen gir lav hastighet", "slow_ethernet_speeds_100": "kabelen gir bare 100 Mbit/s",
	"install_pending": "programvareoppdatering venter", "power_supply_thermal_throttle": "strømforsyningen er varm",
	"is_power_save_idle": "strømsparing er på", "low_motor_current": "lav motorstrøm", "lower_signal_than_predicted": "svakere signal enn ventet",
	"obstruction_map_reset": "hindringskartet er nullstilt", "dish_water_detected": "vann oppdaget i antennen",
	"router_water_detected": "vann oppdaget i ruteren", "upsu_router_port_slow": "porten til ruteren på strømforsyningen går sakte", "no_ethernet_link": "ingen kabelforbindelse",
}

// tilstand er det loggen ser på akkurat nå. Tomme felt betyr «vet ikke», og gir ingen hendelse.
type tilstand struct {
	Brudd    bool
	BruddFra int64
	Aarsak   string
	MaaltFra int64 // start og slutt på det siste bruddet som er lagret (0 = ingen)
	MaaltTil int64
	Antenne  string // ja eller nei
	Grunn    string // antennens egen årsak til brudd, «-» når den ikke har noen
	Varsler  []string
	HarDish  bool
	Sw       string
	Oppe     uint64
	DishTid  int64 // når antennen sist svarte
	Oppstart string
	Trykk    string // avtrykket av antennen, se antenner.go
	Ruter    string
	Wifi     string
	DNS      string
	Nettet   string // ja eller nei: om maskinen selv har nett
	Uro      string // det som er galt med kvaliteten akkurat nå, «-» når alt er i orden
	Pause    bool
	FartT    int64
	Fart     string

	// Fra antennen (dishTilstand). Tomt eller 0 = vet ikke, «-» = ingenting.
	Oppd, Strup, Gps, Svakt, Sperre, Smelting, Stromspar string
	Kabel                                                int
}

type felt struct {
	verdi, ny string
	n         int
}

// overvaker husker forrige tilstand, så bare endringer havner i loggen.
type overvaker struct {
	felt     map[string]*felt
	varsler  []string
	harDish  bool
	brudd    bool
	bruddFra int64
	aarsak   string // årsaken til bruddet som pågår, så langt vi vet
	oppe     uint64
	fartT    int64
	sist     int64
	ro       int64 // til da holdes feil fra antennen tilbake: alt må få tid til å komme i gang
}

// roSek er tiden Wi-Fi, ruter, VPN og antenne får på å komme i gang etter oppstart, dvale eller et nettbytte (0.9.1).
const roSek = 180

// kontaktKrav: så mange avlesninger på rad (hvert 5. sekund) må antennen være uten svar før det sies fra. Tre minutter.
const kontaktKrav = 36

// rolig tar bort feilene fra tilstanden, så de verken varsles eller glemmes. Varer de, kommer de når roen er over.
// Det som er i orden, slipper gjennom.
func (n tilstand) rolig(kjente []string, harDish bool) tilstand {
	if n.Antenne == "nei" {
		n.Antenne = ""
	}
	if n.Svakt == "ja" {
		n.Svakt = ""
	}
	if n.Gps == "nei" {
		n.Gps = ""
	}
	for _, f := range []*string{&n.Grunn, &n.Strup, &n.Sperre} {
		if *f != "-" {
			*f = ""
		}
	}
	n.Kabel = 0
	if harDish {
		var v []string
		for _, x := range n.Varsler {
			if slices.Contains(kjente, x) {
				v = append(v, x)
			}
		}
		n.Varsler = v
	}
	return n
}

// roTid er den samme roen for varslene om linja: den begynner på nytt når maskinen har sovet eller vært uten nett.
type roTid struct{ sist, til int64 }

func (r *roTid) steg(na int64, uten bool) bool {
	if r.sist == 0 || na-r.sist > dvaleGrense+5 || uten {
		r.til = na + roSek
	}
	r.sist = na
	return na < r.til
}

// skift sier om et felt har byttet verdi. Den nye verdien må ha stått i «krav» målinger på rad.
func (s *overvaker) skift(navn, ny string, krav int) (string, bool) {
	if ny == "" {
		return "", false
	}
	if s.felt == nil {
		s.felt = map[string]*felt{}
	}
	f := s.felt[navn]
	if f == nil {
		s.felt[navn] = &felt{verdi: ny}
		return "", false
	}
	if ny == f.verdi {
		f.ny, f.n = "", 0
		return "", false
	}
	if ny != f.ny {
		f.ny, f.n = ny, 0
	}
	f.n++
	if f.n < krav {
		return "", false
	}
	gml := f.verdi
	f.verdi, f.ny, f.n = ny, "", 0
	return gml, true
}

// bruddUferdig er hendelsen som lukker et brudd programmet ikke fikk målt slutten på.
const bruddUferdig = "Bruddet ble ikke målt ferdig"

func kl(t int64) string { return time.Unix(t, 0).Format("15:04") }

// steg sammenligner med forrige tilstand og gir hendelsene. Går hvert 5. sekund.
func (s *overvaker) steg(n tilstand, na int64) []Hendelse {
	var ut []Hendelse
	ny := func(gruppe, tittel, tekst string, alvor bool) {
		ut = append(ut, Hendelse{T: na, Gruppe: gruppe, Tittel: tittel, Tekst: tekst, Alvor: alvor})
	}
	ant := func(slag, tittel, tekst string, alvor bool) {
		ny("antenne", tittel, tekst, alvor)
		ut[len(ut)-1].Slag = slag
	}
	sov := s.sist != 0 && na-s.sist > dvaleGrense+5 // runden her går hvert 5. sekund
	if s.sist != 0 && na-s.sist > 90 {              // en kort lur er ikke verdt en linje i loggen
		ny("program", "Maskinen sov eller sto stille", "Ingen målinger fra kl. "+kl(s.sist)+" til "+kl(na)+" ("+varselVarighet(int(na-s.sist))+").", false)
	}
	s.sist = na
	if sov || n.Pause || n.Nettet == "nei" {
		s.ro = na + roSek
	}
	if na < s.ro {
		n = n.rolig(s.varsler, s.harDish)
	}
	if n.Brudd && s.brudd && n.Aarsak != "" {
		s.aarsak = n.Aarsak
	}

	if n.Brudd && !s.brudd {
		s.brudd, s.bruddFra, s.aarsak = true, n.BruddFra, n.Aarsak
		t := "Ingen svar fra nettet siden kl. " + time.Unix(n.BruddFra, 0).Format("15:04:05") + "."
		if a := varselAarsak[n.Aarsak]; a != "" {
			t += " Ser ut til å være " + a + "."
		}
		ny("brudd", "Linja falt ut", t, true)
	} else if !n.Brudd && s.brudd && sov {
		// Maskinen sov mens linja var nede. Bruddet er målt fram til den sovnet, og resten vet vi ikke noe om:
		// tiden den sov skal ikke stå som nedetid.
		s.brudd = false
		ny("brudd", bruddUferdig, "Maskinen sovnet. Var linja borte lenge før det, er bruddet målt fram til da. Noen få sekunder telles ikke som brudd.", false)
	} else if !n.Brudd && s.brudd && (n.Pause || n.Nettet == "nei") {
		// Vi måler ikke nå, så vi vet ikke om linja er tilbake. Bruddet avsluttes likevel i loggen, ellers blir
		// saken stående åpen til neste brudd tar slutt.
		s.brudd = false
		t := "Maskinen mistet selv nettet, for eksempel fordi Wi-Fi ble slått av. Var linja borte lenge før det, er bruddet målt fram til da. Noen få sekunder telles ikke som brudd."
		if n.Pause {
			t = "Målingene ble satt på pause mens linja var nede. Bruddet er målt fram til da."
		}
		ny("brudd", bruddUferdig, t, false)
	} else if !n.Brudd && s.brudd && (n.MaaltFra < s.bruddFra || n.MaaltFra > na) {
		// Måleren forkastet bruddet, så det finnes ikke i lista. Da skal det heller ikke stå som nedetid i loggen.
		s.brudd = false
		ny("brudd", bruddUferdig, "Maskinen byttet trolig nett, Wi-Fi eller VPN akkurat da. Derfor regnes det ikke som brudd på linja.", false)
	} else if !n.Brudd && s.brudd {
		s.brudd = false
		t := "Borte i " + varselVarighet(int(n.MaaltTil-s.bruddFra)) + "." // målt, ikke regnet fra runden her
		if a := varselAarsak[s.aarsak]; a != "" {
			t += " Årsak: " + a + "." // årsaken er ofte ikke kjent før bruddet har vart en stund
		}
		ny("brudd", "Linja er tilbake", t, false)
	}

	krav := 2
	if n.Nettet == "nei" {
		krav = 6 // et halvt minutt: Wi-Fi bruker litt tid etter dvale og når du bytter nett
	}
	if _, b := s.skift("nettet", n.Nettet, krav); b {
		if n.Nettet == "nei" {
			ny("nett", "Maskinen mistet nettet", "Ingen nettverksforbindelse: sjekk Wi-Fi eller kabel.", true)
		} else {
			ny("nett", "Maskinen har nett igjen", "", false)
		}
	}
	if g, b := s.skift("ruter", n.Ruter, 2); b {
		s.ro = na + roSek // nytt nett: antennen er kanskje ikke her
		ny("nett", "Byttet ruter eller nett", "Fra "+g+" til "+n.Ruter+".", false)
	}
	if g, b := s.skift("wifi", n.Wifi, 6); b {
		ny("nett", "Byttet tilkobling", "Fra "+g+" til "+n.Wifi+".", false)
	}
	if g, b := s.skift("dns", n.DNS, 1); b {
		ny("nett", "Navnetjeneren (DNS) er endret", "Fra "+g+" til "+n.DNS+".", false)
	}

	krav = 6
	if n.Antenne == "nei" {
		krav = kontaktKrav
	}
	if _, b := s.skift("antenne", n.Antenne, krav); b {
		if n.Antenne == "nei" && !n.Brudd {
			// Internett virker, så det er ikke noe å melde fra om. Det er vanlig på VPN, og når maskinen er et annet sted.
			ant("kontakt_nett", "Når ikke antennen herfra", "Internett virker, men antennen svarer ikke. Det er vanlig på VPN eller når du er på et annet nett.", false)
		} else if n.Antenne == "nei" {
			ant("kontakt", "Fikk ikke kontakt med antennen", "Antennen har ikke svart på tre minutter, og linja er nede. Sjekk at den har strøm og at kabelen sitter.", true)
		} else {
			ant("kontakt_ok", "Kontakt med antennen igjen", "", false)
		}
	}
	if n.HarDish {
		if g, b := s.skift("grunn", n.Grunn, 1); b {
			if n.Grunn != "-" {
				ant("grunn", "Antennen er ikke på nett", "Antennen oppgir: "+n.Grunn+".", true)
			} else {
				ant("grunn_ok", "Antennen er på nett igjen", "Før: "+g+".", false)
			}
		}
		if g, b := s.skift("sw", n.Sw, 1); b {
			ant("sw", "Ny programvare i antennen", "Fra "+g+" til "+n.Sw+".", false)
		}
		if s.oppe > 0 && n.Oppe > 0 && n.Oppe < s.oppe {
			t := ""
			if n.Oppstart != "" {
				t = "Årsak: " + n.Oppstart + "."
			}
			ant("omstart", "Antennen startet på nytt", t, false)
		}
		if n.Oppe > 0 {
			s.oppe = n.Oppe
		}
		if s.harDish {
			for _, v := range n.Varsler {
				if v != "is_heating" && !slices.Contains(s.varsler, v) {
					ant(v, "Antennen melder: "+antenneTekst(v), "", false)
				}
			}
			for _, v := range s.varsler {
				if v != "is_heating" && !slices.Contains(n.Varsler, v) {
					ant(v+"_ok", "Ikke lenger: "+antenneTekst(v), "", false)
				}
			}
		}
		s.antenneSkift(n, ant)
		s.harDish, s.varsler = true, append(s.varsler[:0], n.Varsler...)
	}

	if g, b := s.skift("uro", n.Uro, 1); b {
		if n.Uro != "-" {
			ny("kvalitet", n.Uro, "", true)
		} else {
			ny("kvalitet", "Linja er normal igjen", "Før: "+g+".", false)
		}
	}
	p := "nei"
	if n.Pause {
		p = "ja"
	}
	if _, b := s.skift("pause", p, 1); b {
		if n.Pause {
			ny("program", "Målingene ble satt på pause", "", false)
		} else {
			ny("program", "Målingene er i gang igjen", "", false)
		}
	}
	if n.FartT > s.fartT {
		if s.fartT != 0 {
			ny("kvalitet", "Hastighetstest", n.Fart, false)
		}
		s.fartT = n.FartT
	}
	return ut
}

func antenneTekst(v string) string {
	if t := antenneNavn[v]; t != "" {
		return t
	}
	return strings.ReplaceAll(v, "_", " ")
}

// varmeSkift følger snøsmeltingen. På meldes med en gang. Av meldes når varmen har vært borte i et kvarter,
// ellers ville det plinget av og på i snøvær.
func (s *overvaker) varmeSkift(varmer bool) (paa, endret bool) {
	if s.felt == nil || s.felt["varme"] == nil {
		s.skift("varme", "av", 1)
	}
	v, krav := "av", 180
	if varmer {
		v, krav = "på", 1
	}
	_, endret = s.skift("varme", v, krav)
	return varmer, endret
}

// les samler tilstanden fra resten av programmet.
func (a *App) les() tilstand {
	var t tilstand
	n := a.maal.naa()
	t.Brudd, t.BruddFra, t.Aarsak = n.Brudd, n.BruddFra, n.Aarsak // gruppen (hindring, nett …), ikke antennens kode
	t.MaaltFra, t.MaaltTil = a.lager.sisteBrudd()                 // etter naa: et brudd som er over, er alt lagret
	t.Nettet = "nei"
	if harNett() {
		t.Nettet = "ja"
	}
	t.Uro = "-"
	if u := varslene.aktivNaa(); u != "" {
		t.Uro = u
	}
	t.Pause = maalPause.Load()
	l := a.lokal.status()
	t.Ruter = l.Ruter
	if len(l.Vei) > 0 {
		t.Wifi = "kabel"
		if l.Wifi != nil {
			t.Wifi = strings.TrimSpace("Wi-Fi " + l.Wifi.Baand)
		}
	}
	if d := l.Dish; d != nil {
		t.Antenne, t.HarDish = "ja", true
		t.Grunn = "-"
		if d.Aarsak != "" {
			t.Grunn = d.Aarsak
		}
		t.Varsler, t.Sw, t.Oppe, t.DishTid, t.Oppstart, t.Trykk = d.Varsler, d.Sw, d.Oppe, d.Tid, d.Oppstart, d.Trykk
		dishTilstand(&t, d)
	} else if l.DishFeil != "" {
		t.Antenne = "nei"
	}
	if d := dnsSist.status(); d != nil && d.Hvem != "" {
		t.DNS = d.Hvem
		if d.Filter {
			t.DNS += " med skadevarefilter"
		}
	}
	if f := a.lager.sisteFart(); f != nil {
		t.FartT = f.T
		t.Fart = strconv.Itoa(int(f.Ned+0.5)) + " Mbit/s ned, " + strconv.Itoa(int(f.Opp+0.5)) + " Mbit/s opp, ping " + strconv.Itoa(int(f.Ping+0.5)) + " ms."
	}
	return t
}

// vakthold fører hendelsesloggen, og melder fra ved klokka når varmen på antennen går på eller av.
func (a *App) vakthold(ctx context.Context) {
	hendelser.last(filepath.Join(a.dir, "hendelser.json"))
	a.mu.Lock()
	tomt := a.cfg.LoggTomt
	a.mu.Unlock()
	hendelser.husk(tomt)
	for _, h := range a.startLogg {
		hendelser.legg(h)
	}
	na := time.Now().Unix()
	start := Hendelse{T: na, Gruppe: "program", Tittel: "Linjevakt startet", Tekst: "Versjon " + versjon + "."}
	strom := stromVakt{vanlig: a.lesSlutt()}
	maskin := maskinStartet()
	huskStrom(hendelser.alle())
	if mm := a.lager.minutter(na - 30*86400); len(mm) > 0 {
		strom.maalt = mm[len(mm)-1].T + 60
		if sist := strom.maalt; na-sist > 600 {
			start.Tekst += fmt.Sprintf(" Ingen målinger siden %s kl. %s.", time.Unix(sist, 0).Format("02.01"), kl(sist))
		}
	}
	hendelser.legg(start)
	s := overvaker{ro: na + roSek}
	korte := korteBrudd{sist: na}
	trykk := antenner.naa() // antennen fra sist, også når programmet startes et annet sted
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		if !a.godtatt() {
			continue
		}
		na = time.Now().Unix()
		n := a.les()
		if n.Trykk != "" && trykk != "" && n.Trykk != trykk { // en annen antenne: forskjellene er ikke hendelser
			s = overvaker{ro: na + roSek, sist: s.sist, brudd: s.brudd, bruddFra: s.bruddFra, aarsak: s.aarsak}
			strom = stromVakt{vanlig: true}
		}
		if n.Trykk != "" {
			trykk = n.Trykk
		}
		ut := s.steg(n, na)
		if strom.oppe == 0 && n.HarDish && n.Oppe != 0 { // en Raspberry Pi har feil klokke til nettet er oppe: regn ut på nytt til antennen er lest første gang
			maskin = maskinStartet()
		}
		h := strom.steg(n, na, maskin, batteritid.strom)
		if h != nil { // sier det samme som «Antennen startet på nytt», og mer
			ut = append(slices.DeleteFunc(ut, func(x Hendelse) bool { return x.Slag == "omstart" }), *h)
		}
		varsler := antVarsler(ut, n.Brudd)
		if paa, endret := s.varmeSkift(a.lokal.varmer()); endret && n.HarDish {
			v := Varsel{Type: "varme_av", Tittel: "Varmen på antennen er av", Tekst: "Antennen har sluttet å smelte snø og bruker vanlig strøm igjen.", Kort: hendelseKort(na)}
			if paa {
				v = Varsel{Type: "varme_paa", Tittel: "Varmen på antennen er på", Tekst: "Antennen smelter snø eller is. Den bruker mer strøm så lenge det varer.", Kort: hendelseKort(na)}
			}
			ut = append(ut, Hendelse{T: na, Gruppe: "antenne", Tittel: v.Tittel, Tekst: v.Tekst, Slag: v.Type})
			varsler = append(varsler, v)
		}
		medTall(ut, a.hendelseTall)
		hendelser.legg(ut...)
		if k := korte.steg(a.lager.hvertBrudd(min(korte.sist, na)), s.bruddFra, na, na < s.ro); k != nil {
			hendelser.leggSortert([]Hendelse{*k})
		}
		if h != nil {
			huskStrom(hendelser.alle())
			glemHistorikk()
		}
		for _, v := range varsler { // etter at hendelsen er lagret, så et raskt trykk finner den
			a.meld(v)
		}
	}
}
