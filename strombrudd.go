package main

// Strømbrudd eller nettbrudd (0.9.7). Et brudd på linja kan være at Starlink er borte, eller at antennen mistet strømmen.
// Antennen sier selv hvorfor den sist startet og når. Er grunnen strømmen, ser programmet på maskinen den kjører på:
//   - Stoppet målingene uten at maskinen ble slått av på vanlig måte, og startet antennen i mellomtiden? Da var
//     strømmen borte i huset.
//   - Gikk maskinen over på batteri samtidig? Det samme.
//   - Hadde maskinen strøm hele tiden, er det trolig bare antennen: støpselet, sikringen eller strømforsyningen.
// Bruddet får et eget merke i loggen og listene. Årsaken som sendes til oss, er den samme som før.

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

const (
	stromHus     = "hus"     // strømmen var borte i huset
	stromAntenne = "antenne" // bare antennen mistet strømmen, eller vi vet ikke mer
	stromSlag    = "strombrudd"
	stromSlingre = 180         // sekunder: maskinen og antennen merker det ikke i samme øyeblikk
	stromMaksHul = 7 * 86400   // er maskinen borte lenger enn dette, er det ikke et strømbrudd vi kan si noe om
	sluttFil     = "slutt.txt" // skrives når programmet eller maskinen slås av på vanlig måte
)

// ---------- Er maskinen på batteri? ----------

// batteriTid husker når maskinen sist gikk over på batteri, og om det er sett etter hele tiden.
type batteriTid struct {
	mu       sync.Mutex
	paa      bool
	fra, til int64 // siste periode på batteri. til er 0 mens den varer
	sist     int64 // siste gang det ble sett etter
	hull     int64 // slutten på det siste oppholdet (dvale)
}

var batteritid batteriTid

func (b *batteriTid) prov(paa bool, na int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sist == 0 || na-b.sist > stromSlingre || na < b.sist {
		b.hull = na
	}
	if paa && !b.paa {
		b.fra, b.til = na, 0
	} else if !paa && b.paa {
		b.til = na
	}
	b.paa, b.sist = paa, na
}

// strom sier hvordan maskinen hadde det mellom to tidspunkter: «batteri» når den gikk over på batteri da, «nett» når
// den hadde strøm hele tiden, og tomt når vi ikke vet.
func (b *batteriTid) strom(fra, til int64) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fra >= fra-stromSlingre && b.fra > 0 && b.fra <= til {
		return "batteri"
	}
	if b.sist > 0 && b.hull < fra && !b.paa && b.til < fra {
		return "nett"
	}
	return ""
}

// ---------- Ble programmet stoppet på vanlig måte? ----------

func (a *App) merkSlutt() {
	a.mu.Lock()
	slettet := a.slettet
	a.mu.Unlock()
	if !slettet { // etter «Slett alt» skal ingenting ligge igjen
		os.WriteFile(filepath.Join(a.dir, sluttFil), []byte("ok\n"), 0o600)
	}
}

// lesSlutt sier om forrige kjøring sluttet på vanlig måte. Merket fjernes, så neste stopp må sette det på nytt.
func (a *App) lesSlutt() bool { return os.Remove(filepath.Join(a.dir, sluttFil)) == nil }

// ---------- Vurderingen ----------

// stromVakt følger med på når antennen startet.
type stromVakt struct {
	maalt  int64  // siste måling før programmet startet (0 = ingen)
	vanlig bool   // forrige kjøring sluttet på vanlig måte
	oppe   uint64 // hvor lenge antennen hadde vært på da vi sist så det (0 = ikke lest ennå)
	sist   int64  // sist antennen svarte
	sw     string // programvaren antennen hadde da
}

// steg gir hendelsen når antennen har startet på nytt fordi strømmen var borte, ellers nil.
func (s *stromVakt) steg(n tilstand, na, maskinStart int64, hvordan func(fra, til int64) string) *Hendelse {
	if !n.HarDish || n.Oppe == 0 || n.DishTid == 0 {
		return nil
	}
	if s.oppe == 0 && na < s.maalt { // klokka er ikke stilt ennå (Raspberry Pi etter strømbrudd): vurder det når den er riktig
		return nil
	}
	oppstart, for0, sist, sw := n.DishTid-int64(n.Oppe), s.oppe, s.sist, s.sw
	s.sist, s.oppe, s.sw = n.DishTid, n.Oppe, n.Sw
	// Nyere programvare (sett i desember 2026) oppgir ikke hvorfor antennen startet. Da må maskinen vise at strømmen var borte.
	ukjent := n.Oppstart == ""
	if for0 != 0 && n.Oppe >= for0 || !ukjent && n.Oppstart != dishOppstart[2] || ukjent && sw != "" && sw != n.Sw { // ikke startet på nytt, eller av en annen grunn
		return nil
	}
	h := &Hendelse{T: na, Gruppe: "antenne", Slag: stromSlag, Tittel: "Antennen mistet strømmen", Tekst: "Den startet igjen kl. " + kl(oppstart) + "."}
	if for0 == 0 {
		// Programmet har nettopp startet. Bare når maskinen også gikk ned, vet vi at det var strømmen i huset.
		if s.vanlig || s.maalt == 0 || oppstart <= s.maalt || maskinStart <= s.maalt || na-s.maalt > stromMaksHul {
			return nil
		}
		h.Tittel, h.Tekst = "Strømbrudd", "Både maskinen og antennen mistet strømmen. Siste måling var kl. "+kl(s.maalt)+", og antennen startet igjen kl. "+kl(oppstart)+". Tiden telles ikke som brudd på linja."
		return h
	}
	hvor := hvordan(sist, na)
	if ukjent && hvor != "batteri" {
		return nil // kan like gjerne være en omstart fra appen
	}
	switch hvor {
	case "batteri":
		h.Tittel, h.Tekst = "Strømbrudd", "Antennen mistet strømmen, og maskinen gikk over på batteri samtidig. Strømmen var trolig borte i hele huset. Antennen startet igjen kl. "+kl(oppstart)+"."
	case "nett":
		h.Tekst += " Maskinen hadde strøm hele tiden, så det er trolig bare antennen: støpselet, sikringen eller strømforsyningen."
	}
	return h
}

// ---------- Merket på bruddene ----------

type stromMerke struct {
	t   int64
	hus bool
}

var stromMerker atomic.Pointer[[]stromMerke]

// huskStrom henter tidspunktene fra hendelsesloggen. Kalles når den er lest, og når det kommer et nytt strømbrudd.
func huskStrom(hh []Hendelse) {
	var ut []stromMerke
	for _, h := range hh {
		if h.Slag == stromSlag {
			ut = append(ut, stromMerke{h.T, h.Tittel == "Strømbrudd"})
		}
	}
	stromMerker.Store(&ut)
}

// stromBrudd sier om antennen var uten strøm under bruddet. Antennen svarer igjen litt før eller etter at linja er
// tilbake, og det er da hendelsen føres.
func stromBrudd(b Brudd, mm []stromMerke) string {
	if b.K == "lokal" {
		return ""
	}
	for _, m := range mm {
		if m.t >= b.S && m.t <= b.S+int64(b.D)+900 {
			if m.hus {
				return stromHus
			}
			return stromAntenne
		}
	}
	return ""
}

func lesStromMerker() []stromMerke {
	if p := stromMerker.Load(); p != nil {
		return *p
	}
	return nil
}

// maskinStartet er når maskinen ble slått på. 0 når vi ikke vet.
func maskinStartet() int64 {
	if o := maskinOppe(); o > 0 {
		return time.Now().Add(-o).Unix()
	}
	return 0
}
