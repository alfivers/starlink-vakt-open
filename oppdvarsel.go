package main

import (
	"runtime"
	"time"
)

// Påminnelser om oppdatering (0.8.2): den som har slått av automatisk oppdatering, får beskjed om en ny versjon
// mer enn én gang. Først med en gang, så etter ett og to døgn, og deretter hver tredje dag, bare på dagtid.
// Hvor mange som er vist, huskes i oppsettet, så en omstart ikke gir nye varsler.

// OppdVarsel er det programmet husker om versjonen det minner om.
type OppdVarsel struct {
	Nr     int   `json:"nr"`
	Antall int   `json:"antall"`
	Sist   int64 `json:"sist"`
}

const (
	paaminnFraKl = 9
	paaminnTilKl = 21
)

// skalPaaminne sier om det er tid for et varsel om versjon nr.
func skalPaaminne(v OppdVarsel, nr int, na time.Time) bool {
	if v.Nr != nr || v.Antall == 0 {
		return true
	}
	if na.Hour() < paaminnFraKl || na.Hour() >= paaminnTilKl {
		return false
	}
	dager := int64(1)
	switch {
	case v.Antall == 2:
		dager = 2
	case v.Antall > 2:
		dager = 3
	}
	return na.Unix()-v.Sist >= dager*24*3600
}

// paaminnTekst blir litt tydeligere for hver gang, men aldri sur.
func paaminnTekst(versjon string, antall int) (tittel, tekst string) {
	switch {
	case antall == 0:
		return "Ny versjon av Starlink-vakt", "Starlink-vakt " + versjon + " er klar. Vi anbefaler å oppdatere. Det tar under ett minutt, og målingene dine beholdes."
	case antall < 3:
		return "Oppdateringen venter fortsatt", "Starlink-vakt " + versjon + " er klar, og vi anbefaler å oppdatere."
	}
	return "Du har en gammel versjon", "Starlink-vakt " + versjon + " venter på deg. Slå på automatisk oppdatering, så slipper du disse påminnelsene."
}

// varselKanTrykkes: på Windows installerer et trykk på varselet den nye versjonen. Varslene på Mac og Linux kan ikke
// trykkes på, så der brukes knappen i oversikten.
const varselKanTrykkes = runtime.GOOS == "windows"

// oppdaterFraVarsel godkjenner versjonen varselet gjaldt. Den hentes og sjekkes på nytt før noe installeres. Er en
// annen versjon klar nå, åpnes bare oversikten, så brukeren ser hva som installeres.
func (a *App) oppdaterFraVarsel(nr int) bool {
	a.mu.Lock()
	klar := nr > 0 && a.status.NyNr == nr
	a.mu.Unlock()
	if !klar {
		return false
	}
	select {
	case a.installerNa <- nr:
	default: // allerede godkjent
	}
	return true
}

// paaminnOmOppdatering viser et varsel når det er tid for det.
func (a *App) paaminnOmOppdatering(m *manifest) {
	na := time.Now()
	a.mu.Lock()
	v, av := a.cfg.OppdVarsel, a.cfg.VarselAv
	a.mu.Unlock()
	if av || !a.harSamtykke() || !skalPaaminne(v, m.Nr, na) {
		return
	}
	if v.Nr != m.Nr {
		v = OppdVarsel{Nr: m.Nr}
	}
	tittel, tekst := paaminnTekst(m.Versjon, v.Antall)
	if varselKanTrykkes {
		tekst += " Trykk her for å oppdatere nå."
	}
	if !a.meld(Varsel{Type: "oppdatering", Tittel: tittel, Tekst: tekst, Kort: "nyversjon"}) {
		return // «ikke forstyrr» eller nok varsler i dag: prøv igjen senere
	}
	v.Antall++
	v.Sist = na.Unix()
	a.mu.Lock()
	a.cfg.OppdVarsel = v
	a.mu.Unlock()
	a.lagre()
}
