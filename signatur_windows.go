//go:build windows

package main

import (
	"os"
	"sync"
	"syscall"
	"unsafe"
)

var (
	sigTrust  = sysDLL("wintrust.dll")
	sigVerify = sigTrust.NewProc("WinVerifyTrust")
)

type sigFil struct {
	Str   uint32
	Sti   *uint16
	Fil   uintptr
	Kjent uintptr
}

type sigData struct {
	Str         uint32
	Policy, SIP uintptr
	Vindu       uint32 // 2 = vis aldri noe
	Tilbakekalt uint32 // 0 = ikke spør på nettet
	Valg        uint32 // 1 = en fil
	Fil         *sigFil
	Tilstand    uint32
	TilstandDat uintptr
	URL         *uint16
	Flagg       uint32
	Bruk        uint32
	Innst       uintptr
}

// WINTRUST_ACTION_GENERIC_VERIFY_V2
var sigHandling = syscall.GUID{Data1: 0x00AAC56B, Data2: 0xCD44, Data3: 0x11D0, Data4: [8]byte{0x8C, 0xC2, 0x00, 0xC0, 0x4F, 0xC2, 0x95, 0xEE}}

// filSignatur spør Windows om kodesignaturen til en fil. Ingenting hentes fra nettet.
// Gir gyldig, ingen, ugyldig (fila er endret) eller ukjent (Windows kjenner ikke utstederen, eller kunne ikke svare).
func filSignatur(sti string) string {
	p, err := syscall.UTF16PtrFromString(sti)
	if err != nil || sigVerify.Find() != nil {
		return "ukjent"
	}
	f := &sigFil{Sti: p}
	f.Str = uint32(unsafe.Sizeof(*f))
	d := &sigData{Vindu: 2, Valg: 1, Fil: f, Flagg: 0x1000 | 0x10} // bare det som ligger på maskinen, uten tilbakekallingssjekk
	d.Str = uint32(unsafe.Sizeof(*d))
	r, _, _ := sigVerify.Call(^uintptr(0), uintptr(unsafe.Pointer(&sigHandling)), uintptr(unsafe.Pointer(d)))
	switch uint32(r) {
	case 0:
		return "gyldig"
	case 0x800B0100: // TRUST_E_NOSIGNATURE
		return "ingen"
	case 0x80096010: // TRUST_E_BAD_DIGEST
		return "ugyldig"
	}
	return "ukjent"
}

var (
	egenSigEn sync.Once
	egenSigV  = "ukjent"
)

func egenSignatur() string {
	egenSigEn.Do(func() {
		if exe, err := os.Executable(); err == nil {
			egenSigV = filSignatur(exe)
		}
	})
	return egenSigV
}
