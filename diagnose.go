package main

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Diagnosen: en kort tekst brukeren selv kan kopiere og lime inn til Starlink-support, i et forum eller i en
// melding. Ingenting sendes noe sted herfra. Teksten har verken enhets-ID, ruteradresse eller andre personlige ting.

// hjemmeVurdering ser på den siste timen og sier fra hvis hjemmenettet (WiFi eller ruter) ser ut til å være det
// svakeste leddet: ruteren svarer tregt eller taper pinger mens internett ellers er friskt.
func (a *App) hjemmeVurdering(t int64) (tittel, tekst string) {
	mm := a.lager.minutter(t - 3600)
	var rm []float64
	var rtap, itap float64
	var rn, in int
	for _, m := range mm {
		if m.O > 0 {
			continue // under et brudd er alt borte uansett: da sier tallene ikke hvor det svake leddet er
		}
		if m.RN {
			if m.R > 0 {
				rm = append(rm, float64(m.R))
			}
			rtap += float64(m.RL)
			rn++
		}
		itap += float64(m.L)
		in++
	}
	if rn < 10 || in < 10 {
		return "", "" // for lite å gå på
	}
	med, rt, it := median(rm), rtap/float64(rn), itap/float64(in)
	lok := a.lokalMedSml()
	svakt := lok.Wifi != nil && lok.Wifi.Signal > 0 && lok.Wifi.Signal < 40
	switch {
	case rt >= 2 && it >= 1 && it >= rt/2: // går pingene tapt hjemme, merkes det også ute. Tap bare mot ruteren er ruteren som nedprioriterer ping
		return "Hjemmenettet ser ut til å være det svake leddet",
			fmt.Sprintf("Ruteren tapte %.1f %% av pingene den siste timen, og mot internett tapte den %.1f %%. Det peker på WiFi, kabel eller ruter hjemme, ikke på antennen eller Starlink.", rt, it)
	case med > 20 && it < 1:
		return "Hjemmenettet svarer tregt",
			fmt.Sprintf("Ruteren svarer i snitt på %.0f ms den siste timen (vanlig er under 5 ms på kabel og under 15 ms på WiFi). Prøv kabel, eller flytt deg nærmere ruteren.", med)
	case svakt:
		return "Svakt WiFi-signal", fmt.Sprintf("WiFi-signalet er %d %%. Under 40 %% gir ofte hakking, selv når Starlink er i orden.", lok.Wifi.Signal)
	}
	return "", ""
}

// vurdering gir en setning om hvor feilen sannsynligvis ligger, ut fra den siste timen. Det er en pekepinn, ikke en fasit.
func (a *App) vurdering(t int64) string {
	s := a.vurderingSL(t)
	if !a.paaStarlink() { // fiber, mobil, kabel: ingen antenne og ingen Starlink å peke på
		s = strings.NewReplacer("eller hos Starlink", "eller hos internettleverandøren", "hos antennen eller lenger ute", "hos internettleverandøren eller lenger ute",
			"Hjemmenettet og antennen ser friske ut", "Hjemmenettet ser friskt ut", "friskt ut, men antennen er ikke målt.", "friskt ut.", "men ruteren og antennen er ikke målt", "men ruteren er ikke målt").Replace(s)
	}
	return s
}

