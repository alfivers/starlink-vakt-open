package main

// Spørsmålet om riktig nett (0.9.12): brukeren har valgt fiber, mobil eller noe annet, men adressen ut mot internett er
// Starlinks. Da spør programmet én gang. Det bytter aldri selv. På VPN spørres det ikke: da vet vi ikke hva linja hjemme er.

const (
	nettSpurt   = 1 // varselet er vist, og kortet står på forsiden til det er besvart
	nettSvart   = 2 // brukeren har sagt at valget er riktig, eller har valgt på nytt
	nettTvilMin = 2 // så mange sendinger på rad må komme fra Starlink. Det er normalt et kvarter mellom dem
)

var nettNavn = map[string]string{"fiber": "fiber", "mobil": "mobilt bredbånd", "kabel": "kabel eller DSL", "annet": "et annet nett"}

// nettTvil teller sendinger på rad der serveren kjente igjen Starlink. Svaret er sant når det er på tide å spørre.
// Kalles med a.mu holdt.
func (a *App) nettTvil(starlink, vpn bool) bool {
	if !starlink || vpn || a.cfg.Nett == "" || a.cfg.Nett == "sl" || a.cfg.Godtatt == "" {
		a.nettTreff = 0
		return false
	}
	a.nettTreff++
	if a.nettTreff < nettTvilMin || a.cfg.NettSpurt != 0 {
		return false
	}
	a.cfg.NettSpurt = nettSpurt
	return true
}

// spoerOmNett kalles etter hver sending med det serveren så.
func (a *App) spoerOmNett(starlink bool) {
	vpn := vpnNaa()
	a.mu.Lock()
	spoer, valgt := a.nettTvil(starlink, vpn), nettNavn[a.cfg.Nett]
	a.mu.Unlock()
	if !spoer {
		return
	}
	a.lagre()
	a.meld(Varsel{Type: "nettvalg", Tittel: "Er du på Starlink nå?", Tekst: "Linja går ut via Starlink, men du har valgt " + valgt + ". Åpne Linjevakt og velg det som er riktig.", Kort: "nettkort"})
}

// lesAntennen sier om antennen skal leses. Med a.mu holdt. Oversikten viser antennen både når brukeren har valgt Starlink,
// og når serveren kjenner igjen Starlink på adressen. Lesingen må følge samme regel, ellers står det «Får ikke lest antennen».
func (a *App) lesAntennen() bool {
	return a.cfg.Nett == "" || a.cfg.Nett == "sl" || a.status.Starlink != nil && *a.status.Starlink
}
