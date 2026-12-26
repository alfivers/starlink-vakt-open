//go:build windows

package main

import (
	"encoding/base64"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	nokCrypt = sysDLL("crypt32.dll")
	nokLaas  = nokCrypt.NewProc("CryptProtectData")
	nokAapne = nokCrypt.NewProc("CryptUnprotectData")
	nokFri   = sysKernel.NewProc("LocalFree")
)

type dataBlob struct {
	Str  uint32
	Data *byte
}

// dpapi krypterer eller åpner med nøkkelen Windows har for denne brukeren. ID-en er med som ekstra låsedata.
func dpapi(fn *syscall.LazyProc, inn []byte, id string) ([]byte, bool) {
	if len(inn) == 0 || len(id) == 0 || fn.Find() != nil {
		return nil, false
	}
	e := []byte("starlink-vakt|" + id)
	a, b := dataBlob{uint32(len(inn)), &inn[0]}, dataBlob{uint32(len(e)), &e[0]}
	var ut dataBlob
	r, _, _ := fn.Call(uintptr(unsafe.Pointer(&a)), 0, uintptr(unsafe.Pointer(&b)), 0, 0, 1, uintptr(unsafe.Pointer(&ut))) // 1 = vis aldri noe vindu
	if r == 0 || ut.Data == nil {
		return nil, false
	}
	k := append([]byte(nil), unsafe.Slice(ut.Data, ut.Str)...)
	nokFri.Call(uintptr(unsafe.Pointer(ut.Data)))
	return k, true
}

func lagNokkel(id, nokkel string) (string, error) {
	b, ok := dpapi(nokLaas, []byte(nokkel), id)
	if !ok {
		return "", errNokkelUtenLager
	}
	return "dpapi:" + base64.StdEncoding.EncodeToString(b), nil
}

func lesNokkel(id, merke string) (string, error) {
	v, ok := strings.CutPrefix(merke, "dpapi:")
	b, err := base64.StdEncoding.DecodeString(v)
	if !ok || err != nil {
		return "", errNokkelBorte
	}
	k, ok := dpapi(nokAapne, b, id)
	if !ok {
		return "", errNokkelBorte
	}
	return string(k), nil
}

func glemNokkel(string) {} // den krypterte nøkkelen ligger i innstillingsfila og slettes med den

// fastPlass: bare installasjonen på fast plass. Kjøres programmet fra en minnepinne, må nøkkelen kunne være med.
func fastPlass(dir string) bool {
	return erButikkData(dir) || strings.EqualFold(filepath.Clean(dir), filepath.Join(installMappe(), "data"))
}
