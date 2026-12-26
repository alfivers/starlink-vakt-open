//go:build windows

package main

import (
	"errors"
	"os"
	"sync"
	"syscall"
	"unsafe"
)

var (
	sigTrust  = sysDLL("wintrust.dll")
	sigVerify = sigTrust.NewProc("WinVerifyTrust")
	sigProv   = sigTrust.NewProc("WTHelperProvDataFromStateData")
	sigSigner = sigTrust.NewProc("WTHelperGetProvSignerFromChain")
	sigSert   = sigTrust.NewProc("WTHelperGetProvCertFromChain")
	sigNavn   = nokCrypt.NewProc("CertGetNameStringW")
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
	s, _ := filUtgiver(sti)
	return s
}

// filUtgiver gir i tillegg navnet på den som har signert, når signaturen er gyldig.
func filUtgiver(sti string) (signatur, utgiver string) {
	p, err := syscall.UTF16PtrFromString(sti)
	if err != nil || sigVerify.Find() != nil {
		return "ukjent", ""
	}
	f := &sigFil{Sti: p}
	f.Str = uint32(unsafe.Sizeof(*f))
	d := &sigData{Vindu: 2, Valg: 1, Fil: f, Tilstand: 1, Flagg: 0x1000 | 0x10} // bare det som ligger på maskinen, uten tilbakekallingssjekk
	d.Str = uint32(unsafe.Sizeof(*d))
	r, _, _ := sigVerify.Call(^uintptr(0), uintptr(unsafe.Pointer(&sigHandling)), uintptr(unsafe.Pointer(d)))
	defer func() { // slipp det Windows holdt på mens vi leste navnet
		d.Tilstand = 2
		sigVerify.Call(^uintptr(0), uintptr(unsafe.Pointer(&sigHandling)), uintptr(unsafe.Pointer(d)))
	}()
	switch uint32(r) {
	case 0:
		return "gyldig", utgiverNavn(d.TilstandDat)
	case 0x800B0100: // TRUST_E_NOSIGNATURE
		return "ingen", ""
	case 0x80096010: // TRUST_E_BAD_DIGEST
		return "ugyldig", ""
	}
	return "ukjent", ""
}

func utgiverNavn(tilstand uintptr) string {
	if tilstand == 0 || sigProv.Find() != nil || sigSigner.Find() != nil || sigSert.Find() != nil || sigNavn.Find() != nil {
		return ""
	}
	prov, _, _ := sigProv.Call(tilstand)
	if prov == 0 {
		return ""
	}
	signerer, _, _ := sigSigner.Call(prov, 0, 0, 0)
	if signerer == 0 {
		return ""
	}
	r, _, _ := sigSert.Call(signerer, 0)
	if r == 0 {
		return ""
	}
	sert := *(**struct { // starten av CRYPT_PROVIDER_CERT
		Str  uint32
		Sert uintptr
	})(unsafe.Pointer(&r))
	var b [256]uint16
	n, _, _ := sigNavn.Call(sert.Sert, 4, 0, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b))) // 4 = navnet slik Windows viser det
	if n < 2 {
		return ""
	}
	return syscall.UTF16ToString(b[:])
}

// sjekkUtgiver krever at en ny versjon er kodesignert av samme utgiver som den som kjører. Navnet sammenlignes, ikke
// sertifikatet, for det fornyes hvert år. Er den som kjører ikke signert (egne bygg), gjelder bare signaturen i manifestet.
func sjekkUtgiver(naa, ny string) error {
	s, vi := filUtgiver(naa)
	if s != "gyldig" || vi == "" {
		return nil
	}
	if s, de := filUtgiver(ny); s != "gyldig" || de != vi {
		return errors.New("den nye fila er ikke kodesignert av samme utgiver. Den blir ikke installert")
	}
	return nil
}

var (
	egenSigEn sync.Once
	egenSigV  = "ukjent"
)

func egenSignatur() string {
	egenSigEn.Do(func() {
		if iButikk() { // Microsoft signerer pakken, ikke programfila
			egenSigV = "butikk"
			return
		}
		if exe, err := os.Executable(); err == nil {
			egenSigV = filSignatur(exe)
		}
	})
	return egenSigV
}
