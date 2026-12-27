package main

// Varsler: korte meldinger som spretter opp ved klokka når noe skjer med linja.
//
// Reglene er laget for at det bare skal plinge når noe er unormalt. Korte hakk og litt ujevn ping er vanlig
// på Starlink, fordi antennen bytter satellitt hele tiden. Slikt står i loggen og grafene, uten pling.
//   - Høyst 6 varsler i timen og 20 i døgnet til sammen. De siste seks i døgnet er spart til brudd og storm.
//   - Brudd: varsles først når det har vart i 30 sekunder, høyst ett hvert kvarter. Varer et nytt brudd lenger enn kvarteret, sies det fra da. «Tilbake» sies for hvert brudd det ble varslet om.
//   - Pakketap, høy ping og høy jitter: måles over ti minutter. Ett varsel per periode med uro (ikke noe nytt før
//     linja har vært normal i en halvtime), og høyst 4 i døgnet. Ping og jitter måles mot det som er normalt på
//     akkurat denne linja de siste sju dagene, med faste gulv (100 ms ping og 50 ms jitter).
//     Gulvene bygger på 5 400 hastighetstester på Starlink: halvparten har jitter under 11 ms, 19 av 20 under 44 ms.
//   - Antennen: ny programvare høyst én gang i døgnet. Fartsgrense og treg kabel høyst én gang i uka,
//     for de varer gjerne lenge og er ofte noe brukeren selv har valgt.
//   - Andre hendelser fra antennen (anthendelser.go): den samme høyst én gang i timen, og høyst 8 i døgnet til sammen.
//   - Svakt Wi-Fi: når signalet er under 60 % og koblingen under 100 Mbit/s i ti minutter. Høyst én gang i døgnet.
//   - Høy trafikk: minst 90 % av det abonnementet gir, ned gjennom antennen i to minutter. Høyst én gang i timen.
//     Starlink-ruteren spørres da om hvem som bruker mest (hvembruker.go).
//   - Datakvote: når 80 % av brukerens egen kvote er brukt, og når den er brukt opp. Én gang hver i perioden.
//   - Ny rekord: en fartstest som slår alle de tidligere. Høyst én gang i døgnet.
//   - Strømbrudd: når antennen startet på nytt fordi strømmen var borte (strombrudd.go).
//   - Morgenoppsummering: én gang om morgenen, bare hvis noe skjedde i natt.
//   - Ny versjon når automatisk oppdatering er av: med en gang, etter ett og to døgn, så hver tredje dag.
//   - Ingenting de første tre minuttene etter start, når målingene står på pause, eller under «ikke forstyrr».
//
// Alt regnes ut på maskinen. Varslene sendes ingen steder.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	varselMaksTime = 6   // varsler som vises per time
	varselEkstra   = 4   // så mange til om brudd og storm
	varselMaksDogn = 20  // og i døgnet
	varselSpart    = 6   // av dem er så mange spart til brudd og storm
	kvalMaksDogn   = 4   // varsler om pakketap, ping og jitter per døgn
	bruddVarselSek = 30  // kortere brudd står bare i loggen
	varselLoggMaks = 100 // linjer som huskes i loggen
	tapGrense      = 3.0 // prosent pakketap over ti minutter

	varselNyttForsok = 50 * 60 // sekunder før et varsel som ikke ble vist, prøves igjen
	uroAktivRo       = 10 * 60 // så lenge må linja ha vært normal før merket ved klokka og i loggen fjernes
	uroFerdig        = 30 * 60 // og så lenge før en ny periode med uro gir et nytt varsel
)

