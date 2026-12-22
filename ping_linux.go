//go:build linux

package main

import (
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Linux (også Raspberry Pi) har «ping uten root» (ICMP-sokkel av typen DGRAM) når gruppen er med i
// net.ipv4.ping_group_range. Det er standard på nyere systemer. Ellers brukes TCP-måling.
type linuxPinger struct{}

func nyPinger() (pinger, string) {
	var l linuxPinger
	if _, err := l.ping(pingMaal[0], 1, pingTimeout); err != nil && (errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EPROTONOSUPPORT)) {
		return tcpPinger{}, "tcp"
	}
	return l, "icmp"
}

func (linuxPinger) ping(ip net.IP, seq uint16, timeout time.Duration) (time.Duration, error) {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, syscall.IPPROTO_ICMP)
	if err != nil {
		return 0, err
	}
	defer syscall.Close(fd)
	tv := syscall.NsecToTimeval(timeout.Nanoseconds())
	syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)
	// Ekko-forespørsel: type 8, kode 0. Kjernen fyller inn ID og sjekksum for denne typen sokkel.
	pkt := []byte{8, 0, 0, 0, 0, 0, byte(seq >> 8), byte(seq), 's', 't', 'a', 'r', 'l', 'i', 'n', 'k', '-', 'v', 'a', 'k', 't', 0, 0, 0}
	var sa syscall.SockaddrInet4
	copy(sa.Addr[:], ip.To4())
	t0 := time.Now()
	if err := syscall.Sendto(fd, pkt, 0, &sa); err != nil {
		return 0, err
	}
	buf := make([]byte, 256)
	for {
		n, from, err := syscall.Recvfrom(fd, buf, 0)
		if err == syscall.EINTR && time.Since(t0) < timeout {
			continue // et signal avbrøt ventingen: det er ikke en tapt pakke
		}
		if err != nil {
			return 0, errors.New("tapt")
		}
		if n >= 8 && buf[0] == 0 && buf[6] == byte(seq>>8) && buf[7] == byte(seq) && from4(from, ip) {
			return time.Since(t0), nil
		}
		if time.Since(t0) > timeout {
			return 0, errors.New("tapt")
		}
	}
}

// from4 sjekker at svaret kom fra adressen vi pinget.
func from4(from syscall.Sockaddr, ip net.IP) bool {
	sa, ok := from.(*syscall.SockaddrInet4)
	return ok && net.IP(sa.Addr[:]).Equal(ip.To4())
}

// standardGateway leser maskinens rutetabell (/proc/net/route) og gir adressen trafikken ut på
// internett går via (ruteren). Gir nil hvis den ikke finnes.
func standardGateway() net.IP {
	b, err := os.ReadFile("/proc/net/route")
	if err != nil || len(b) > 1<<20 {
		return nil
	}
	for _, linje := range strings.Split(string(b), "\n") {
		f := strings.Fields(linje)
		if len(f) < 4 || f[1] != "00000000" {
			continue
		}
		flagg, err1 := strconv.ParseUint(f[3], 16, 32)
		gw, err2 := strconv.ParseUint(f[2], 16, 32)
		if err1 != nil || err2 != nil || flagg&2 == 0 || gw == 0 {
			continue
		}
		return net.IPv4(byte(gw), byte(gw>>8), byte(gw>>16), byte(gw>>24)).To4() // lagret med minste byte først
	}
	return nil
}
