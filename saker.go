package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Saker: hendelsesloggen satt sammen til noe man kan følge opp. En sak oppdages, får en årsak og ett tiltak,
// og blir løst når den ikke har kommet tilbake på et døgn, eller når brukeren lukker den. Alt regnes ut fra loggen.
// Bare hvilke saker brukeren har lukket eller slettet, lagres (Config.SakLukket, SakSlettet og SakSlettTil). Ingenting sendes.

const (
	sakSlaaSammen = 30 * 60       // samme slag igjen innen en halvtime er samme sak
	sakFolges     = 24 * 3600     // så lenge følges en sak opp før den regnes som løst
	sakUke        = 7 * 24 * 3600 // «går igjen» telles over en uke
	sakGaarIgjen  = 3             // antall ganger på en uke
	sakMaks       = 30
	sakGlem       = 60 * 24 * 3600 // så lenge huskes det at en sak er lukket
)

type Sak struct {
	Nr        string `json:"nr"`
	Slag      string `json:"slag"` // brudd, kvalitet, antenne, nett
	Tittel    string `json:"tittel"`
	Fra       int64  `json:"fra"`
	Til       int64  `json:"til"` // 0 = pågår
	Antall    int    `json:"antall"`
	Aarsak    string `json:"aarsak,omitempty"`
	Tiltak    string `json:"tiltak"`
	Status    string `json:"status"` // aapen, folges, lost
	GaarIgjen bool   `json:"gaar_igjen,omitempty"`
	Sikkerhet string `json:"sikkerhet,omitempty"` // maalt, antatt (tom når årsaken ikke er funnet)
	Lukket    string `json:"lukket,omitempty"`    // hvorfor saken regnes som løst
	Selv      int64  `json:"selv,omitempty"`      // når brukeren lukket den
}

// sakNokkel er det en sak kjennes igjen på fra gang til gang.
func sakNokkel(slag string, fra int64) string { return slag + "-" + strconv.FormatInt(fra, 10) }

// sakStart sier om hendelsen åpner en sak, og i så fall hva slags og med hvilken årsak.
func sakStart(h Hendelse) (slag, tittel, aarsak string) {
	switch {
	case h.Gruppe == "brudd" && h.Tittel == "Linja falt ut":
		if _, rest, ok := strings.Cut(h.Tekst, "Ser ut til å være "); ok {
			aarsak = strings.TrimSuffix(rest, ".")
		}
		return "brudd", "Brudd på linja", aarsak
	case h.Gruppe == "kvalitet" && h.Alvor:
		return "kvalitet", h.Tittel, h.Tittel
	case h.Gruppe == "antenne" && h.Tittel == "Fikk ikke kontakt med antennen":
		return "antenne", h.Tittel, ""
	case h.Gruppe == "antenne" && h.Tittel == "Antennen er ikke på nett":
		return "antenne", h.Tittel, strings.TrimSuffix(strings.TrimPrefix(h.Tekst, "Antennen oppgir: "), ".")
	case h.Gruppe == "nett" && h.Tittel == "Maskinen mistet nettet":
		return "nett", h.Tittel, "Wi-Fi eller kabel i denne maskinen"
	}
	return "", "", ""
}

func sakSlutt(h Hendelse) string {
	switch h.Tittel {
	case "Linja er tilbake", bruddUferdig:
		return "brudd"
	case "Linja er normal igjen":
		return "kvalitet"
	case "Kontakt med antennen igjen", "Antennen er på nett igjen":
		return "antenne"
	case "Maskinen har nett igjen":
		return "nett"
	}
	return ""
}

