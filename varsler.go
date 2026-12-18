package main

// Varsler: korte meldinger som spretter opp ved klokka når noe skjer med linja.
//
// Reglene er laget for at det ikke skal bli for mye:
//   - Høyst 10 varsler i timen til sammen.
//   - Brudd: høyst ett varsel hvert 5. minutt. «Tilbake» varsles bare etter brudd på minst ett minutt.
//   - Pakketap, høy ping og høy jitter: ett varsel om gangen, og høyst ett hver halvtime.
//     Ping og jitter måles mot det som er normalt på akkurat denne linja de siste sju dagene.
//   - Antennen (ny programvare, fartsgrense, treg kabel): høyst én gang i døgnet hver.
//   - Morgenoppsummering: én gang om morgenen, bare hvis noe skjedde i natt.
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
	varselMaksTime = 10  // varsler som vises per time
	varselLoggMaks = 100 // linjer som huskes i loggen
	tapGrense      = 2.0 // prosent pakketap over fem minutter
)

// Varsel er én melding. Kort er kortet i oversikten som åpnes når brukeren trykker på varselet.
type Varsel struct {
	T      int64  `json:"t"`
	Type   string `json:"type"`
	Tittel string `json:"tittel"`
	Tekst  string `json:"tekst"`
	Alvor  bool   `json:"alvor,omitempty"`
	Kort   string `json:"kort,omitempty"`
	Vist   bool   `json:"vist,omitempty"` // spratt opp ved klokka (ellers bare loggført)
}

type Varsler struct {
	mu        sync.Mutex
	fil       string
	logg      []Varsel
	ko        chan Varsel
	sist      map[string]int64 // siste varsel per gruppe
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

func varselVarighet(sek int) string {
	switch {
	case sek < 60:
		return fmt.Sprintf("%d sekunder", sek)
	case sek < 3600:
		return fmt.Sprintf("%d min %d sek", sek/60, sek%60)
	}
	return fmt.Sprintf("%d t %d min", sek/3600, sek%3600/60)
}

// varselRo gir gruppen et varsel hører til, og hvor lenge gruppen skal ha ro etterpå (sekunder).
func varselRo(typ string) (gruppe string, ro int64) {
	switch typ {
	case "brudd":
		return "brudd", 5 * 60
	case "tilbake":
		return "tilbake", 0
	case "tap", "ping", "jitter":
		return "kvalitet", 30 * 60
	case "morgen":
		return "morgen", 20 * 3600
	}
	return typ, 24 * 3600 // antennen: ny programvare, fartsgrense, kabel
}

// last henter loggen fra forrige kjøring.
func (v *Varsler) last(fil string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.fil = fil
	if b, err := os.ReadFile(fil); err == nil && len(b) < 1<<20 {
		var l []Varsel
		if json.Unmarshal(b, &l) == nil && len(l) <= varselLoggMaks {
			v.logg = l
			for _, x := range l { // roen holder også over en omstart
				if g, _ := varselRo(x.Type); x.T > v.sist[g] {
					v.sist[g] = x.T
				}
			}
		}
	}
}

func (v *Varsler) toem() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.logg, v.sist, v.aktiv = nil, map[string]int64{}, ""
	if v.fil != "" {
		os.Remove(v.fil)
	}
}

