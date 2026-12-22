package main

import (
	"errors"
	"net"
	"testing"
	"time"
)

type stumPinger struct{}

func (stumPinger) ping(net.IP, uint16, time.Duration) (time.Duration, error) {
	return 0, errors.New("tapt")
}

func TestRuterSomIkkeSvarer(t *testing.T) {
	let := 0
	r := ruterSvar{}
	for i := 0; i < ruterForsok; i++ {
		if r.ny(false, true, func() { let++ }) {
			t.Fatal("tap ført på en ruter som aldri har svart, mens nettet virker")
		}
	}
	if r.ny(false, true, func() { let++ }); let != 1 {
		t.Fatalf("skulle lett etter en annen måte én gang, ble %d", let)
	}
	r = ruterSvar{}
	if !r.ny(false, false, nil) {
		t.Fatal("nettet er borte og ruteren svarer ikke: det skal telle")
	}
	r.ny(true, true, nil)
	if !r.ny(false, true, nil) {
		t.Fatal("ruteren har svart før: et uteblitt svar skal telle")
	}
}

func TestStumRuterFaarIkkeSkylda(t *testing.T) {
	ip := net.IPv4(192, 168, 10, 1).To4()
	l := &Lokal{ruter: ip, rsvar: ruterSvar{maate: maateStum, provd: time.Now()}}
	if _, _, maalt := l.maalRuter(stumPinger{}, ip, 1, false); maalt {
		t.Fatal("en stum ruter skal ikke gi tall")
	}
	if k, _ := l.aarsak(100, 200); k == "lokal" {
		t.Fatal("en stum ruter fikk skylda for bruddet")
	}
	if s := l.status(); s.RuterMaate != maateStum {
		t.Fatalf("oversikten får ikke vite at ruteren er stum: %q", s.RuterMaate)
	}
}

func TestVelgMaate(t *testing.T) {
	m := []string{"ping", "hopp", "tcp:80"}
	if v := velgMaate(m, func(x string, nr int) bool { return x == "hopp" && nr != 1 }); v != "hopp" {
		t.Fatalf("fikk %q", v)
	}
	if v := velgMaate(m, func(x string, nr int) bool { return nr == 0 }); v != maateStum {
		t.Fatalf("ett tilfeldig svar er ikke nok, fikk %q", v)
	}
}

func TestTcpSvarAvvist(t *testing.T) {
	s, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	_, port, _ := net.SplitHostPort(s.Addr().String())
	ip := net.IPv4(127, 0, 0, 1)
	if _, err := tcpSvar(ip, port, time.Second); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := tcpSvar(ip, port, 3*time.Second); err != nil {
		t.Fatalf("avvist skal telle som svar: %v", err)
	}
}

func TestSammeNett(t *testing.T) {
	if !sammeNett(net.IPv4(10, 0, 0, 2), net.IPv4(10, 0, 0, 1)) || sammeNett(net.IPv4(10, 8, 0, 1), net.IPv4(10, 0, 0, 1)) || sammeNett(nil, net.IPv4(10, 0, 0, 1)) {
		t.Fatal("feil nett")
	}
}
