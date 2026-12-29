//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Utgaven i Microsoft Store er den samme programfila, lagt i en pakke. Programmet merker selv at det kjører fra
// pakken, og da er det Windows og butikken som tar seg av det programmet ellers gjør selv:
//   - installasjon, snarvei og avinstallering: programmet kopierer seg ikke til programmappen
//   - oppdatering: nye versjoner kommer bare fra butikken, og programmet henter aldri en programfil
//   - start med Windows: en oppstartsoppgave i pakken, som brukeren også ser under Oppstartsapper
// Målingene ligger i pakkens egen datamappe. Windows sletter den når programmet avinstalleres.

var (
	buFamilie     = sysKernel.NewProc("GetCurrentPackageFamilyName")
	buGjenapne    = sysKernel.NewProc("RegisterApplicationRestart")
	buCombase     = sysDLL("combase.dll")
	buInit        = buCombase.NewProc("RoInitialize")
	buSlutt       = buCombase.NewProc("RoUninitialize")
	buFabrikk     = buCombase.NewProc("RoGetActivationFactory")
	buLagTekst    = buCombase.NewProc("WindowsCreateString")
	buFriTekst    = buCombase.NewProc("WindowsDeleteString")
	iidOppstart   = iGUID{0xee5b60bd, 0xa148, 0x41a7, [8]byte{0xb2, 0x6e, 0xe8, 0xb8, 0x8a, 0x1e, 0x62, 0xf8}} // IStartupTaskStatics
	iidAsync      = iGUID{0x00000036, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}                             // IAsyncInfo
	iidAppInstans = iGUID{0x9d11e77f, 0x9ea6, 0x47af, [8]byte{0xa6, 0xec, 0x46, 0x78, 0x4c, 0x5b, 0xa2, 0x54}} // IAppInstanceStatics
	iidAktivert   = iGUID{0xcf651713, 0xcd08, 0x4fd8, [8]byte{0xb6, 0x97, 0xa2, 0x81, 0xb6, 0x54, 0x4e, 0x2e}} // IActivatedEventArgs
)

const butikkOppgave = "StarlinkVaktStart" // det samme navnet som i pakkens manifest (cmd/butikk-pakke.ps1)
const appInstansArg = 7                   // GetActivatedEventArgs er funksjon 7 i IAppInstanceStatics

// butikkFamilie er pakkens navn hos Windows, eller tomt når programmet ikke kjører fra en pakke.
var butikkFamilie = sync.OnceValue(func() string {
	if buFamilie.Find() != nil {
		return ""
	}
	b := make([]uint16, 256)
	n := uint32(len(b))
	if r, _, _ := buFamilie.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&b[0]))); r != 0 {
		return ""
	}
	return syscall.UTF16ToString(b)
})

func iButikk() bool { return butikkFamilie() != "" }

// butikkData er datamappen i pakkens eget område.
func butikkData() string {
	if !iButikk() || os.Getenv("LOCALAPPDATA") == "" {
		return ""
	}
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", butikkFamilie(), "LocalState", "data")
}

// installertOppsatt: utgaven fra nettsiden ligger på maskinen og er tatt i bruk. En som bare er lastet ned og aldri satt opp, skal
// ikke stoppe utgaven fra butikken (0.9.12).
func installertOppsatt() bool {
	if _, err := os.Stat(installertExe()); err != nil {
		return false
	}
	c, ok := lesOppsett(filepath.Join(installMappe(), "data"))
	return ok && c.Godtatt != ""
}

// butikkKjorer: utgaven fra Microsoft Store måler på denne maskinen nå.
func butikkKjorer() bool {
	kl := &http.Client{Timeout: 3 * time.Second}
	res, err := kl.Get(fmt.Sprintf("http://127.0.0.1:%d/api/status", standardPort))
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var s struct {
		Butikk bool `json:"butikk"`
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&s) == nil && s.Butikk
}

