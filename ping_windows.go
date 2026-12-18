//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"net"
	"syscall"
	"time"
	"unsafe"
)

// Windows har en innebygd ping-funksjon (IcmpSendEcho i iphlpapi.dll) som virker uten administrator.
var (
	iphlpapi         = syscall.NewLazyDLL("iphlpapi.dll")
	pIcmpCreateFile  = iphlpapi.NewProc("IcmpCreateFile")
	pIcmpCloseHandle = iphlpapi.NewProc("IcmpCloseHandle")
	pIcmpSendEcho    = iphlpapi.NewProc("IcmpSendEcho")
)

type winPinger struct{}

func nyPinger() (pinger, string) {
	if err := iphlpapi.Load(); err != nil {
		return tcpPinger{}, "tcp"
	}
	var w winPinger
	if _, err := w.ping(pingMaal[0], 1, pingTimeout); err != nil {
		if _, err2 := (tcpPinger{}).ping(pingMaal[0], 1, pingTimeout); err2 == nil {
			return tcpPinger{}, "tcp"
		}
	}
	return w, "icmp"
}

func (winPinger) ping(ip net.IP, _ uint16, timeout time.Duration) (time.Duration, error) {
	h, _, _ := pIcmpCreateFile.Call()
	if h == 0 || h == ^uintptr(0) {
		return 0, errors.New("IcmpCreateFile feilet")
	}
	defer pIcmpCloseHandle.Call(h)
	adr := binary.LittleEndian.Uint32(ip.To4()) // samme bytes i minnet som nettverksrekkefølge
	data := [16]byte{'s', 't', 'a', 'r', 'l', 'i', 'n', 'k', '-', 'v', 'a', 'k', 't'}
	var svar [256]byte
	t0 := time.Now()
	n, _, _ := pIcmpSendEcho.Call(h, uintptr(adr), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0,
		uintptr(unsafe.Pointer(&svar[0])), uintptr(len(svar)), uintptr(timeout.Milliseconds()))
	d := time.Since(t0)
	if n == 0 {
		return 0, errors.New("tapt")
	}
	if binary.LittleEndian.Uint32(svar[0:4]) != adr { // svaret må komme fra adressen vi pinget
		return 0, errors.New("tapt")
	}
	if status := binary.LittleEndian.Uint32(svar[4:8]); status != 0 {
		return 0, errors.New("tapt")
	}
	return d, nil
}

var pGetBestRoute = iphlpapi.NewProc("GetBestRoute")

// standardGateway spør Windows hvilken adresse trafikken ut på internett går via (ruteren).
// Bruker den innebygde funksjonen GetBestRoute. Gir nil hvis den ikke finnes.
func standardGateway() net.IP {
	if pGetBestRoute.Find() != nil {
		return nil
	}
	var rad [56]byte // MIB_IPFORWARDROW: 14 tall på 4 byte. Neste hopp ligger i byte 12–15
	maal := binary.LittleEndian.Uint32(pingMaal[0].To4())
	if r, _, _ := pGetBestRoute.Call(uintptr(maal), 0, uintptr(unsafe.Pointer(&rad[0]))); r != 0 {
		return nil
	}
	gw := net.IPv4(rad[12], rad[13], rad[14], rad[15]).To4()
	if gw.IsUnspecified() {
		return nil
	}
	return gw
}
