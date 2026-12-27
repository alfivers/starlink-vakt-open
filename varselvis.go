package main

// Slik ser og høres varslene ut (0.9.12): et tegn foran tittelen, så brukeren ser hva det gjelder uten å lese,
// og lyd bare når det er noe å gjøre noe med. Tegnet legges på når varselet vises, og står ikke i loggen.

import (
	"fmt"
	"strings"
	"time"
)

func varselTegn(v Varsel) string {
	switch v.Type {
	case "brudd":
		return "🔴"
	case "tilbake":
		return "🟢"
	case "tap", "ping", "jitter":
		return "🟡"
	case "storm", "storm_naa":
		return "⚠️"
	case "vind":
		return "💨"
	case "regn":
		return "🌧️"
	case "sno":
		return "❄️"
	case "sol":
		return "🌌"
	case "rekord":
		return "🚀"
	case "morgen":
		return "🌅"
	case "hoy_bruk", "forbruk", "kvote":
		return "📊"
	case "oppdatering":
		return "✨"
	case "reserve":
		return "🔀"
	case "wifi_svak":
		return "📶"
	case "ny_enhet", "prov":
		return "👋"
	case "ny_ip", "ny_punkt", "nettvalg", "antenne_ny", "antenne_sted":
		return "🌐"
	case "kabel", "kabel_veksler", antVarselForan + stromSlag:
		return "🔌"
	}
	return "📡" // resten kommer fra antennen
}

// varselLyd er usann for det som bare er greit å vite. Alvorlige varsler har alltid lyd.
func varselLyd(v Varsel) bool {
	if v.Alvor {
		return true
	}
	switch v.Type {
	case "rekord", "morgen", "oppdatering", "sol", "ny_ip", "ny_punkt", "ant_oppd", "ant_strup":
		return false
	}
	return !strings.HasPrefix(v.Type, antVarselForan)
}

// bruddTekst er teksten når nettet har falt ut. Det viktigste står først, for boksen viser bare et par linjer.
func bruddTekst(n Naa) string {
	t := "Ingen svar siden kl. " + time.Unix(n.BruddFra, 0).Format("15:04") + "."
	if a := varselAarsak[n.Aarsak]; a != "" {
		t += " Trolig årsak: " + a + "."
	}
	return t + " Du får beskjed når det er tilbake."
}

// dagStart er midnatt samme dag.
func dagStart(t time.Time) int64 {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()).Unix()
}

// bruddIdag sier hvor mange brudd det har vært i dag, når det er flere enn ett. Korte hakk teller ikke.
func bruddIdag(bb []Brudd) string {
	n := 0
	for _, b := range bb {
		if b.D >= bruddVarselSek {
			n++
		}
	}
	if n < 2 {
		return ""
	}
	return fmt.Sprintf(" Det er %d brudd i dag.", n)
}
