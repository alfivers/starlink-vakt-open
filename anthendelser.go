package main

// Hendelser fra antennen (0.8.6): alt antennen melder havner i loggen med tallene rundt, og det meste spretter også
// opp ved klokka. Et trykk på varselet åpner hendelsen i listen «Alt som har skjedd».
// Alt ligger på maskinen. IP-adressen skrives aldri i loggen: den vises bare ved pingen på forsiden.

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	antVarselForan   = "ant_h_" // typene for varsler som kommer fra hendelsene her
	antVarselMaksDgn = 8        // høyst så mange av dem i døgnet, så brudd og kvalitet alltid får plass
)

// Tall er ett navn og én verdi som var kjent da hendelsen kom.
type Tall [2]string

// hendelseRaad forklarer hva en hendelse betyr, og hva man bør gjøre. Nøkkelen er slaget i Hendelse.Slag.
var hendelseRaad = map[string]string{
	"kontakt_nett":  "Slå av VPN, eller koble deg til nettet hjemme, så leses antennen igjen. Skjer det hjemme uten VPN, kan ruteren stenge for adressen til antennen.",
	"kontakt":       "Antennen svarer ikke på hjemmenettet. Skjer det sammen med et brudd, er den ofte uten strøm eller på vei opp igjen. Virker nettet ellers, kan ruteren stenge for adressen til antennen.",
	"kontakt_ok":    "Programmet leser tallene fra antennen igjen.",
	"grunn":         "Dette er antennens egen forklaring på hvorfor den ikke har nett. Korte avbrudd er vanlige og går over av seg selv.",
	"grunn_ok":      "Antennen har kontakt med Starlink igjen.",
	"sw":            "Starlink oppdaterer antennen selv. Følg med på ping og fart de neste dagene: «Programvarevakt» viser om linja er blitt bedre eller dårligere.",
	"omstart":       "En omstart gir noen minutter uten nett. Etter en programvareoppdatering er det helt vanlig. Skjer det ofte uten grunn, sjekk strømmen og kabelen.",
	stromSlag:       "Er det bare antennen, sjekk støpselet, sikringen og strømforsyningen. Går strømmen ofte, kan en liten UPS holde antenne og ruter i gang. Bruddet er merket i «Brudd» under Historikk.",
	"oppd":          "Antennen henter og installerer programvare selv. Du trenger ikke gjøre noe.",
	"oppd_feilet":   "Antennen prøver som regel igjen selv. Feiler det flere dager på rad, start den på nytt i Starlink-appen.",
	"strup":         "Grensen kommer fra Starlink og abonnementet ditt. Det er ikke en feil hos deg.",
	"strup_ok":      "Starlink begrenser ikke lenger farten.",
	"kabel_ned":     "Farten på kabelen mellom antennen og ruteren gikk ned. Sjekk at pluggene sitter, og bytt kabel hvis det varer.",
	"kabel_opp":     "Kabelen mellom antennen og ruteren går raskere igjen.",
	"gps":           "Antennen trenger GPS for å vite hvor den er. Snø, tak eller trær over den kan være årsaken.",
	"gps_ok":        "Antennen vet igjen hvor den er.",
	"signal":        "Signalet har vært svakt en stund. Se etter snø, vann eller noe som står i veien.",
	"signal_ok":     "Signalet er normalt igjen.",
	"sperre":        "Starlink har sperret linja. Se på abonnementet i Starlink-appen eller på starlink.com.",
	"sperre_ok":     "Sperren er borte.",
	"smelting":      "Innstillingen for snøsmelting er endret i Starlink-appen.",
	"stromspar":     "Innstillingen for strømsparing er endret i Starlink-appen.",
	"varme_paa":     "Smeltingen starter av seg selv når det trengs, og bruker mer strøm så lenge den varer.",
	"varme_av":      "Antennen bruker vanlig strøm igjen.",
	"hindring":      "Se «Himmelen sett fra antennen» under «Nettet mitt». Kartet viser hvor det står noe i veien.",
	"kabel_veksler": "Kabelen eller en plugg er trolig i ferd med å svikte. Prøv å koble den ut og inn, eller bytt den.",
	"wifi_svak":     "Under 100 Mbit/s på koblingen gir ofte bare rundt 60 i praksis. Vegger, gulv og avstand svekker signalet. Et meshpunkt halvveis eller kabel hjelper. Grafen under «Nettet mitt» viser når på døgnet det er svakest.",
	"ny_ip":         "Den nye adressen står ved siden av pingen på forsiden. Den skrives ikke i loggen.",
	"ny_punkt":      "Starlink velger selv hvor trafikken går ut på internett. Sammenlign pingen før og etter i grafen.",

	"motors_stuck":                  "Se etter is eller noe som sperrer for bevegelsen.",
	"thermal_shutdown":              "Antennen er for varm og har slått seg av. Den starter selv når den er kjølt ned.",
	"thermal_throttle":              "Antennen er varm og går saktere for å kjøle seg ned.",
	"unexpected_location":           "Antennen står et annet sted enn abonnementet tilsier. Har du flyttet den, endre adressen i Starlink-appen.",
	"mast_not_near_vertical":        "Rett opp masta. Da finner antennen satellittene lettere.",
	"slow_ethernet_speeds":          "Sjekk pluggene og kabelen mellom antennen og ruteren.",
	"slow_ethernet_speeds_100":      "Sjekk pluggene og kabelen mellom antennen og ruteren. Farten kan ikke bli over 100 Mbit/s slik det er nå.",
	"install_pending":               "Den installeres om natta eller på tidspunktet du har valgt. Du kan også starte den selv i Starlink-appen.",
	"power_supply_thermal_throttle": "Sørg for luft rundt strømforsyningen.",
	"low_motor_current":             "Motoren får lite strøm. Sjekk kabelen og strømforsyningen.",
	"lower_signal_than_predicted":   "Se etter snø, vann eller noe som står i veien for antennen.",
	"dish_water_detected":           "Se etter skader og vann i kontakten. Ta kontakt med Starlink hvis varselet blir stående.",
	"router_water_detected":         "Koble fra strømmen og la ruteren tørke. Ta kontakt med Starlink hvis varselet blir stående.",
	"upsu_router_port_slow":         "Prøv en annen kabel mellom strømforsyningen og ruteren.",
	"no_ethernet_link":              "Sjekk at kabelen sitter i begge ender.",
	"obstruction_map_reset":         "Antennen måler sikten på nytt. Det tar noen timer før kartet er fullt igjen.",
}