// Varsel er én melding. Kort er kortet i oversikten som åpnes når brukeren trykker på varselet.
type Varsel struct {
	T      int64  `json:"t"`
	Type   string `json:"type"`
	Tittel string `json:"tittel"`
	Tekst  string `json:"tekst"`
	Alvor  bool   `json:"alvor,omitempty"`
	Kort   string `json:"kort,omitempty"`
	Vist   bool   `json:"vist,omitempty"`   // spratt opp ved klokka (ellers bare loggført)
	Nokkel string `json:"nokkel,omitempty"` // samme nøkkel varsles bare én gang (farevarsler)
	demp   bool   // stille om natta: loggføres, men vises ikke
	Skjerm string `json:"-"` // teksten på skjermen når den er en annen enn i loggen: gateadressen lagres og sendes aldri
}

type Varsler struct {
	mu        sync.Mutex
	fil       string
	logg      []Varsel
	ko        chan Varsel
	sist      map[string]int64 // siste varsel per gruppe
	proevd    map[string]int64 // siste varsel per gruppe som ikke ble vist (dempet eller taket nådd)
	stilleTil int64            // «ikke forstyrr» til dette tidspunktet
	aktiv     string           // det som er galt akkurat nå, til ikonet ved klokka
}

var varslene = &Varsler{ko: make(chan Varsel, 16), sist: map[string]int64{}}

var varselAarsak = map[string]string{
	"hindring": "noe sto i veien mellom antennen og satellittene",
	"nett":     "feil i Starlink-nettet",
	"antenne":  "antennen selv",
	"lokal":    "hjemmenettet (ruter, kabel eller Wi-Fi)",
	"ute":      "utenfor huset",
}

// sekunderTekst skriver «1 sekund» og «N sekunder».
func sekunderTekst(sek int) string {
	if sek == 1 {
		return "1 sekund"
	}
	return fmt.Sprintf("%d sekunder", sek)
}

func varselVarighet(sek int) string {
	switch {
	case sek < 60:
		return sekunderTekst(sek)
	case sek < 3600 && sek%60 == 0:
		return fmt.Sprintf("%d min", sek/60)
	case sek < 3600:
		return fmt.Sprintf("%d min %d sek", sek/60, sek%60)
	case sek%3600 < 60:
		return fmt.Sprintf("%d t", sek/3600)
	}
	return fmt.Sprintf("%d t %d min", sek/3600, sek%3600/60)
}

// varselRo gir gruppen et varsel hører til, og hvor lenge gruppen skal ha ro etterpå (sekunder).
func varselRo(typ string) (gruppe string, ro int64) {
	switch typ {
	case "brudd":
		return "brudd", 15 * 60
	case "tilbake":
		return "tilbake", 0
	case "tap", "ping", "jitter":
		return "kvalitet", 60 * 60
	case "morgen":
		return "morgen", 20 * 3600
	case "storm", "storm_naa":
		return typ, 0 // nøkkelen hindrer gjentak
	case "reserve", "antenne_ny", "antenne_sted":
		return typ, 0 // både når linja går en annen vei, og når den er tilbake
	case "sno", "vind", "regn", "oppdatering":
		return typ, 20 * 3600
	case "kabel_veksler", "ant_strup", "kabel":
		return typ, 7 * 24 * 3600
	case "ny_ip", "ny_punkt": // helt vanlig, og alle byttene står i loggen
		return typ, 24 * 3600
	case "varme_paa", "varme_av":
		return typ, 60 * 60
	case "hoy_bruk":
		return typ, 60 * 60
	}
	if strings.HasPrefix(typ, antVarselForan) { // hendelser fra antennen (anthendelser.go)
		return typ, 3600
	}
	return typ, 24 * 3600 // antennen: ny programvare
}

// last henter loggen fra forrige kjøring.
func (v *Varsler) last(fil string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.fil = fil
	if b, err := lesDatafil(fil); err == nil && len(b) < 1<<20 {
		var l []Varsel
		if json.Unmarshal(b, &l) == nil && len(l) <= varselLoggMaks {
			v.logg = l
			for _, x := range l { // roen holder også over en omstart
				g, _ := varselRo(x.Type)
				if !x.Vist && x.T > v.proevd[g] { // et varsel som ikke ble vist, bruker ikke opp roen
					if v.proevd == nil {
						v.proevd = map[string]int64{}
					}
					v.proevd[g] = x.T
				} else if x.Vist && x.T > v.sist[g] {
					v.sist[g] = x.T
				}
			}
		}
	}
}

