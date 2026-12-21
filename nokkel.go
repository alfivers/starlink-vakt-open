package main

// Enhetsnøkkelen (0.8.1) beviser overfor mottaket at sendingen kommer fra denne enheten. På Windows ligger den kryptert med
// DPAPI, og på Mac i nøkkelringen. Da hjelper det ikke å kopiere innstillingsfila til en annen maskin. Linux har
// ikke noe felles nøkkellager, så der ligger den som før i en fil bare brukeren kan lese.

import (
	"errors"
	"log"
)

var (
	errNokkelBorte     = errors.New("nøkkelen finnes ikke lenger på denne maskinen")
	errNokkelUtenLager = errors.New("maskinen har ikke noe nøkkellager")
)

func hexNokkel(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// skjulNokkelen flytter nøkkelen fra innstillingsfila til maskinens nøkkellager. Den leses tilbake og sammenlignes før
// klarteksten slettes. En oppdatert maskin venter en time: til da kan en eldre versjon hentes tilbake og finne nøkkelen.
func (a *App) skjulNokkelen() {
	a.mu.Lock()
	id, nokkel, ferdig := a.cfg.ID, a.cfg.Nokkel, a.cfg.NokkelK != "" || a.slettet
	a.mu.Unlock()
	if ferdig || !hexNokkel(nokkel) || !fastPlass(a.dir) {
		return
	}
	merke, err := lagNokkel(id, nokkel)
	if err == nil {
		var igjen string
		if igjen, err = lesNokkel(id, merke); err == nil && igjen != nokkel {
			err = errNokkelBorte
		}
	}
	if err != nil {
		if !errors.Is(err, errNokkelUtenLager) {
			log.Println("Nøkkelen ble ikke flyttet til nøkkellageret:", err)
		}
		return
	}
	a.mu.Lock()
	if a.cfg.ID == id && !a.slettet {
		a.cfg.NokkelK = merke
	}
	a.mu.Unlock()
	a.lagre()
}

// aapneNokkelen henter nøkkelen ved oppstart, og igjen før en sending hvis nøkkelringen var låst første gang.
func (a *App) aapneNokkelen() error {
	a.mu.Lock()
	id, nokkel, merke := a.cfg.ID, a.cfg.Nokkel, a.cfg.NokkelK
	a.mu.Unlock()
	if nokkel != "" || merke == "" {
		return nil
	}
	n, err := lesNokkel(id, merke)
	if err == nil && !hexNokkel(n) {
		err = errNokkelBorte
	}
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg.Nokkel = n
	a.mu.Unlock()
	return nil
}