// butikkStart kjøres tidlig ved oppstart fra pakken. Er det Windows som starter programmet ved innlogging, åpnes ikke
// oversikten. Finnes utgaven fra nettsiden på maskinen, skal ikke to programmer måle samtidig: da gir denne seg.
// Svaret er sant når programmet skal avslutte.
func butikkStart(ingenNettleser *bool) bool {
	if !iButikk() {
		return false
	}
	if startetAvWindows() {
		*ingenNettleser = true
	}
	if *ingenNettleser && kjorerAllerede(standardPort) {
		return true
	}
	if !installertOppsatt() || kjorerAllerede(standardPort) {
		gjenapneEtterOppdatering()
		return false // kjører et program fra før, viser main vinduet til det
	}
	if !*ingenNettleser {
		visFeil("Linjevakt fra nettsiden er allerede installert på denne maskinen. Du trenger bare én av dem.\n\nStart den fra Start-menyen for å fortsette med målingene du har.\n\nVil du heller bruke utgaven fra Microsoft Store, avinstallerer du den andre først. Målingene blir ikke med over.")
	}
	return true
}

// gjenapneEtterOppdatering ber Windows starte programmet igjen når butikken har lukket det for å oppdatere. Windows
// avgjør selv om det skjer. Ellers starter programmet ved neste innlogging. Gjelder ikke etter krasj og omstart av maskinen.
func gjenapneEtterOppdatering() {
	if buGjenapne.Find() != nil {
		return
	}
	arg, _ := syscall.UTF16PtrFromString("-ikke-aapne")
	const ikkeKrasj, ikkeHeng, ikkeOmstart = 1, 2, 8
	if r, _, _ := buGjenapne.Call(uintptr(unsafe.Pointer(arg)), ikkeKrasj|ikkeHeng|ikkeOmstart); int32(r) < 0 {
		log.Printf("Åpnes ikke av seg selv etter oppdatering fra butikken: 0x%x", uint32(r))
	}
}

// medWinRT kjører f på en egen tråd der Windows sine nyere grensesnitt er slått på.
func medWinRT(f func() error) error {
	if err := buCombase.Load(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := buInit.Call(1); int32(r) < 0 { // 1 = flertrådet
		return errors.New("RoInitialize feilet")
	}
	defer buSlutt.Call()
	return f()
}

func winTekst(s string) (uintptr, error) {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h uintptr
	if r, _, _ := buLagTekst.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h))); int32(r) < 0 {
		return 0, errors.New("WindowsCreateString feilet")
	}
	return h, nil
}

func winFabrikk(klasse string, iid *iGUID) (unsafe.Pointer, error) {
	k, err := winTekst(klasse)
	if err != nil {
		return nil, err
	}
	defer buFriTekst.Call(k)
	var f unsafe.Pointer
	if r, _, _ := buFabrikk.Call(k, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&f))); int32(r) < 0 || f == nil {
		return nil, errors.New("fant ikke " + klasse)
	}
	return f, nil
}

// winVent venter til en IAsyncOperation er ferdig. Resultatet hentes etterpå med GetResults (funksjon 8).
func winVent(op unsafe.Pointer) error { return winVentTil(op, 10*time.Second) }

func winVentTil(op unsafe.Pointer, tak time.Duration) error {
	var info unsafe.Pointer
	if r := comKall(op, 0, uintptr(unsafe.Pointer(&iidAsync)), uintptr(unsafe.Pointer(&info))); int32(r) < 0 || info == nil {
		return errors.New("IAsyncInfo mangler")
	}
	defer comKall(info, 2)
	steg := 10 * time.Millisecond
	for frist := time.Now().Add(tak); time.Now().Before(frist); time.Sleep(steg) {
		steg = min(steg+5*time.Millisecond, 500*time.Millisecond)
		var st int32
		if r := comKall(info, 7, uintptr(unsafe.Pointer(&st))); int32(r) < 0 {
			return errors.New("Windows svarte ikke")
		}
		switch st {
		case 0: // pågår
		case 1:
			return nil
		default:
			return errors.New("Windows avviste forespørselen")
		}
	}
	return errors.New("Windows svarte ikke i tide")
}

// medOppgave henter oppstartsoppgaven i pakken og gir den til f.
func medOppgave(f func(oppg unsafe.Pointer) error) error {
	return medWinRT(func() error {
		fab, err := winFabrikk("Windows.ApplicationModel.StartupTask", &iidOppstart)
		if err != nil {
			return err
		}
		defer comKall(fab, 2)
		id, err := winTekst(butikkOppgave)
		if err != nil {
			return err
		}
		defer buFriTekst.Call(id)
		var op, oppg unsafe.Pointer
		if r := comKall(fab, 7, id, uintptr(unsafe.Pointer(&op))); int32(r) < 0 || op == nil { // GetAsync
			return errors.New("fant ikke oppstartsoppgaven")
		}
		defer comKall(op, 2)
		if err := winVent(op); err != nil {
			return err
		}
		if r := comKall(op, 8, uintptr(unsafe.Pointer(&oppg))); int32(r) < 0 || oppg == nil {
			return errors.New("fant ikke oppstartsoppgaven")
		}
		defer comKall(oppg, 2)
		return f(oppg)
	})
}

