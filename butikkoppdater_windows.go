//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
	"unsafe"
)

// Oppdatering fra Microsoft Store (0.9.13). Windows bytter ikke en pakke som er i bruk, og dette programmet er alltid
// i bruk. Derfor ber programmet selv butikken om å hente og installere en ny versjon. Butikken laster ned, kontrollerer
// og installerer: programmet rører aldri en programfil. Windows lukker programmet mens det skjer, og åpner det igjen
// etterpå (gjenapneEtterOppdatering). Det virker bare når brukeren har automatiske oppdateringer på i Microsoft Store
// og ikke er på et nett med datagrense. Ellers sier programmet fra som før.

var (
	iidStoreStatisk = iGUID{0x9c06ee5f, 0x15c0, 0x4e72, [8]byte{0x93, 0x30, 0xd6, 0x19, 0x1c, 0xeb, 0xd1, 0x9c}} // IStoreContextStatics
	iidStore3       = iGUID{0xe26226ca, 0x1a01, 0x4730, [8]byte{0x85, 0xa6, 0xec, 0xc8, 0x96, 0xe4, 0xae, 0x38}} // IStoreContext3
	iidPakkerad     = iGUID{0x6b076c51, 0x849e, 0x5ec5, [8]byte{0xae, 0xd5, 0x9b, 0x05, 0x85, 0x59, 0x19, 0x02}} // IIterable<StorePackageUpdate>
)

const (
	butikkForst = 2 * time.Minute // så programmet er i gang, og Windows vet at det skal åpnes igjen
	butikkHver  = time.Hour
	butikkTak   = 20 * time.Minute // så lenge kan nedlastingen ta
)

var errButikkAv = errors.New("automatiske oppdateringer er slått av i Microsoft Store, eller nettet har en datagrense")

// butikkOppdater ber butikken hente og installere det som er nytt. antall er hvor mange oppdateringer den fant.
func butikkOppdater(foer func()) (antall uint32, err error) {
	err = medWinRT(func() error {
		fab, err := winFabrikk("Windows.Services.Store.StoreContext", &iidStoreStatisk)
		if err != nil {
			return err
		}
		defer comKall(fab, 2)
		var ctx, ctx3, op, rad, iter, op2 unsafe.Pointer
		if r := comKall(fab, 6, uintptr(unsafe.Pointer(&ctx))); int32(r) < 0 || ctx == nil { // GetDefault
			return fmt.Errorf("fikk ikke kontakt med Microsoft Store: 0x%x", uint32(r))
		}
		defer comKall(ctx, 2)
		if r := comKall(ctx, 23, uintptr(unsafe.Pointer(&op))); int32(r) < 0 || op == nil { // GetAppAndOptionalStorePackageUpdatesAsync
			return fmt.Errorf("Microsoft Store svarte ikke: 0x%x", uint32(r))
		}
		defer comKall(op, 2)
		if err := winVentTil(op, time.Minute); err != nil {
			return err
		}
		if r := comKall(op, 8, uintptr(unsafe.Pointer(&rad))); int32(r) < 0 || rad == nil {
			return fmt.Errorf("fikk ikke lista fra Microsoft Store: 0x%x", uint32(r))
		}
		defer comKall(rad, 2)
		if r := comKall(rad, 7, uintptr(unsafe.Pointer(&antall))); int32(r) < 0 { // get_Size
			return errors.New("fikk ikke lest lista fra Microsoft Store")
		}
		if antall == 0 {
			return nil
		}
		if r := comKall(ctx, 0, uintptr(unsafe.Pointer(&iidStore3)), uintptr(unsafe.Pointer(&ctx3))); int32(r) < 0 || ctx3 == nil {
			return errors.New("denne utgaven av Windows kan ikke oppdatere fra programmet")
		}
		defer comKall(ctx3, 2)
		var kan byte
		if r := comKall(ctx3, 6, uintptr(unsafe.Pointer(&kan))); int32(r) < 0 || kan == 0 { // get_CanSilentlyDownloadStorePackageUpdates
			return errButikkAv
		}
		if r := comKall(rad, 0, uintptr(unsafe.Pointer(&iidPakkerad)), uintptr(unsafe.Pointer(&iter))); int32(r) < 0 || iter == nil {
			return fmt.Errorf("lista fra Microsoft Store kunne ikke brukes: 0x%x", uint32(r))
		}
		defer comKall(iter, 2)
		foer()
		if r := comKall(ctx3, 8, uintptr(iter), uintptr(unsafe.Pointer(&op2))); int32(r) < 0 || op2 == nil { // TrySilentDownloadAndInstallStorePackageUpdatesAsync
			return fmt.Errorf("Microsoft Store ville ikke oppdatere: 0x%x", uint32(r))
		}
		defer comKall(op2, 2)
		if err := winVentTil(op2, butikkTak); err != nil {
			return err
		}
		var res unsafe.Pointer
		if r := comKall(op2, 10, uintptr(unsafe.Pointer(&res))); int32(r) < 0 || res == nil { // GetResults, etter fire funksjoner for framdrift
			return errors.New("fikk ikke svaret fra Microsoft Store")
		}
		defer comKall(res, 2)
		var st int32
		if r := comKall(res, 6, uintptr(unsafe.Pointer(&st))); int32(r) < 0 || st != 3 { // get_OverallState, 3 = ferdig
			return fmt.Errorf("oppdateringen ble ikke ferdig (tilstand %d)", st)
		}
		return nil
	})
	return antall, err
}

// butikkOppdaterLokke spør butikken rett etter start, hver time, og med en gang serveren sier at en ny versjon er godkjent.
func (a *App) butikkOppdaterLokke(ctx context.Context) {
	sist := ""
	for vent := butikkForst; ; vent = butikkHver {
		select {
		case <-ctx.Done():
			return
		case <-a.butikkNa:
		case <-time.After(vent):
		}
		a.mu.Lock()
		klar, fart := a.cfg.Godtatt != "", a.status.FartKjorer
		a.mu.Unlock()
		if !klar {
			continue
		}
		if fart { // ikke midt i en hastighetstest
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Minute):
			}
		}
		n, err := butikkOppdater(func() {
			log.Println("Ny versjon i Microsoft Store: henter og installerer")
			a.settOppd("Henter ny versjon fra Microsoft Store. Programmet lukkes et øyeblikk og åpnes igjen.", nil)
			a.lager.skrivVentende() // Windows kan lukke programmet når som helst etter dette
		})
		switch {
		case err != nil:
			if err.Error() != sist { // én linje i loggen, ikke én i timen
				log.Println("Oppdatering fra Microsoft Store:", err)
			}
			sist = err.Error()
			if n > 0 {
				a.settOppd("En nyere versjon er klar i Microsoft Store. Åpne Microsoft Store, velg Nedlastinger og hent den der.", nil)
			}
		case n == 0:
			sist = ""
			a.settOppd("Du har versjon "+versjon+", den nyeste i Microsoft Store.", nil)
		}
	}
}