func (v *Varsler) toem() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.logg, v.sist, v.proevd, v.aktiv = nil, map[string]int64{}, nil, ""
	if v.fil != "" {
		os.Remove(v.fil)
	}
}

// prov viser et prøvevarsel når brukeren ber om det. Det er usant når køen er full.
func (v *Varsler) prov() bool {
	select {
	case v.ko <- Varsel{Type: "prov", Tittel: "Prøvevarsel fra Linjevakt", Tekst: "Varslene virker. Du får beskjed her når noe skjer med linja.", Kort: "ig-varsler"}:
		return true
	default:
		return false
	}
}

// leggTil loggfører varselet og sier om det skal vises. paa er om brukeren vil ha denne typen.
func (v *Varsler) leggTil(x Varsel, paa bool, na int64) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if x.Nokkel != "" {
		for _, g := range v.logg {
			if g.Nokkel == x.Nokkel {
				return false
			}
		}
	}
	gruppe, ro := varselRo(x.Type)
	if s := v.sist[gruppe]; s != 0 && na >= s && na-s < ro { // ligger det forrige i framtida, er klokka stilt tilbake
		return false
	}
	// Ble forrige forsøk ikke vist («ikke forstyrr» eller taket nådd), prøves det igjen etter en kort stund,
	// ikke først når hele roen er over.
	if p := v.proevd[gruppe]; p != 0 && na >= p && na-p < min(ro, varselNyttForsok) {
		return false
	}
	x.T = na
	vist, kval, dogn, ant := 0, 0, 0, 0
	for _, g := range v.logg {
		if g.Vist && g.T > na-86400 {
			dogn++
			if strings.HasPrefix(g.Type, antVarselForan) || g.Type == "hoy_bruk" {
				ant++
			}
		}
		if g.Vist && g.T > na-3600 {
			vist++
		}
		if gr, _ := varselRo(g.Type); gr == "kvalitet" && g.Vist && g.T > na-86400 {
			kval++
		}
	}
	tak := varselMaksDogn
	viktig := gruppe == "brudd" || gruppe == "tilbake" || gruppe == "storm" || gruppe == "storm_naa"
	maksTime := varselMaksTime
	if viktig {
		maksTime += varselEkstra
	} else {
		tak -= varselSpart
	}
	x.Vist = paa && !x.demp && na >= v.stilleTil && dogn < tak && vist < maksTime && (gruppe != "kvalitet" || kval < kvalMaksDogn) &&
		(!strings.HasPrefix(gruppe, antVarselForan) && gruppe != "hoy_bruk" || ant < antVarselMaksDgn)
	if x.Vist || !paa {
		v.sist[gruppe] = na // vist, eller slått av av brukeren: da gjelder hele roen
	} else {
		if v.proevd == nil {
			v.proevd = map[string]int64{}
		}
		v.proevd[gruppe] = na
		for _, g := range v.logg { // det samme varselet loggføres ikke på nytt for hvert forsøk
			if g.Type == x.Type && !g.Vist && na-g.T < ro {
				return false
			}
		}
	}
	v.logg = append(v.logg, x)
	if len(v.logg) > varselLoggMaks {
		v.logg = append([]Varsel(nil), v.logg[len(v.logg)-varselLoggMaks:]...)
	}
	if v.fil != "" {
		if b, err := json.Marshal(v.logg); err == nil {
			skrivTrygt(v.fil, b)
		}
	}
	if x.Vist {
		select {
		case v.ko <- x:
		default: // køen er full: varselet står i loggen
		}
	}
	return x.Vist
}

