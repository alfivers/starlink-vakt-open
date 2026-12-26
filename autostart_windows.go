//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// Autostart på Windows: en oppføring under «Run» i brukerens egen del av registeret (det samme stedet som
// vises under Oppstartsapper i Windows-innstillingene). Ingen administrator. Går ikke det, brukes en liten
// .cmd-fil i Oppstart-mappen, som i tidligere versjoner.
func oppstartFil() string {
	return filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "Starlink-vakt.cmd")
}

func harRunOppforing() bool {
	sti, _ := syscall.UTF16PtrFromString(runNokkel)
	var h syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, sti, 0, syscall.KEY_READ, &h) != nil {
		return false
	}
	defer syscall.RegCloseKey(h)
	navn, _ := syscall.UTF16PtrFromString("Starlink-vakt")
	var n uint32
	return syscall.RegQueryValueEx(h, navn, nil, nil, nil, &n) == nil
}

func harAutostart() bool {
	if iButikk() {
		return butikkHarAutostart()
	}
	if harRunOppforing() {
		return true
	}
	_, err := os.Stat(oppstartFil())
	return err == nil
}

func settAutostart(paa bool) error {
	if iButikk() {
		return butikkSettAutostart(paa)
	}
	if !paa {
		if h, err := regAapne(runNokkel); err == nil {
			navn, _ := syscall.UTF16PtrFromString("Starlink-vakt")
			iRegDeleteValue.Call(h, uintptr(unsafe.Pointer(navn)))
			syscall.RegCloseKey(syscall.Handle(h))
		}
		err := os.Remove(oppstartFil())
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if h, err := regAapne(runNokkel); err == nil {
		err = regSettTekst(h, "Starlink-vakt", `"`+exe+`" -ikke-aapne`)
		syscall.RegCloseKey(syscall.Handle(h))
		if err == nil && harRunOppforing() {
			os.Remove(oppstartFil()) // den gamle måten trengs ikke lenger
			return nil
		}
	}
	innhold := "@echo off\r\nchcp 65001 >nul\r\nrem Starter Starlink-vakt (starlink.iversenonline.no) minimert. Slett denne filen for å stoppe autostart.\r\nstart \"Starlink-vakt\" /min \"" + exe + "\" -ikke-aapne\r\n"
	return os.WriteFile(oppstartFil(), []byte(innhold), 0o644)
}