var sperreNavn = map[string]string{"NO_ACTIVE_ACCOUNT": "ikke noe aktivt abonnement", "TOO_FAR_FROM_SERVICE_ADDRESS": "for langt fra adressen i abonnementet",
	"IN_OCEAN": "til havs uten riktig abonnement", "BLOCKED_COUNTRY": "landet er sperret", "DATA_OVERAGE_SANDBOX_POLICY": "datakvoten er brukt opp",
	"CELL_IS_DISABLED": "området er stengt", "ROAM_RESTRICTED": "roaming er begrenset", "UNKNOWN_LOCATION": "antennen vet ikke hvor den er",
	"ACCOUNT_DISABLED": "kontoen er stengt", "UNSUPPORTED_VERSION": "programvaren er for gammel", "MOVING_TOO_FAST_FOR_POLICY": "beveger seg for fort for abonnementet",
	"BLOCKED_AREA": "området er sperret", "OUTSIDE_HOME_REGION": "utenfor hjemområdet"}

// antStille står bare i loggen. Strømsparing går av og på hver natt, og kortvarige avbrudd dekkes av «Nettet falt ut».
var antStille = map[string]bool{"grunn": true, "grunn_ok": true, "kontakt_ok": true, "kontakt_nett": true, "oppd": true, "is_power_save_idle": true, "is_power_save_idle_ok": true,
	"obstruction_map_reset": true, "obstruction_map_reset_ok": true, "install_pending_ok": true}

// antType gir varseltypen. De tre som også vurderes hvert minutt (vurderAntenne), deler type med dem, så det
// samme ikke meldes to ganger.
func antType(slag string) string {
	switch slag {
	case "install_pending", "oppd_klar":
		return "ant_oppd"
	case "strup":
		return "ant_strup"
	case "kabel_ned", "slow_ethernet_speeds", "slow_ethernet_speeds_100":
		return "kabel"
	}
	return antVarselForan + slag
}

func hendelseKort(t int64) string { return "hendelse-" + strconv.FormatInt(t, 10) }