// klar sier om roen for typen er over, så et varsel ville blitt vurdert nå.
func (v *Varsler) klar(typ string, na int64) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	gruppe, ro := varselRo(typ)
	venter := func(sist, sek int64) bool { return sist != 0 && na >= sist && na-sist < sek }
	return !venter(v.sist[gruppe], ro) && !venter(v.proevd[gruppe], min(ro, varselNyttForsok))
}

// neste gir neste varsel som skal vises, uten å vente.
func (v *Varsler) neste() (Varsel, bool) {
	select {
	case x := <-v.ko:
		return x, true
	default:
		return Varsel{}, false
	}
}

func (v *Varsler) settAktiv(t string) {
	v.mu.Lock()
	v.aktiv = t
	v.mu.Unlock()
}

func (v *Varsler) aktivNaa() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.aktiv
}

// stille slår «ikke forstyrr» på i et antall minutter. 0 slår det av, -1 betyr ut dagen.
func (v *Varsler) stille(min int) {
	na := time.Now()
	til := int64(0)
	switch {
	case min < 0:
		til = time.Date(na.Year(), na.Month(), na.Day(), 23, 59, 59, 0, na.Location()).Unix()
	case min > 0:
		til = na.Unix() + int64(min)*60
	}
	v.mu.Lock()
	v.stilleTil = til
	v.mu.Unlock()
}

func (v *Varsler) stilleNaa() int64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.stilleTil <= time.Now().Unix() {
		return 0
	}
	return v.stilleTil
}

// status er det oversikten viser: loggen (nyeste først) og om det er stille.
func (v *Varsler) status() map[string]any {
	v.mu.Lock()
	defer v.mu.Unlock()
	l := make([]Varsel, 0, 30)
	for i := len(v.logg) - 1; i >= 0 && len(l) < 30; i-- {
		l = append(l, v.logg[i])
	}
	stille := v.stilleTil
	if stille <= time.Now().Unix() {
		stille = 0
	}
	return map[string]any{"logg": l, "stille_til": stille, "aktiv": v.aktiv}
}

// meld sender et varsel gjennom reglene. Innstillingene avgjør om det vises eller bare loggføres.
func (a *App) meld(x Varsel) bool {
	a.mu.Lock()
	c := a.cfg
	a.mu.Unlock()
	paa := !c.VarselAv
	switch gruppe, _ := varselRo(x.Type); gruppe {
	case "brudd", "tilbake", "oppdatering", "reserve", "nettvalg", "antenne_ny", "antenne_sted", "rekord", "forbruk", "kvote", "ny_enhet": // de tre siste har sitt eget valg
	case "storm", "storm_naa", "sno", "vind", "regn", "sol":
		paa = paa && !c.VarselVaerAv
	case "kvalitet", "wifi_svak":
		paa = paa && !c.VarselKvalAv
	case "morgen":
		paa = paa && !c.VarselMorgenAv
	default:
		paa = paa && !c.VarselAntAv
	}
	na := time.Now()
	x.demp = c.VarselNatt && nattStille(x.Type, na)
	return varslene.leggTil(x, paa, na.Unix())
}

