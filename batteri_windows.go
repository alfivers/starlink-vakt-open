//go:build windows

package main

import "unsafe"

var stromStatusFn = sysKernel.NewProc("GetSystemPowerStatus")

func paaBatteri() bool {
	var s struct {
		Nett, Flagg, Prosent, Sparing byte
		Igjen, Full                   uint32
	}
	r, _, _ := stromStatusFn.Call(uintptr(unsafe.Pointer(&s)))
	return r != 0 && s.Nett == 0 // 0 = batteri, 1 = strømnett, 255 = ukjent
}
