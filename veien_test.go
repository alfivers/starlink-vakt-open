package main

import (
	"net"
	"testing"
)

// Starlink bruker selv private adresser lenger ute. De skal ikke telle som rutere hjemme (falsk «Dobbel ruting»).
func TestStarlinksEgneAdresserErIkkeHjemme(t *testing.T) {
	spor := []net.IP{net.ParseIP("192.168.0.1"), net.ParseIP("172.16.252.30"), net.ParseIP("172.16.251.4")}
	for _, l := range byggVei(net.ParseIP("192.168.0.1").To4(), spor, false) {
		if l.Adr != "192.168.0.1" {
			t.Errorf("uventet ledd: %s", l.Adr)
		}
	}
	// En egen ruter nummer to med vanlig adresse skal fortsatt vises.
	spor = []net.IP{net.ParseIP("192.168.0.1"), net.ParseIP("172.16.0.1")}
	if n := len(byggVei(net.ParseIP("192.168.0.1").To4(), spor, false)); n != 2 {
		t.Errorf("ventet 2 ledd, fikk %d", n)
	}
}

func TestBareKjenteNettstederApnes(t *testing.T) {
	for adr, vil := range map[string]bool{
		"https://starlink.iversenonline.no/dns.html#bypass": true,
		"https://github.com/alfivers/starlink-vakt-open":    true,
		"https://www.facebook.com/":                         true,
		"https://www.facebook.com/noen":                     false,
		"https://www.facebook.com/?u=https://eksempel.no":   false,
		"http://starlink.iversenonline.no/":                 false,
		"https://eksempel.no/":                              false,
		"https://github.com@eksempel.no/":                   false,
		"file:///C:/Windows/System32/calc.exe":              false,
	} {
		if _, ok := trygtNettsted(adr); ok != vil {
			t.Errorf("%s: %v", adr, ok)
		}
	}
}