// kvalitetsVarsel avgjør om tallene for de siste ti minuttene er verdt et varsel. Høyst ett om gangen:
// pakketap først, så ping, så jitter. nPing og nJit er det som er normalt på linja (0 = vet ikke ennå).
func kvalitetsVarsel(tap, ping, jit, nPing, nJit float64) *Varsel {
	komma := func(x float64) string {
		s := fmt.Sprintf("%.1f", x)
		return s[:len(s)-2] + "," + s[len(s)-1:]
	}
	if tap >= tapGrense {
		return &Varsel{Type: "tap", Tittel: "Linja hakker", Tekst: komma(tap) + " % av pingene forsvant de siste 10 minuttene. Samtaler og spill kan hakke.", Alvor: true, Kort: "k-ping"}
	}
	grense := 150.0
	if nPing > 0 {
		grense = max(2.5*nPing, nPing+60, 100)
	}
	if ping >= grense {
		t := fmt.Sprintf("Pingen er %.0f ms.", ping)
		if nPing > 0 {
			t += fmt.Sprintf(" Hos deg er %.0f ms vanlig.", nPing)
		}
		return &Varsel{Type: "ping", Tittel: "Nettet svarer tregt", Tekst: t + " Videomøter og spill kan henge.", Kort: "k-ping"}
	}
	grense = 60.0
	if nJit > 0 {
		grense = max(3*nJit, 50)
	}
	if jit >= grense {
		t := fmt.Sprintf("Pingen hopper %.0f ms fram og tilbake.", jit)
		if nJit > 0 {
			t += fmt.Sprintf(" Hos deg er %.0f ms vanlig.", nJit)
		}
		return &Varsel{Type: "jitter", Tittel: "Linja er ujevn", Tekst: t + " Det merkes mest i spill og samtaler.", Kort: "k-ping"}
	}
	return nil
}

// uroVakt holder styr på en periode med dårlig kvalitet. Tallene for ti minutter kan vippe over og under grensen
// fra minutt til minutt. Uten litt treghet ville loggen fått «Linja hakker» og «Linja er normal igjen» annethvert minutt.
type uroVakt struct {
	iUro     bool
	roligFra int64  // når tallene sist ble normale (0 = de er ikke normale)
	aktiv    string // det som vises ved klokka og i loggen
}

// steg tar imot vurderingen for de siste ti minuttene (nil = alt normalt) og sier om det skal varsles.
func (u *uroVakt) steg(v *Varsel, na int64) (meld bool) {
	if v != nil {
		meld = !u.iUro
		u.iUro, u.roligFra, u.aktiv = true, 0, v.Tittel
		return meld
	}
	if !u.iUro {
		u.aktiv = ""
		return false
	}
	if u.roligFra == 0 {
		u.roligFra = na
	}
	if na-u.roligFra >= uroAktivRo {
		u.aktiv = ""
	}
	if na-u.roligFra >= uroFerdig {
		u.iUro = false
	}
	return false
}

// tiMinutter gir pakketap (snitt), ping (median) og jitter (snitt) for de siste ti hele minuttene.
// ok er false når det er for lite målt, eller når det var et langt brudd i tidsrommet (det varsles for seg). Korte brudd
// er pakketap: en linje som faller ut ti sekunder hvert femte minutt, skal det sies fra om.
func tiMinutter(mm []Minutt, na int64) (tap, ping, jit float64, ok bool) {
	var pinger []float64
	var n, nj int
	for _, m := range mm {
		if m.T < na-na%60-600 || m.T >= na-na%60 || m.N == 0 || m.F {
			continue
		}
		if m.O >= bruddVarselSek {
			return 0, 0, 0, false
		}
		n++
		tap += float64(m.L)
		if m.SP { // maskinen sparte strøm: tapet er riktig, men svartidene kan være for høye
			continue
		}
		nj++
		jit += float64(m.J)
		if p := m.A; p > 0 {
			pinger = append(pinger, float64(p))
		} else if m.B > 0 {
			pinger = append(pinger, float64(m.B))
		}
	}
	if n < 8 {
		return 0, 0, 0, false
	}
	if nj < 8 {
		return tap / float64(n), 0, 0, true
	}
	return tap / float64(n), median(pinger), jit / float64(nj), true
}

// normalt gir median ping og jitter for minuttene uten brudd. Under seks timer målt gir 0 (vet ikke ennå).
func normalt(mm []Minutt) (ping, jit float64) {
	var p, j []float64
	for _, m := range mm {
		if m.N == 0 || m.O > 0 || m.F || m.A <= 0 {
			continue
		}
		p = append(p, float64(m.A))
		j = append(j, float64(m.J))
	}
	if len(p) < 360 {
		return 0, 0
	}
	sort.Float64s(p)
	sort.Float64s(j)
	return p[len(p)/2], j[len(j)/2]
}