func (a *App) vurderingSL(t int64) string {
	mm := a.lager.minutter(t - 3600)
	var brudd, n, uten int // uten: minutter uten brudd, der snittene kan sammenlignes
	var rl, pd, ind, hind float64
	var rn, dn int
	for _, m := range mm {
		n++
		brudd += m.O
		if m.O > 0 {
			continue
		}
		uten++
		ind += float64(m.L)
		if m.RN {
			rl += float64(m.RL)
			rn++
		}
		if m.DN {
			pd += float64(m.PD)
			hind += float64(m.H)
			dn++
		}
	}
	if paa, _ := reserven.naa(); paa {
		return "Trafikken går ikke ut via Starlink nå. Det kan være reservelinja i ruteren, mobildeling eller VPN."
	}
	if n < 10 {
		return "For lite data ennå til å si noe (trenger minst ti minutter)."
	}
	tap := ind / float64(max(uten, 1))
	if brudd == 0 && tap < 1 {
		return "Ingen brudd og lite pakketap den siste timen. Linja ser frisk ut."
	}
	if s := bruddAarsak(a.lager.alleBrudd(t - 3600)); s != "" {
		return s
	}
	if rn > 0 && rl/float64(rn) >= 2 && tap >= 1 {
		return "Mest sannsynlig hjemme: ruteren taper pinger (WiFi, kabel eller ruter)."
	}
	if dn > 0 && hind/float64(dn) >= 3 {
		return "Mest sannsynlig hindring i sikten: antennen melder at noe skygger for himmelen."
	}
	if dn > 0 && pd/float64(dn) >= 2 {
		return "Mest sannsynlig hos Starlink: antennens egen ping til Starlink-punktet taper."
	}
	if rn == 0 && dn == 0 {
		return "Internett taper pinger, men ruteren og antennen er ikke målt. Da går det ikke an å si hvor feilen ligger."
	}
	if dn == 0 {
		return "Hjemmenettet ser friskt ut, men antennen er ikke målt. Internett taper pinger, så feilen ligger trolig hos antennen eller lenger ute."
	}
	if rn == 0 {
		return "Antennen ser frisk ut, men ruteren er ikke målt. Internett taper pinger, så feilen kan ligge i hjemmenettet eller ute på nettet."
	}
	return "Hjemmenettet og antennen ser friske ut, men internett taper pinger: sannsynligvis ute på nettet eller hos Starlink."
}

// bruddAarsak sier hvor bruddene lå, ut fra årsaken som ble funnet mens de pågikk. Den som tok lengst tid, gjelder.
// Er årsaken til mesteparten av bruddtiden ukjent, sies ingenting.
func bruddAarsak(bb []Brudd) string {
	sek := map[string]int{}
	sum, mest := 0, ""
	for _, b := range bb {
		sek[b.K] += b.D
		sum += b.D
	}
	for _, k := range []string{"lokal", "hindring", "nett", "antenne", "ute"} {
		if sek[k] > sek[mest] || (mest == "" && sek[k] > 0) {
			mest = k
		}
	}
	if mest == "" || sek[mest]*2 < sum {
		return ""
	}
	return map[string]string{
		"lokal":    "Mest sannsynlig hjemme: ruteren svarte heller ikke under bruddet (WiFi, kabel eller ruter).",
		"hindring": "Mest sannsynlig hindring i sikten: antennen meldte at noe skygget for himmelen under bruddet.",
		"nett":     "Mest sannsynlig hos Starlink: antennen hadde strøm, men fant ikke nett eller satellitt under bruddet.",
		"antenne":  "Antennen var selv ute av drift under bruddet, for eksempel omstart, oppdatering eller varmevern.",
		"ute":      "Ruteren svarte under bruddet, så hjemmenettet ser friskt ut. Feilen lå hos antennen eller lenger ute.",
	}[mest]
}

