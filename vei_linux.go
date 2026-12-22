//go:build linux

package main

import (
	"encoding/binary"
	"errors"
	"net"
	"syscall"
	"time"
)

// sporLedd spør ett ledd på veien mot internett om adressen: en liten UDP-pakke som bare får leve nr ledd, og
// leddet der den stopper, svarer. Svaret leses fra feilkøen til sokkelen. Krever ikke root.
func sporLedd(nr int) (net.IP, bool) {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, syscall.IPPROTO_UDP)
	if err != nil {
		return nil, true
	}
	defer syscall.Close(fd)
	if syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_TTL, nr) != nil || syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_RECVERR, 1) != nil {
		return nil, true
	}
	var sa syscall.SockaddrInet4
	sa.Port = 33434
	copy(sa.Addr[:], pingMaal[0].To4())
	if syscall.Sendto(fd, []byte("starlink-vakt"), 0, &sa) != nil {
		return nil, true
	}
	buf, oob := make([]byte, 128), make([]byte, 512)
	for slutt := time.Now().Add(800 * time.Millisecond); time.Now().Before(slutt); time.Sleep(20 * time.Millisecond) {
		_, n, _, _, err := syscall.Recvmsg(fd, buf, oob, syscall.MSG_ERRQUEUE|syscall.MSG_DONTWAIT)
		if err != nil {
			continue
		}
		meld, err := syscall.ParseSocketControlMessage(oob[:n])
		if err != nil {
			return nil, false
		}
		for _, m := range meld {
			// struct sock_extended_err (16 byte), deretter adressen til den som svarte.
			if m.Header.Level != syscall.IPPROTO_IP || m.Header.Type != syscall.IP_RECVERR || len(m.Data) < 24 {
				continue
			}
			if binary.NativeEndian.Uint32(m.Data[0:4]) == uint32(syscall.ECONNREFUSED) || m.Data[5] != 11 { // kom helt fram
				return nil, true
			}
			ip := net.IPv4(m.Data[20], m.Data[21], m.Data[22], m.Data[23]).To4()
			if !ip.IsPrivate() {
				return nil, true
			}
			return ip, false
		}
	}
	return nil, false
}

// ruterHopp måler tiden til ruteren med en pakke mot internett som bare får leve ett ledd (se rutersvar.go).
// Med IP_RECVERR vekkes lesingen med en gang ruteren sier fra, og svaret ligger i feilkøen.
func ruterHopp(ruter net.IP, tid time.Duration) (time.Duration, error) {
	tapt := errors.New("tapt")
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, syscall.IPPROTO_UDP)
	if err != nil {
		return 0, err
	}
	defer syscall.Close(fd)
	tv := syscall.NsecToTimeval(tid.Nanoseconds())
	if syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_TTL, 1) != nil || syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_RECVERR, 1) != nil ||
		syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv) != nil {
		return 0, tapt
	}
	var sa syscall.SockaddrInet4
	sa.Port = 33434
	copy(sa.Addr[:], pingMaal[0].To4())
	t0 := time.Now()
	if err := syscall.Sendto(fd, []byte("starlink-vakt"), 0, &sa); err != nil {
		return 0, err
	}
	buf, oob := make([]byte, 128), make([]byte, 512)
	syscall.Recvfrom(fd, buf, 0) // gir alltid feil: enten sa ruteren fra, eller så gikk tiden ut
	d := time.Since(t0)
	_, n, _, _, err := syscall.Recvmsg(fd, buf, oob, syscall.MSG_ERRQUEUE|syscall.MSG_DONTWAIT)
	if err != nil {
		return 0, tapt
	}
	meld, err := syscall.ParseSocketControlMessage(oob[:n])
	if err != nil {
		return 0, tapt
	}
	for _, m := range meld { // struct sock_extended_err (16 byte), deretter adressen til den som svarte
		if m.Header.Level == syscall.IPPROTO_IP && m.Header.Type == syscall.IP_RECVERR && len(m.Data) >= 24 && m.Data[5] == 11 &&
			sammeNett(net.IPv4(m.Data[20], m.Data[21], m.Data[22], m.Data[23]), ruter) {
			return d, nil
		}
	}
	return 0, tapt
}