// nattTekst oppsummerer natta (kl. 23 til 07). Tom tekst når ingenting skjedde eller lite ble målt.
func nattTekst(mm []Minutt, brudd int) string {
	var o, n int
	var tap float64
	for _, m := range mm {
		if m.N == 0 {
			continue
		}
		n++
		o += m.O
		tap += float64(m.L)
	}
	if n < 60 {
		return ""
	}
	tap /= float64(n)
	if o < 60 && tap < 2 { // noen korte hakk i løpet av natta er helt vanlig
		return ""
	}
	t := "Ingen brudd"
	if o > 0 {
		t = fmt.Sprintf("%d brudd, til sammen %s", max(brudd, 1), varselVarighet(o))
	}
	return t + ". Pakketap " + strings.Replace(fmt.Sprintf("%.1f", tap), ".", ",", 1) + " %."
}

// varselLokke følger med på linja og antennen og melder fra etter reglene øverst i fila.
func (a *App) varselLokke(ctx context.Context) {
	varslene.last(filepath.Join(a.dir, "varsler.json"))
	var ro roTid // rett etter oppstart, dvale og nettbytte sies det ikke fra om feil. Varer feilen, kommer varselet etterpå
	var varBrudd, forste, varsletBrudd = false, true, false
	var uro uroVakt
	var bruddVist bool     // «Nettet falt ut» ble vist, så brukeren venter på «Du er på nett igjen»
	var tilbakeVenter bool // bruddet er over i målingen, og «Du er på nett igjen» venter på første ping som svarer
	var bruddFra, sisteMinutt, normalTid int64
	var nPing, nJit float64
	morgenDag := -1
	var hindringTime int64
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		iRo := ro.steg(time.Now().Unix(), maalPause.Load() || a.maal.utenNett.Load())
		if !a.godtatt() || maalPause.Load() {
			varslene.settAktiv("")
			uro.aktiv = ""
			varBrudd, varsletBrudd, bruddVist, tilbakeVenter = false, false, false, false
			continue
		}
		na := time.Now().Unix()
		n := a.maal.naa()
		if n.Tid == 0 || na-n.Tid > 150 {
			continue
		}
		if forste {
			varsletBrudd = n.Brudd // et brudd som alt pågikk da vi startet, varsles ikke
		} else {
			if !n.Brudd {
				varsletBrudd = false
			}
			// Er det under et kvarter siden forrige varsel om brudd, ventes det til roen er over. Varer bruddet da ennå, sies det fra.
			if n.Brudd && !varsletBrudd && !iRo && na-n.BruddFra >= bruddVarselSek && varslene.klar("brudd", na) {
				varsletBrudd = true
				bruddVist = a.meld(Varsel{Type: "brudd", Tittel: "Nettet falt ut", Tekst: bruddTekst(n), Alvor: true, Kort: "k-brudd"})
			} else if !n.Brudd && varBrudd {
				tilbakeVenter, bruddVist = bruddVist, false
			}
			if tilbakeVenter && n.Brudd { // linja falt ut igjen før vi rakk å si fra: brukeren venter fortsatt
				tilbakeVenter, bruddVist = false, true
			}
			// «Tilbake» sies først når en ping faktisk har svart. Et brudd kan også ta slutt i målingen fordi
			// maskinen selv mistet nettet eller sov, og da vet vi ikke at linja er oppe.
			if tilbakeVenter && linjaSvarer(n, na, a.maal.utenNett.Load()) {
				tilbakeVenter = false
				if v := tilbakeVarsel(a.lager.hvertBrudd(bruddFra - 5)); v != nil {
					v.Tekst += bruddIdag(a.lager.hvertBrudd(dagStart(time.Now())))
					a.meld(*v)
				}
			}
		}
		if n.Brudd && !varBrudd {
			bruddFra = n.BruddFra
		}
		varBrudd, forste = n.Brudd, false

		// Resten vurderes én gang i minuttet, litt etter at minuttet er ferdig regnet ut.
		if na/60 == sisteMinutt || na%60 < 8 || iRo {
			continue
		}
		sisteMinutt = na / 60
		if na-normalTid > 30*60 {
			normalTid = na
			nPing, nJit = normalt(a.lager.minutter(na - 7*86400))
		}
		// Er det for lite målt, eller brudd i tidsrommet, vet vi ikke noe nytt om kvaliteten: da står merket som det sto.
		if tap, ping, jit, ok := tiMinutter(a.lager.minutter(na-720), na); ok && !n.Brudd {
			v := kvalitetsVarsel(tap, ping, jit, nPing, nJit)
			if uro.steg(v, na) { // ett varsel per periode med uro
				a.meld(*v)
			}
		}
		varslene.settAktiv(uro.aktiv)
		a.vurderAntenne()
		if v := wifiVarsel(a.lager.alleMinutter(na-720), na); v != nil && a.meld(*v) {
			a.loggMedTall(Hendelse{T: na, Gruppe: "nett", Tittel: v.Tittel, Tekst: v.Tekst, Slag: v.Type})
		}
		if a.paaStarlink() { // høy trafikk gjennom antennen i to minutter
			kn, _, tester := a.linjeKap(na)
			a.mu.Lock()
			plan := a.cfg.Plan
			a.mu.Unlock()
			snitt, ant := levende.nedSnitt(na, hoyBrukSek)
			tak, fast := abonnementFart(plan, kn, tester)
			if v := hoyBrukVarsel(snitt, ant, tak, fast); v != nil && varslene.klar(v.Type, na) {
				go a.meldHoyBruk(ctx, *v, na) // spør ruteren hvem som bruker mest. Det tar noen sekunder
			}
		}
		if na/3600 != hindringTime { // en gang i timen holder: hindringen øker over dager
			hindringTime = na / 3600
			if t := hindringOker(a.lager.minutter(na-8*86400), na); t != "" {
				v := Varsel{Type: "hindring", Tittel: "Mer i veien for antennen enn før", Tekst: t, Kort: hendelseKort(na)}
				if a.meld(v) {
					a.loggMedTall(Hendelse{T: na, Gruppe: "antenne", Tittel: v.Tittel, Tekst: v.Tekst, Alvor: true, Slag: v.Type})
				}
			}
		}
		if t := time.Now(); t.Hour() >= 7 && t.Hour() < 10 && t.YearDay() != morgenDag {
			morgenDag = t.YearDay()
			til := time.Date(t.Year(), t.Month(), t.Day(), 7, 0, 0, 0, t.Location()).Unix()
			fra := til - 8*3600
			var natt []Minutt
			for _, m := range a.lager.minutter(fra) {
				if m.T < til {
					natt = append(natt, m)
				}
			}
			brudd := 0
			for _, b := range a.lager.alleBrudd(fra) {
				if b.S < til {
					brudd++
				}
			}
			if tekst := nattTekst(natt, brudd); tekst != "" {
				a.meld(Varsel{Type: "morgen", Tittel: "God morgen. Slik gikk natta", Tekst: tekst, Kort: "k-brudd"})
			}
		}
	}
}