func sakTiltak(slag, aarsak string) string {
	a := strings.ToLower(aarsak)
	switch {
	case strings.Contains(a, "hindr") || strings.Contains(a, "sikt") || strings.Contains(a, "i veien"):
		return "Åpne «Mer om antennen» under «Nettet mitt». Kartet «Himmelen sett fra antennen» viser hva som står i veien. Flytt antennen dit den har fri sikt."
	case strings.Contains(a, "ruter") || strings.Contains(a, "hjemme"):
		return "Sjekk kabelen og strømmen til ruteren."
	case slag == "antenne" || strings.Contains(a, "antennen selv"):
		return "Sjekk at kabelen til antennen sitter godt og at den får strøm."
	case slag == "nett":
		return "Sjekk Wi-Fi-et eller nettverkskabelen i denne maskinen."
	case slag == "kvalitet":
		return "Åpne «Nettet mitt» mens det pågår, så ser du hvilket ledd som er tregt."
	}
	return "Ett kort brudd trenger du ikke gjøre noe med. Går det igjen, meld fra under «Saker»."
}

// sakSikkerhet skiller det som er målt (tallene selv, eller det antennen oppgir) fra det programmet slutter seg til.
func sakSikkerhet(slag, aarsak string) string {
	switch {
	case aarsak == "":
		return ""
	case slag == "kvalitet" || slag == "antenne":
		return "maalt"
	}
	return "antatt"
}

// byggSaker går gjennom loggen i tidsrekkefølge. Nyeste sak kommer først i svaret.
// lukket er sakene brukeren har lukket. Kommer det samme tilbake etterpå, blir det en ny sak.
func byggSaker(logg []Hendelse, lukket map[string]int64, na int64) []Sak {
	return byggSakerUten(logg, lukket, nil, 0, na)
}

// byggSakerUten utelater sakene brukeren har slettet: én og én (slettet), eller alle som begynte til og med slettTil.
// Hendelsene blir i loggen. En slettet sak regnes som lukket, så det samme om igjen blir en ny sak.
func byggSakerUten(logg []Hendelse, lukket, slettet map[string]int64, slettTil, na int64) []Sak {
	borte := func(slag string, fra int64) int64 {
		if fra <= slettTil {
			return slettTil
		}
		return slettet[sakNokkel(slag, fra)]
	}
	l := append([]Hendelse(nil), logg...)
	sort.SliceStable(l, func(i, j int) bool { return l[i].T < l[j].T })
	var saker []Sak
	siste := map[string]int{}  // slag -> plass i saker
	ganger := map[string]int{} // slag -> antall ganger den siste uka
	for _, h := range l {
		if slag, tittel, aarsak := sakStart(h); slag != "" {
			if h.T >= na-sakUke {
				ganger[slag]++
			}
			i, ok := siste[slag]
			if ok && saker[i].Selv > 0 && h.T > saker[i].Selv {
				ok = false
			}
			if ok && (saker[i].Til == 0 || h.T-saker[i].Til <= sakSlaaSammen) {
				saker[i].Antall++
				saker[i].Til = 0
				if aarsak != "" {
					saker[i].Aarsak = aarsak
				}
				continue
			}
			selv := lukket[sakNokkel(slag, h.T)]
			if t := borte(slag, h.T); t > 0 {
				selv = t
			}
			siste[slag] = len(saker)
			saker = append(saker, Sak{Nr: "SAK-" + time.Unix(h.T, 0).Format("0102-1504"), Slag: slag, Tittel: tittel, Fra: h.T, Antall: 1, Aarsak: aarsak, Selv: selv})
			continue
		}
		if slag := sakSlutt(h); slag != "" {
			if i, ok := siste[slag]; ok && saker[i].Til == 0 {
				saker[i].Til = h.T
				// Årsaken til et brudd er ofte ikke kjent før det har vart en stund: da står den i «tilbake».
				if _, rest, ok := strings.Cut(h.Tekst, "Årsak: "); ok && slag == "brudd" {
					saker[i].Aarsak = strings.TrimSuffix(rest, ".")
				}
			}
		}
	}
	saker = slices.DeleteFunc(saker, func(s Sak) bool { return borte(s.Slag, s.Fra) > 0 })
	for i := range saker {
		s := &saker[i]
		s.Tiltak = sakTiltak(s.Slag, s.Aarsak)
		s.Sikkerhet = sakSikkerhet(s.Slag, s.Aarsak)
		s.GaarIgjen = s.Fra >= na-sakUke && ganger[s.Slag] >= sakGaarIgjen
		switch {
		case s.Selv > 0:
			s.Status = "lost"
			s.Lukket = "Lukket av deg " + time.Unix(s.Selv, 0).Format("02.01. 15:04") + ". Skjer det igjen, blir det en ny sak."
		case s.Til == 0:
			s.Status = "aapen"
		case na-s.Til < sakFolges:
			s.Status = "folges"
		default:
			s.Status = "lost"
			s.Lukket = "Lukket av seg selv: den har ikke kommet tilbake på et døgn."
		}
	}
	for i, j := 0, len(saker)-1; i < j; i, j = i+1, j-1 {
		saker[i], saker[j] = saker[j], saker[i]
	}
	if len(saker) > sakMaks {
		saker = saker[:sakMaks]
	}
	return saker
}

