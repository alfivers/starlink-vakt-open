//go:build windows

package main

import "unsafe"

var stromStatusFn = sysKernel.NewProc("GetSystemPowerStatus")

type stromTall struct {
	Nett, Flagg, Prosent, Sparing byte
	Igjen, Full                   uint32
}

func lesStrom() (s stromTall, ok bool) {
	r, _, _ := stromStatusFn.Call(uintptr(unsafe.Pointer(&s)))
	return s, r != 0
}

func paaBatteri() bool {
	s, ok := lesStrom()
	return ok && s.Nett == 0 // 0 = batteri, 1 = strømnett, 255 = ukjent
}

// sparerStrom: «Strømsparing» i Windows er på.
func sparerStrom() bool {
	s, ok := lesStrom()
	return ok && s.Sparing == 1
}

// fullFart ber Windows om ikke å bremse programmet i bakgrunnen. Windows gjør ellers klokka i programmer uten synlig vindu
// grovere, og da måles pingen for høyt. Programmet bruker svært lite uansett. Finnes ikke valget (Windows 10), skjer ingenting.
func fullFart() {
	fn := sysKernel.NewProc("SetProcessInformation")
	if fn.Find() != nil {
		return
	}
	v := struct{ Versjon, Styrer, Paa uint32 }{1, 1 | 4, 0} // 1 = farten, 4 = klokka. Paa = 0: ikke brems noen av dem
	const denne, brems = ^uintptr(0), 4
	fn.Call(denne, brems, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
}