const (
	wifiSvakSignal = 60  // prosent. Under dette er signalet ikke lenger «godt» (samme grense som i oversikten)
	wifiSvakFart   = 100 // Mbit/s på koblingen. I praksis får man omtrent 60 % av den
)

// wifiVarsel sier fra når Wi-Fi har vært svakt og tregt i alle de siste ti minuttene. Farten alene er ikke nok:
// Wi-Fi-kortet senker den selv når maskinen er i ro, også med godt signal.
func wifiVarsel(mm []Minutt, na int64) *Varsel {
	var signal, fart []float64
	for _, m := range mm {
		if m.T < na-na%60-600 || m.T >= na-na%60 {
			continue
		}
		if m.WS <= 0 || m.WF <= 0 || m.WS >= wifiSvakSignal || m.WF >= wifiSvakFart {
			return nil
		}
		signal, fart = append(signal, float64(m.WS)), append(fart, float64(m.WF))
	}
	if len(signal) < 8 {
		return nil
	}
	return &Varsel{Type: "wifi_svak", Tittel: "Svakt Wi-Fi på denne maskinen", Tekst: fmt.Sprintf("Signalet er %.0f %% og koblingen %.0f Mbit/s. Trolig er det Wi-Fi som bremser, ikke linja. Gå nærmere ruteren, eller bruk kabel.", median(signal), median(fart)), Kort: "lokalkort"}
}

