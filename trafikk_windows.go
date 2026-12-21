//go:build windows

package main

import (
	"syscall"
	"time"
	"unsafe"
)

const pcHver = 900 * time.Millisecond

// kortTeller leser hvor mange byte kortet har tatt imot og sendt.
func kortTeller(indeks int, _ string) (inn, ut uint64, ok bool) {
	rad := syscall.MibIfRow{Index: uint32(indeks)}
	if syscall.GetIfEntry(&rad) != nil {
		return 0, 0, false
	}
	return uint64(rad.InOctets), uint64(rad.OutOctets), true
}

// erKabelKort spør Windows om kortet er et kablet nettverkskort (type 6). Trådløse kort har type 71.
func erKabelKort(indeks int, _ string) bool {
	var str uint32
	syscall.GetAdaptersInfo(nil, &str)
	if str == 0 || str > 1<<20 {
		return false
	}
	buf := make([]byte, str)
	forste := (*syscall.IpAdapterInfo)(unsafe.Pointer(&buf[0]))
	if syscall.GetAdaptersInfo(forste, &str) != nil {
		return false
	}
	for k := forste; k != nil; k = k.Next {
		if int(k.Index) == indeks {
			return k.Type == 6
		}
	}
	return false
}