// apiSaker vises bare på maskinen selv, som loggen den bygger på.
func (a *App) apiSaker(w http.ResponseWriter, r *http.Request) {
	if !fraMaskinen(r) {
		http.Error(w, "", http.StatusForbidden)
		return
	}
	svarJSON(w, map[string]any{"saker": a.saker()})
}

func (a *App) saker() []Sak {
	a.mu.Lock()
	lukket, slettet, til := a.cfg.SakLukket, a.cfg.SakSlettet, a.cfg.SakSlettTil
	a.mu.Unlock()
	if ut := byggSakerUten(hendelser.alle(), lukket, slettet, til, time.Now().Unix()); ut != nil {
		return ut
	}
	return []Sak{}
}

// apiSakLukk lukker en sak, eller åpner den igjen. Bare saker som finnes, godtas.
func (a *App) apiSakLukk(w http.ResponseWriter, _ *http.Request, b []byte) {
	var in struct {
		Slag  string `json:"slag"`
		Fra   int64  `json:"fra"`
		Aapne bool   `json:"aapne"`
	}
	ok := false
	if json.Unmarshal(b, &in) == nil {
		for _, s := range a.saker() {
			ok = ok || s.Slag == in.Slag && s.Fra == in.Fra
		}
	}
	if ok {
		na := time.Now().Unix()
		a.mu.Lock()
		a.cfg.SakLukket = nyLukket(a.cfg.SakLukket, sakNokkel(in.Slag, in.Fra), in.Aapne, na)
		a.mu.Unlock()
		a.lagre()
	}
	svarJSON(w, map[string]any{"ok": ok, "saker": a.saker()})
}

// apiSakSlett sletter én sak, eller alle. Hendelsesloggen og målingene blir stående.
func (a *App) apiSakSlett(w http.ResponseWriter, _ *http.Request, b []byte) {
	var in struct {
		Slag string `json:"slag"`
		Fra  int64  `json:"fra"`
		Alle bool   `json:"alle"`
	}
	ok := false
	if json.Unmarshal(b, &in) == nil {
		ok = in.Alle
		for _, s := range a.saker() {
			ok = ok || s.Slag == in.Slag && s.Fra == in.Fra
		}
	}
	if ok {
		na := time.Now().Unix()
		a.mu.Lock()
		if in.Alle {
			a.cfg.SakSlettTil, a.cfg.SakSlettet, a.cfg.SakLukket = na, nil, nil
		} else {
			a.cfg.SakSlettet = nyLukket(a.cfg.SakSlettet, sakNokkel(in.Slag, in.Fra), false, na)
		}
		a.mu.Unlock()
		a.lagre()
	}
	svarJSON(w, map[string]any{"ok": ok, "saker": a.saker()})
}

// nyLukket gir en ny liste over lukkede saker. Den gamle røres ikke, for andre kan holde på å lese den.
func nyLukket(gammel map[string]int64, nokkel string, aapne bool, na int64) map[string]int64 {
	ny := map[string]int64{}
	maps.Copy(ny, gammel)
	maps.DeleteFunc(ny, func(_ string, t int64) bool { return t < na-sakGlem })
	if aapne {
		delete(ny, nokkel)
	} else {
		ny[nokkel] = na
	}
	return ny
}