// kortVarsel korter teksten til det systemet kan vise, ved slutten av en setning når det går, ellers ved et ord.
func kortVarsel(s string, maks int) string {
	r := []rune(s)
	if len(r) <= maks {
		return s
	}
	r = r[:maks-1]
	for i := len(r) - 1; i > maks/2; i-- {
		if r[i] == '.' || r[i] == '!' || r[i] == '?' {
			return string(r[:i+1])
		}
	}
	for i := len(r) - 1; i > maks/2; i-- {
		if r[i] == ' ' {
			return string(r[:i]) + "…"
		}
	}
	return string(r) + "…"
}

// linjaSvarer: maskinen har nett, og en ping har svart de siste sekundene.
func linjaSvarer(n Naa, na int64, utenNett bool) bool {
	return !utenNett && !n.Brudd && (n.A > 0 || n.B > 0) && na-n.Tid < 15
}

// tilbakeVarsel lager «Du er på nett igjen» for det siste bruddet. Det kalles bare når «Nettet falt ut» ble vist,
// og da er det lovet. Brudd som er for korte til å varsles, får ikke et eget varsel.
func tilbakeVarsel(bb []Brudd) *Varsel {
	if len(bb) == 0 {
		return nil
	}
	b := bb[len(bb)-1]
	if b.D < bruddVarselSek {
		return nil
	}
	tekst := "Borte i " + varselVarighet(b.D) + "."
	if t := varselAarsak[b.K]; t != "" {
		tekst += " Årsak: " + t + "."
	}
	return &Varsel{Type: "tilbake", Tittel: "Du er på nett igjen", Tekst: tekst, Kort: "k-brudd"}
}

// vurderAntenne melder fra om det antennen selv sier fra om. Hvert av dem høyst én gang i døgnet.
func (a *App) vurderAntenne() {
	d := a.lokal.status().Dish
	if d == nil {
		return
	}
	venter := d.Oppd == "venter på omstart"
	for _, v := range d.Varsler {
		venter = venter || v == "install_pending"
	}
	if venter {
		a.meld(Varsel{Type: "ant_oppd", Tittel: "Ny programvare til antennen er klar", Tekst: "Den installeres om natta eller på tidspunktet du har valgt. Du kan også starte den selv i Starlink-appen. Det gir et kort brudd.", Kort: "lokalkort"})
	}
	if d.StrupNed != "" || d.StrupOpp != "" {
		hva := d.StrupNed
		if hva == "" {
			hva = d.StrupOpp
		}
		a.meld(Varsel{Type: "ant_strup", Tittel: "Farten er begrenset", Tekst: "Farten er " + hva + ". Det er ikke en feil på linja.", Kort: "lokalkort"})
	}
	if d.Kabel > 0 && d.Kabel < 1000 {
		a.meld(Varsel{Type: "kabel", Tittel: "Kabelen til ruteren går sakte", Tekst: fmt.Sprintf("Kabelen mellom antennen og ruteren er koblet opp på %d Mbit/s. Sjekk pluggene, og bytt kabel hvis det varer.", d.Kabel), Kort: "lokalkort"})
	}
}