func (a *App) diagnoseTekst() string {
	t := time.Now().Unix()
	a.mu.Lock()
	nett := a.cfg.Nett
	a.mu.Unlock()
	naa := a.maal.naa()
	lok := a.lokalMedSml()
	mm := a.lager.minutter(t - 86400)
	bb := a.lager.alleBrudd(t - 86400)
	var l strings.Builder
	fmt.Fprintf(&l, "Linjevakt %s (%s), %s\n", versjon, osNavn(), time.Now().Format("2006-01-02 15:04"))
	fmt.Fprintf(&l, "Nett: %s\n", nett)
	l.WriteString("Vurdering siste time: " + a.vurdering(t) + "\n")
	if tt, tx := a.hjemmeVurdering(t); tt != "" {
		l.WriteString(tt + ": " + tx + "\n")
	}
	var tot, sek int
	var a1, b1, jit, tap []float64
	for _, m := range mm {
		sek += m.O
		if m.A > 0 {
			a1 = append(a1, float64(m.A))
		}
		if m.B > 0 {
			b1 = append(b1, float64(m.B))
		}
		jit = append(jit, float64(m.J))
		tap = append(tap, float64(m.L))
		tot++
	}
	fmt.Fprintf(&l, "\nSiste 24 timer (%d målte minutter):\n", tot)
	fmt.Fprintf(&l, "- Ping 1.1.1.1: median %.0f ms, 8.8.8.8: median %.0f ms\n", median(a1), median(b1))
	fmt.Fprintf(&l, "- Jitter: median %.1f ms. Pakketap: snitt %.2f %%\n", median(jit), snitt(tap))
	fmt.Fprintf(&l, "- Brudd: %d, til sammen %s\n", len(bb), sekunderTekst(sek))
	sort.Slice(bb, func(i, j int) bool { return bb[i].D > bb[j].D })
	for i, b := range bb {
		if i >= 5 {
			break
		}
		fmt.Fprintf(&l, "  • %s, %s, årsak: %s\n", time.Unix(b.S, 0).Format("02.01. 15:04"), sekunderTekst(b.D), aarsakNorsk(b.K))
	}
	if lok.Paa {
		fmt.Fprintf(&l, "\nNå: ruter %.0f ms", lok.RuterMs)
		if lok.Wifi != nil && lok.Wifi.Signal > 0 {
			fmt.Fprintf(&l, ", WiFi-signal %d %% (%s)", lok.Wifi.Signal, lok.Wifi.Baand)
		}
		l.WriteString("\n")
		if d := lok.Dish; d != nil {
			fmt.Fprintf(&l, "Antennen melder: hindring %.1f %%, ping til Starlink-punktet %.0f ms, tap %.1f %%, programvare %s\n", d.Hindring, d.PopPing, d.PopTap, d.Sw)
			if d.Signal > 0 || d.Kabel > 0 {
				fmt.Fprintf(&l, "Signalkvalitet %.0f %%, kabel til ruteren %d Mbit/s\n", d.Signal, d.Kabel)
			}
			if h := lok.Hist; h != nil {
				if h.Watt > 0 {
					fmt.Fprintf(&l, "Strømforbruk siste kvarter: %.0f W i snitt, %.0f W på det meste\n", h.Watt, h.WattMaks)
				}
				if s := h.Sml; s != nil {
					fmt.Fprintf(&l, "Antennens egen bruddlogg siden %s: %d brudd på minst 3 sekunder (programmet målte %d), og %d kortere hakk\n", time.Unix(s.Fra, 0).Format("02.01. 15:04"), s.Antenne, s.Egne, s.Korte)
				}
			}
			if len(d.Varsler) > 0 {
				l.WriteString("Varsler fra antennen: " + strings.Join(d.Varsler, ", ") + "\n")
			}
		}
	}
	if naa.Brudd {
		l.WriteString("Brudd pågår akkurat nå.\n")
	}
	d := a.dom(t)
	fmt.Fprintf(&l, "\nSiste time: %d hakk, %d sene svar. Tap mot 1.1.1.1: %.1f %%, mot 8.8.8.8: %.1f %%\n", d["hakk"], d["sene"], tall(d["tap_a"]), tall(d["tap_b"]))
	fmt.Fprintf(&l, "Navneoppslag (DNS): %.0f ms. Kryptert tilkobling til vg.no: %.0f ms. IPv6: %v\n", tall(d["dns_ms"]), tall(d["tls_ms"]), d["ipv6"])
	if d["cgnat"] == true {
		fmt.Fprintf(&l, "Starlinks første punkt (100.64.0.1) svarer på %.0f ms. Linja går gjennom delt adresse (CGNAT).\n", tall(d["punkt_ms"]))
	}
	if m, _ := d["monster"].(string); m != "" {
		l.WriteString(m + "\n")
	}
	for _, r := range antenneRaad(lok.Dish) {
		l.WriteString("Antennen: " + r + "\n")
	}
	l.WriteString("\nMålt med Linjevakt (åpen kildekode). Tallene er fra min egen maskin.\n")
	return l.String()
}

// tall gjør om et tall av ukjent type til float64 (0 hvis det mangler).
func tall(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	}
	return 0
}

