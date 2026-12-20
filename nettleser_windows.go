package main

import (
	"strings"
	"syscall"
	"unsafe"
)

// standardNettleser leser hvilken nettleser Windows bruker til https-lenker. Bare navnet, til diagnosen
// brukeren selv velger å legge ved en feilmelding.
func standardNettleser() string {
	sti, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\Shell\Associations\UrlAssociations\https\UserChoice`)
	navn, _ := syscall.UTF16PtrFromString("ProgId")
	var h syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, sti, 0, syscall.KEY_READ, &h) != nil {
		return "ukjent"
	}
	defer syscall.RegCloseKey(h)
	var buf [128]uint16
	n := uint32(unsafe.Sizeof(buf))
	if syscall.RegQueryValueEx(h, navn, nil, nil, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
		return "ukjent"
	}
	return nettleserNavn(strings.TrimSpace(syscall.UTF16ToString(buf[:])))
}