// leggTil loggfører varselet og sier om det skal vises. paa er om brukeren vil ha denne typen.
func (v *Varsler) leggTil(x Varsel, paa bool, na int64) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	gruppe, ro := varselRo(x.Type)
	if s := v.sist[gruppe]; s != 0 && na-s < ro {
		return false
	}
	v.sist[gruppe] = na
	x.T = na
	vist := 0
	for _, g := range v.logg {
		if g.Vist && g.T > na-3600 {
			vist++
		}
	}
	x.Vist = paa && na >= v.stilleTil && vist < varselMaksTime
	v.logg = append(v.logg, x)
	if len(v.logg) > varselLoggMaks {
		v.logg = append([]Varsel(nil), v.logg[len(v.logg)-varselLoggMaks:]...)
	}
	if v.fil != "" {
		if b, err := json.Marshal(v.logg); err == nil {
			os.WriteFile(v.fil, b, 0o600)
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
func (a *App) meld(x Varsel) {
	a.mu.Lock()
	c := a.cfg
	a.mu.Unlock()
	paa := !c.VarselAv
	switch gruppe, _ := varselRo(x.Type); gruppe {
	case "brudd", "tilbake":
	case "kvalitet":
		paa = paa && !c.VarselKvalAv
	case "morgen":
		paa = paa && !c.VarselMorgenAv
	default:
		paa = paa && !c.VarselAntAv
	}
	varslene.leggTil(x, paa, time.Now().Unix())
}

// kvalitetsVarsel avgjør om tallene for de siste fem minuttene er verdt et varsel. Høyst ett om gangen:
// pakketap først, så ping, så jitter. nPing og nJit er det som er normalt på linja (0 = vet ikke ennå).
func kvalitetsVarsel(tap, ping, jit, nPing, nJit float64) *Varsel {
	komma := func(x float64) string {
		s := fmt.Sprintf("%.1f", x)
		return s[:len(s)-2] + "," + s[len(s)-1:]
	}
	if tap >= tapGrense {
		return &Varsel{Type: "tap", Tittel: "Pakketap oppdaget", Tekst: komma(tap) + " % av pingene ble borte de siste 5 minuttene. Det gir hakk i samtaler og spill.", Alvor: true, Kort: "k-ping"}
	}
	grense := 150.0
	if nPing > 0 {
		grense = max(2*nPing, nPing+30)
	}
	if ping >= grense {
		t := fmt.Sprintf("Pingen har ligget på %.0f ms de siste 5 minuttene.", ping)
		if nPing > 0 {
			t += fmt.Sprintf(" Normalt hos deg er %.0f ms.", nPing)
		}
		return &Varsel{Type: "ping", Tittel: "Høy ping oppdaget", Tekst: t, Kort: "k-ping"}
	}
	grense = 40.0
	if nJit > 0 {
		grense = max(3*nJit, 30)
	}
	if jit >= grense {
		t := fmt.Sprintf("Pingen hopper %.0f ms i snitt.", jit)
		if nJit > 0 {
			t += fmt.Sprintf(" Normalt hos deg er %.0f ms.", nJit)
		}
		return &Varsel{Type: "jitter", Tittel: "Høy jitter akkurat nå", Tekst: t + " Ujevn ping merkes i samtaler og spill.", Kort: "k-ping"}
	}
	return nil
}

// femMinutter gir pakketap (snitt), ping (median) og jitter (snitt) for de siste fem hele minuttene.
// ok er false når det er for lite målt, eller når det var brudd i tidsrommet (det varsles for seg).
func femMinutter(mm []Minutt, na int64) (tap, ping, jit float64, ok bool) {
	var pinger []float64
	var n int
	for _, m := range mm {
		if m.T < na-na%60-300 || m.T >= na-na%60 || m.N == 0 || m.F {
			continue
		}
		if m.O > 0 {
			return 0, 0, 0, false
		}
		n++
		tap += float64(m.L)
		jit += float64(m.J)
		if p := m.A; p > 0 {
			pinger = append(pinger, float64(p))
		} else if m.B > 0 {
			pinger = append(pinger, float64(m.B))
		}
	}
	if n < 4 {
		return 0, 0, 0, false
	}
	return tap / float64(n), median(pinger), jit / float64(n), true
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
	if o == 0 && tap < 1 {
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
	start := time.Now()
	var varBrudd, forste = false, true
	var bruddFra, sisteMinutt, normalTid int64
	var nPing, nJit float64
	morgenDag := -1
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		if !a.godtatt() || maalPause.Load() {
			varslene.settAktiv("")
			continue
		}
		na := time.Now().Unix()
		n := a.maal.naa()
		if n.Tid == 0 || na-n.Tid > 150 {
			continue
		}
		if !forste {
			if n.Brudd && !varBrudd {
				tekst := "Ingen svar fra nettet siden kl. " + time.Unix(n.BruddFra, 0).Format("15:04:05") + "."
				if t := varselAarsak[n.Aarsak]; t != "" {
					tekst += " Ser ut til å være " + t + "."
				}
				a.meld(Varsel{Type: "brudd", Tittel: "Linja falt ut", Tekst: tekst, Alvor: true, Kort: "k-brudd"})
			} else if !n.Brudd && varBrudd {
				if bb := a.lager.alleBrudd(bruddFra - 5); len(bb) > 0 {
					if b := bb[len(bb)-1]; b.D >= 60 { // korte brudd får ikke et eget «tilbake»
						tekst := "Borte i " + varselVarighet(b.D) + "."
						if t := varselAarsak[b.K]; t != "" {
							tekst += " Årsak: " + t + "."
						}
						a.meld(Varsel{Type: "tilbake", Tittel: "Linja er tilbake", Tekst: tekst, Kort: "k-brudd"})
					}
				}
			}
		}
		if n.Brudd && !varBrudd {
			bruddFra = n.BruddFra
		}
		varBrudd, forste = n.Brudd, false

		// Resten vurderes én gang i minuttet, litt etter at minuttet er ferdig regnet ut.
		if na/60 == sisteMinutt || na%60 < 8 || time.Since(start) < 3*time.Minute {
			continue
		}
		sisteMinutt = na / 60
		if na-normalTid > 30*60 {
			normalTid = na
			nPing, nJit = normalt(a.lager.minutter(na - 7*86400))
		}
		aktiv := ""
		if tap, ping, jit, ok := femMinutter(a.lager.minutter(na-420), na); ok && !n.Brudd {
			if v := kvalitetsVarsel(tap, ping, jit, nPing, nJit); v != nil {
				aktiv = v.Tittel
				a.meld(*v)
			}
		}
		varslene.settAktiv(aktiv)
		a.vurderAntenne()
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
				a.meld(Varsel{Type: "morgen", Tittel: "Natta som var", Tekst: tekst, Kort: "k-brudd"})
			}
		}
	}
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
		a.meld(Varsel{Type: "ant_strup", Tittel: "Starlink har begrenset farten", Tekst: "Farten er " + hva + ". Det er ikke en feil hos deg.", Kort: "lokalkort"})
	}
	if d.Kabel > 0 && d.Kabel < 1000 {
		a.meld(Varsel{Type: "kabel", Tittel: "Kabelen til ruteren går sakte", Tekst: fmt.Sprintf("Kabelen mellom antennen og ruteren er koblet opp på %d Mbit/s. Sjekk pluggene, og bytt kabel hvis det varer.", d.Kabel), Kort: "lokalkort"})
	}
}