// antVarsler lager varslene for hendelsene fra antennen i én runde. Kommer flere samtidig, som etter en omstart,
// slås de sammen til ett varsel.
func antVarsler(hh []Hendelse, brudd bool) []Varsel {
	var ut []Varsel
	var egne []Hendelse
	sett := map[string]bool{}
	for _, h := range hh {
		if h.Gruppe != "antenne" || h.Slag == "" || antStille[h.Slag] || h.Slag == "kontakt" && brudd {
			continue
		}
		typ := antType(h.Slag)
		if strings.HasPrefix(typ, antVarselForan) {
			egne = append(egne, h)
		} else if !sett[typ] {
			sett[typ] = true
			ut = append(ut, Varsel{Type: typ, Tittel: h.Tittel, Tekst: varselTekst(h), Alvor: h.Alvor, Kort: hendelseKort(h.T)})
		}
	}
	switch len(egne) {
	case 0:
	case 1:
		h := egne[0]
		ut = append(ut, Varsel{Type: antType(h.Slag), Tittel: h.Tittel, Tekst: varselTekst(h), Alvor: h.Alvor, Kort: hendelseKort(h.T)})
	default:
		v := Varsel{Type: antType(egne[0].Slag), Tittel: fmt.Sprintf("%d hendelser fra antennen", len(egne)), Kort: hendelseKort(egne[0].T)}
		var t []string
		for _, h := range egne {
			t = append(t, h.Tittel)
			v.Alvor = v.Alvor || h.Alvor
		}
		v.Tekst = strings.Join(t, ". ") + "."
		ut = append(ut, v)
	}
	return ut
}

func varselTekst(h Hendelse) string {
	if h.Tekst != "" {
		return h.Tekst
	}
	if r := hendelseRaad[h.Slag]; r != "" {
		return r
	}
	if varselKanTrykkes {
		return "Trykk for å se mer."
	}
	return "Se loggen i Linjevakt."
}

// medTall legger forklaringen og tallene rundt på hendelsene som gjelder linja eller antennen.
func medTall(hh []Hendelse, tall func() []Tall) {
	var tt []Tall
	for i := range hh {
		h := &hh[i]
		if h.Gruppe != "antenne" && h.Gruppe != "brudd" && h.Slag == "" {
			continue
		}
		if h.Raad == "" {
			h.Raad = hendelseRaad[h.Slag]
		}
		if tt == nil {
			tt = tall()
		}
		h.Tall = tt
	}
}

// loggMedTall fører én hendelse som ikke kommer fra overvakeren.
func (a *App) loggMedTall(h Hendelse) {
	hh := []Hendelse{h}
	medTall(hh, a.hendelseTall)
	hendelser.legg(hh...)
}

func komma1(x float32) string {
	return strings.Replace(strconv.FormatFloat(float64(x), 'f', 1, 32), ".", ",", 1)
}

// hendelseTall er det vi vet om linja og antennen akkurat nå. Ukjente verdier er utelatt.
func (a *App) hendelseTall() []Tall {
	na := time.Now().Unix()
	ut := []Tall{}
	legg := func(navn, verdi string) { ut = append(ut, Tall{navn, verdi}) }
	if n := a.maal.naa(); na-n.Tid < 30 {
		if p := max(n.A, n.B); p > 0 {
			if n.A > 0 && n.B > 0 {
				p = min(n.A, n.B)
			}
			legg("Ping", komma1(p)+" ms")
		} else {
			legg("Ping", "ingen svar")
		}
	}
	a.mu.Lock()
	if p := a.status.Pop; p != nil && p.Navn != "" {
		legg("Starlink-punkt", p.Navn)
	}
	a.mu.Unlock()
	l := a.lokal.status()
	if l.RuterMs > 0 && na-l.RuterTid < 120 {
		legg("Ruteren svarer på", komma1(l.RuterMs)+" ms")
	}
	if l.Dish == nil {
		return ut
	}
	return append(ut, dishTall(l.Dish, l.Hist)...)
}

func dishTall(d *DishStatus, h *DishHist) []Tall {
	ut := []Tall{}
	legg := func(navn, verdi string) { ut = append(ut, Tall{navn, verdi}) }
	if d.PopPing > 0 {
		legg("Antennens egen ping", komma1(d.PopPing)+" ms")
	}
	legg("Trafikk", komma1(d.Ned)+" Mbit/s ned, "+komma1(d.Opp)+" opp")
	legg("Sikt hindret", komma1(d.Hindring)+" % av tiden")
	if d.Signal > 0 {
		legg("Signal", strconv.Itoa(int(d.Signal))+" %")
	}
	if d.Kabel > 0 {
		legg("Kabel til ruteren", strconv.Itoa(d.Kabel)+" Mbit/s")
	}
	if d.GpsSat > 0 {
		legg("GPS-satellitter", strconv.Itoa(d.GpsSat))
	}
	if h != nil && h.Watt > 0 {
		legg("Strømforbruk", strconv.Itoa(int(h.Watt+0.5))+" W")
	}
	if d.Oppe > 0 {
		legg("Har stått på i", oppeTekst(d.Oppe))
	}
	if d.Oppstart != "" {
		legg("Startet sist fordi", d.Oppstart)
	}
	if d.Sw != "" {
		legg("Programvare", d.Sw)
	}
	return ut
}

