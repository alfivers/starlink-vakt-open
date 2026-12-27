//go:build windows

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// 0.9.11: snarvei på skrivebordet, som i vanlige Windows-programmer. Brukeren velger det i oppsettet og kan ombestemme seg
// under Innstillinger. Den som har programmet fra før, får ingen snarvei uten å be om den.

const kanSkrivebord = true

var (
	sbShell      = sysDLL("shell32.dll")
	sbMappe      = sbShell.NewProc("SHGetKnownFolderPath")
	sbNavn       = sbShell.NewProc("SHParseDisplayName")
	sbFri        = iOle32.NewProc("CoTaskMemFree")
	idSkrivebord = iGUID{0xB4BFCC3A, 0xDB2C, 0x424C, [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}
)

// skrivebordFil er tom når Windows ikke vil si hvor skrivebordet er. Mappen kan være flyttet, for eksempel til en skytjeneste.
var skrivebordFil = sync.OnceValue(func() string {
	if sbMappe.Find() != nil || sbFri.Find() != nil {
		return ""
	}
	var p *uint16
	r, _, _ := sbMappe.Call(uintptr(unsafe.Pointer(&idSkrivebord)), 0, 0, uintptr(unsafe.Pointer(&p)))
	defer sbFri.Call(uintptr(unsafe.Pointer(p)))
	if int32(r) < 0 || p == nil {
		return ""
	}
	var u []uint16
	for i := uintptr(0); i < 1024; i++ {
		c := *(*uint16)(unsafe.Add(unsafe.Pointer(p), i*2))
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	if len(u) == 0 {
		return ""
	}
	return filepath.Join(syscall.UTF16ToString(u), "Linjevakt.lnk")
})

func harSnarvei() bool {
	f := skrivebordFil()
	if f == "" {
		return false
	}
	_, err := os.Stat(f)
	return err == nil
}

// settSkrivebord lager eller fjerner snarveien. Den lages i en egen prosess, som snarveien i Start-menyen.
func settSkrivebord(paa bool) error {
	f := skrivebordFil()
	if f == "" {
		return errors.New("fant ikke skrivebordet")
	}
	if !paa {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.New("fikk ikke fjernet snarveien. Slett den fra skrivebordet selv")
		}
		return nil
	}
	exe := installertExe()
	if iButikk() {
		var err error
		if exe, err = os.Executable(); err != nil {
			return err
		}
	} else if !erInstallert() {
		return errors.New("programmet kjører fra en egen mappe og er ikke installert")
	}
	c, avbryt := context.WithTimeout(context.Background(), 20*time.Second)
	defer avbryt()
	cmd := exec.CommandContext(c, exe, "-skrivebord")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if cmd.Run() != nil || !harSnarvei() {
		return errors.New("Windows lot oss ikke lage snarveien")
	}
	return nil
}

// pekTilPakken lar snarveien peke på appen fra Microsoft Store. Programfila der flytter seg ved hver oppdatering, så en
// vanlig sti ville sluttet å virke.
func pekTilPakken(lenke unsafe.Pointer) error {
	if sbNavn.Find() != nil {
		return errors.New("SHParseDisplayName mangler")
	}
	navn, err := syscall.UTF16PtrFromString(`shell:AppsFolder\` + butikkFamilie() + "!App")
	if err != nil {
		return err
	}
	var pidl unsafe.Pointer
	if r, _, _ := sbNavn.Call(uintptr(unsafe.Pointer(navn)), 0, uintptr(unsafe.Pointer(&pidl)), 0, 0); int32(r) < 0 || pidl == nil {
		return errors.New("fant ikke appen i Windows")
	}
	defer sbFri.Call(uintptr(pidl))
	if r := comKall(lenke, 5, uintptr(pidl)); int32(r) < 0 { // SetIDList
		return errors.New("SetIDList feilet")
	}
	return nil
}