// Tilstandene til oppstartsoppgaven: 0 av, 1 slått av av brukeren i Windows, 2 på, 3 stengt av en administrator, 4 på av en administrator.
func oppgavePaa(t int32) bool { return t == 2 || t == 4 }

var (
	butikkAutoMu  sync.Mutex
	butikkAutoTid time.Time
	butikkAutoPaa bool
)

// butikkHarAutostart spør Windows høyst hvert femte sekund. Oversikten spør oftere enn det.
func butikkHarAutostart() bool {
	butikkAutoMu.Lock()
	defer butikkAutoMu.Unlock()
	if time.Since(butikkAutoTid) < 5*time.Second {
		return butikkAutoPaa
	}
	butikkAutoTid = time.Now()
	err := medOppgave(func(oppg unsafe.Pointer) error {
		var t int32
		if r := comKall(oppg, 8, uintptr(unsafe.Pointer(&t))); int32(r) < 0 { // get_State
			return errors.New("fikk ikke lest tilstanden")
		}
		butikkAutoPaa = oppgavePaa(t)
		return nil
	})
	if err != nil {
		log.Println("Autostart:", err)
	}
	return butikkAutoPaa
}

func butikkSettAutostart(paa bool) error {
	butikkAutoMu.Lock()
	defer butikkAutoMu.Unlock()
	butikkAutoTid = time.Time{} // les på nytt neste gang
	return medOppgave(func(oppg unsafe.Pointer) error {
		if !paa {
			if r := comKall(oppg, 7); int32(r) < 0 { // Disable
				return errors.New("Windows lot oss ikke slå av oppstarten")
			}
			return nil
		}
		var op unsafe.Pointer
		if r := comKall(oppg, 6, uintptr(unsafe.Pointer(&op))); int32(r) < 0 || op == nil { // RequestEnableAsync
			return errors.New("Windows lot oss ikke slå på oppstarten")
		}
		defer comKall(op, 2)
		if err := winVent(op); err != nil {
			return err
		}
		var t int32
		if r := comKall(op, 8, uintptr(unsafe.Pointer(&t))); int32(r) < 0 {
			return errors.New("Windows svarte ikke")
		}
		if !oppgavePaa(t) { // slått av av brukeren før: da kan bare brukeren slå det på igjen
			return errors.New("Windows holder oppstarten avslått. Åpne Innstillinger i Windows, velg Apper og Oppstart, og slå på Linjevakt")
		}
		return nil
	})
}

// startetAvWindows er sant når det var oppstartsoppgaven som startet programmet, og ikke brukeren.
func startetAvWindows() (ja bool) {
	err := medWinRT(func() error {
		fab, err := winFabrikk("Windows.ApplicationModel.AppInstance", &iidAppInstans)
		if err != nil {
			return err
		}
		defer comKall(fab, 2)
		var arg unsafe.Pointer
		if r := comKall(fab, appInstansArg, uintptr(unsafe.Pointer(&arg))); int32(r) < 0 || arg == nil { // GetActivatedEventArgs
			return nil // ingen opplysninger: regnes som startet av brukeren
		}
		defer comKall(arg, 2)
		var h unsafe.Pointer
		if r := comKall(arg, 0, uintptr(unsafe.Pointer(&iidAktivert)), uintptr(unsafe.Pointer(&h))); int32(r) < 0 || h == nil {
			return nil
		}
		defer comKall(h, 2)
		var slag int32
		if r := comKall(h, 6, uintptr(unsafe.Pointer(&slag))); int32(r) >= 0 { // get_Kind
			ja = slag == 1020 // ActivationKind.StartupTask
		}
		return nil
	})
	if err != nil {
		log.Println("Oppstart fra pakken:", err)
	}
	return ja
}

func erButikkData(dir string) bool {
	d := butikkData()
	return d != "" && strings.EqualFold(filepath.Clean(dir), d)
}