func oppeTekst(sek uint64) string {
	if sek >= 86400 {
		return fmt.Sprintf("%d d %d t", sek/86400, sek%86400/3600)
	}
	return varselVarighet(int(sek))
}

func streken(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// dishTilstand fyller ut det loggen følger av innstillinger og status i antennen.
func dishTilstand(t *tilstand, d *DishStatus) {
	t.Oppd = streken(d.Oppd)
	t.Strup = d.StrupNed
	if t.Strup == "" {
		t.Strup = d.StrupOpp
	}
	t.Strup = streken(t.Strup)
	t.Kabel = d.Kabel
	t.Gps = jaNei(d.GpsOk)
	t.Svakt = jaNei(d.SignalLavt)
	t.Sperre = streken(d.Sperre)
	t.Smelting = d.Smelting
	if d.Smelting != "" { // innstillingene er med i svaret bare når antennen gir dem
		t.Stromspar = jaNei(d.Stromspar)
	}
}

// antenneSkift gir hendelsene for det antennen selv oppgir utenom varslene sine.
func (s *overvaker) antenneSkift(n tilstand, ny func(slag, tittel, tekst string, alvor bool)) {
	if _, b := s.skift("oppd", n.Oppd, 1); b && n.Oppd != "-" {
		switch n.Oppd {
		case "venter på omstart":
			ny("oppd_klar", "Ny programvare til antennen er klar", hendelseRaad["install_pending"]+" Det gir et kort brudd.", false)
		case "feilet":
			ny("oppd_feilet", "Oppdateringen av antennen feilet", "", true)
		default:
			ny("oppd", "Antennen oppdaterer seg", "Status: "+n.Oppd+".", false)
		}
	}
	if g, b := s.skift("strup", n.Strup, 2); b {
		if n.Strup != "-" {
			ny("strup", "Starlink har begrenset farten", "Farten er "+n.Strup+".", false)
		} else {
			ny("strup_ok", "Farten er ikke lenger begrenset", "Før: "+g+".", false)
		}
	}
	if n.Kabel > 0 {
		if g, b := s.skift("kabel", strconv.Itoa(n.Kabel), 3); b {
			slag, tittel := "kabel_opp", "Kabelen til ruteren går raskere"
			if f, _ := strconv.Atoi(g); n.Kabel < f {
				slag, tittel = "kabel_ned", "Kabelen til ruteren går saktere"
			}
			ny(slag, tittel, fmt.Sprintf("Fra %s til %d Mbit/s.", g, n.Kabel), slag == "kabel_ned")
		}
	}
	if _, b := s.skift("gps", n.Gps, 60); b { // fem minutter: GPS er alltid borte en stund etter en omstart
		if n.Gps == "nei" {
			ny("gps", "Antennen har mistet GPS", "", true)
		} else {
			ny("gps_ok", "Antennen har GPS igjen", "", false)
		}
	}
	if _, b := s.skift("svakt", n.Svakt, 6); b {
		if n.Svakt == "ja" {
			ny("signal", "Svakt signal i antennen", "", true)
		} else {
			ny("signal_ok", "Signalet i antennen er normalt igjen", "", false)
		}
	}
	if g, b := s.skift("sperre", n.Sperre, 2); b {
		navn := func(k string) string {
			if t := sperreNavn[k]; t != "" {
				return t
			}
			return k
		}
		if n.Sperre != "-" {
			ny("sperre", "Starlink har sperret linja", "Årsak: "+navn(n.Sperre)+".", true)
		} else {
			ny("sperre_ok", "Linja er ikke lenger sperret", "Før: "+navn(g)+".", false)
		}
	}
	valg := map[string]string{"auto": "automatisk", "paa": "alltid på", "av": "av"}
	if g, b := s.skift("smelting", n.Smelting, 1); b {
		ny("smelting", "Snøsmelting er endret", "Fra "+valg[g]+" til "+valg[n.Smelting]+".", false)
	}
	if _, b := s.skift("stromspar", n.Stromspar, 1); b {
		t := "av"
		if n.Stromspar == "ja" {
			t = "på"
		}
		ny("stromspar", "Strømsparing er slått "+t, "", false)
	}
}