func snitt(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var s float64
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func aarsakNorsk(k string) string {
	switch k {
	case "hindring":
		return "hindring i sikten"
	case "nett":
		return "antennen fant ikke nett eller satellitt"
	case "antenne":
		return "antennen selv (omstart eller oppdatering)"
	case "lokal":
		return "hjemmenettet (før ruteren)"
	case "ute":
		return "utenfor ruteren"
	}
	return "ukjent"
}

func (a *App) apiDiagnose(w http.ResponseWriter, r *http.Request) {
	tekst := a.diagnoseTekst()
	if n := standardNettleser(); n != "" {
		tekst += "Standard nettleser: " + n + "\n"
	}
	// Vinduet oppgir hvilken versjon koden i det er fra. Bare et gyldig versjonsnummer tas med.
	if s := r.URL.Query().Get("side"); versjonForm.MatchString(s) && s != versjon {
		tekst += "Vinduet viser kode fra versjon " + s + "\n"
	}
	if r.URL.Query().Get("utvikler") == "1" { // tilbakemeldingen til utvikleren: brukeren ser hele vedlegget før det sendes
		tekst += a.utviklerTekst()
	}
	a.mu.Lock()
	a.sistDiagnose = tekst
	a.mu.Unlock()
	svarJSON(w, map[string]any{"ok": true, "tekst": tekst})
}

// varselNorsk forklarer varslene antennen selv melder, med et råd. Varsler som ikke står her, vises ikke.
var varselNorsk = map[string]string{
	"motors_stuck":                  "Motorene i antennen står fast. Sjekk at ingenting hindrer den i å bevege seg, og kontakt Starlink hvis det varer.",
	"thermal_shutdown":              "Antennen har slått seg av fordi den er for varm eller for kald.",
	"thermal_throttle":              "Antennen er varm og holder igjen på farten til den er kjøligere.",
	"unexpected_location":           "Antennen står et annet sted enn abonnementet gjelder for. Sjekk adressen i Starlink-appen.",
	"mast_not_near_vertical":        "Masten står skjevt. Rett den opp, så får antennen bedre sikt.",
	"slow_ethernet_speeds":          "Kabelen mellom antennen og ruteren går saktere enn den skal. Sjekk pluggene, og bytt kabel hvis det varer.",
	"slow_ethernet_speeds_100":      "Kabelen mellom antennen og ruteren går bare i 100 Mbit/s. Sjekk pluggene, og bytt kabel hvis det varer.",
	"install_pending":               "Ny programvare til antennen er klar. Den installeres om natta eller på tidspunktet du har valgt. Du kan også starte den selv i Starlink-appen.",
	"is_heating":                    "Antennen varmer seg for å smelte snø og is. Det er normalt om vinteren.",
	"power_supply_thermal_throttle": "Strømforsyningen er varm og holder igjen. Gi den luft rundt seg.",
	"is_power_save_idle":            "Antennen er i strømsparing.",
	"low_motor_current":             "Motorene i antennen får lite strøm. Kontakt Starlink hvis det varer.",
	"lower_signal_than_predicted":   "Signalet er svakere enn ventet. Sjekk om noe skygger for antennen, eller om det ligger snø på den.",
	"dish_water_detected":           "Antennen melder vann der det ikke skal være. Kontakt Starlink.",
	"router_water_detected":         "Ruteren melder vann der det ikke skal være. Kontakt Starlink.",
	"upsu_router_port_slow":         "Porten til ruteren på strømforsyningen går sakte. Prøv en annen kabel.",
	"no_ethernet_link":              "Antennen har ikke kontakt med ruteren gjennom kabelen. Sjekk pluggene.",
}

// antenneRaad gir korte setninger om det antennen selv melder: varsler med råd, og om den nylig har startet på nytt.
func antenneRaad(d *DishStatus) []string {
	if d == nil {
		return nil
	}
	var ut []string
	for _, v := range d.Varsler {
		if t := varselNorsk[v]; t != "" {
			ut = append(ut, t)
		}
	}
	if d.Oppe > 0 && d.Oppe < 24*3600 {
		hvorfor := "ofte en programvareoppdatering"
		if d.Oppstart != "" {
			hvorfor = "antennen oppgir: " + d.Oppstart
		}
		ut = append(ut, "Antennen startet på nytt "+time.Unix(d.Tid-int64(d.Oppe), 0).Format("02.01. kl. 15:04")+". Et brudd rundt det tidspunktet skyldes omstarten ("+hvorfor+").")
	}
	if d.Kabel > 0 && d.Kabel < 1000 {
		ut = append(ut, fmt.Sprintf("Kabelen mellom antennen og ruteren er koblet opp på %d Mbit/s. Farten kan ikke bli høyere enn det. Sjekk pluggene, og bytt kabel hvis det varer.", d.Kabel))
	}
	if d.SignalLavt {
		ut = append(ut, "Antennen melder at signalet har vært lavt lenge. Sjekk om noe skygger for antennen, eller om det ligger snø på den.")
	}
	if d.StrupNed != "" {
		ut = append(ut, "Farten ned er "+d.StrupNed+". Det er Starlink som holder igjen, ikke en feil hos deg.")
	} else if d.StrupOpp != "" {
		ut = append(ut, "Farten opp er "+d.StrupOpp+". Det er Starlink som holder igjen, ikke en feil hos deg.")
	}
	if d.Oppd == "venter på omstart" {
		ut = append(ut, "Ny programvare til antennen er klar. Den installeres om natta eller på tidspunktet du har valgt. Du kan også starte den selv i Starlink-appen. Det gir et kort brudd.")
	}
	if d.Batteri != nil && !d.Batteri.Lader && d.Batteri.Pst <= 20 {
		ut = append(ut, fmt.Sprintf("Batteriet i antennen er på %d %% og lades ikke.", d.Batteri.Pst))
	}
	return ut
}

// langvarig sier fra når linja har vært dårlig tre døgn på rad: da er det verdt å kontakte leverandøren.
func (a *App) langvarig(t int64) string {
	// Regnes høyst én gang i minuttet: tre døgn med minutter kopieres for hvert kall.
	a.huskMu.Lock()
	if a.langMin == t/60 {
		s := a.langSist
		a.huskMu.Unlock()
		return s
	}
	a.huskMu.Unlock()
	s := a.langvarigRegn(t)
	a.huskMu.Lock()
	a.langMin, a.langSist = t/60, s
	a.huskMu.Unlock()
	return s
}

func (a *App) langvarigRegn(t int64) string {
	daarlige := 0
	for d := int64(0); d < 3; d++ {
		var brudd, n int
		var tap float64
		for _, m := range a.lager.minutter(t - (d+1)*86400) {
			if m.T >= t-d*86400 {
				break
			}
			n++
			brudd += m.O
			tap += float64(m.L)
		}
		if n < 360 { // under seks timer målt det døgnet: for lite å dømme på
			return ""
		}
		if brudd >= 120 || tap/float64(n) >= 2 {
			daarlige++
		}
	}
	if daarlige < 3 {
		return ""
	}
	return "Linja har hatt mye brudd eller pakketap tre døgn på rad. Se vurderingen over. Ligger feilen ikke hjemme hos deg, kan du kontakte leverandøren: «Kopier diagnose» under Innstillinger lager en tekst du kan lime inn."
}

// dom samler det oversikten viser øverst: hvor feilen sannsynligvis ligger, og tallene bak.
func (a *App) dom(t int64) map[string]any {
	var hakk, sene int
	var la, lb float64
	var n int
	for _, m := range a.lager.minutter(t - 3600) {
		hakk += m.K
		sene += m.S
		la += float64(m.LA)
		lb += float64(m.LB)
		n++
	}
	ut := map[string]any{"tekst": a.vurdering(t), "hakk": hakk, "sene": sene, "monster": a.monster(), "langvarig": a.langvarig(t), "uten_nett": a.maal.utenNett.Load()}
	if n > 0 {
		ut["tap_a"], ut["tap_b"] = la/float64(n), lb/float64(n)
	}
	lok := a.lokalMedSml()
	ut["antenne"] = antenneRaad(lok.Dish)
	for _, l := range lok.Vei {
		if l.Adr == starlinkPunkt && l.Sett {
			ut["cgnat"] = true
			ut["punkt_ms"] = l.Ms
		}
	}
	for k, v := range ekstra.status() {
		ut[k] = v
	}
	return ut
}

// monster gir teksten om 15-sekundersmønsteret. Det gjelder bare Starlink.
func (a *App) monster() string {
	a.mu.Lock()
	nett := a.cfg.Nett
	a.mu.Unlock()
	if nett != "" && nett != "sl" {
		return ""
	}
	return monster15.tekst()
}
