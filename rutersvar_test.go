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

type svarPinger struct{}

func (svarPinger) ping(net.IP, uint16, time.Duration) (time.Duration, error) {
	return 48 * time.Millisecond, nil
}

// Default gateway går foran adressen som ble lagret da programmet ble satt opp, også i bypass.
func TestRuterenErDefaultGateway(t *testing.T) {
	for _, x := range []struct{ gw, valgt, vil, kilde string }{
		{"192.168.10.1", "192.168.1.1", "192.168.10.1", "funnet"},
		{"192.168.10.1", "", "192.168.10.1", "funnet"},
		{"100.64.0.1", "192.168.1.1", "100.64.0.1", kildeStarlink},
		{"", "192.168.0.1", "192.168.0.1", "valgt"},
		{"8.8.8.8", "192.168.0.1", "192.168.0.1", "valgt"},
		{"100.128.0.1", "192.168.0.1", "192.168.0.1", "valgt"},
		{"", "", standardRuter, "standard"},
	} {
		ip, kilde := velgRuter(net.ParseIP(x.gw), x.valgt, svarPinger{})
		if ip.String() != x.vil || kilde != x.kilde {
			t.Errorf("gateway %q, valgt %q: fikk %v (%s)", x.gw, x.valgt, ip, kilde)
		}
	}
	if ip, _ := velgRuter(nil, "", stumPinger{}); ip != nil {
		t.Errorf("ingen svarer: fikk %v", ip)
	}
}

func TestGatewayHosStarlinkErIkkeHjemme(t *testing.T) {
	gw := net.ParseIP("100.64.0.1").To4()
	l := &Lokal{ruter: gw, ruterKilde: kildeStarlink, rp: []ruterProeve{{t: 120}, {t: 130}, {t: 140}}}
	if k, _ := l.aarsak(120, 140); k != "nett" {
		t.Errorf("bruddet ble lagt på %q", k)
	}
	if _, _, _, _, _, harR, _ := l.minuttTall(120); harR {
		t.Error("turen om satellitten ble ført som hjemmenettet")
	}
	antall := 0
	for _, x := range byggVei(gw, nil, true) {
		if x.Adr == starlinkPunkt {
			antall++
		}
	}
	if antall != 1 {
		t.Errorf("gatewayen står %d ganger på veien ut", antall)
	}
}

func TestStumRuterSomSvarerIgjen(t *testing.T) {
	ip := net.IPv4(192, 168, 1, 1).To4()
	l := &Lokal{ruter: ip, rsvar: ruterSvar{maate: maateStum, provd: time.Now()}}
	if d, svarte, maalt := l.maalRuter(svarPinger{}, ip, 1, true); !svarte || !maalt || d != 48*time.Millisecond {
		t.Fatalf("ruteren svarer igjen, men ble ikke målt: %v %v %v", d, svarte, maalt)
	}
	if s := l.status(); s.RuterMaate != "ping" {
		t.Fatalf("står fortsatt som %q", s.RuterMaate)
	}
}

func TestTomtLoggHuskesEtterOmstart(t *testing.T) {
	na := time.Now().Unix()
	g := &Logg{}
	g.husk(na - 100)
	g.fraStarlink([]UXHendelse{{S: na - 5000, Grunn: 14}, {S: na - 50, Grunn: 15}})
	if l := g.alle(); len(l) != 1 || l[0].T != na-50 {
		t.Fatalf("fikk %+v", l)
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
