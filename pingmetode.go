package main

// Bytte av ping-metode mens programmet kjører (0.9.7). Noen nett og VPN-er slipper ikke gjennom vanlig ping (ICMP),
// men alt annet virker. Metoden ble før valgt én gang, ved oppstart. Tok brukeren maskinen med til et slikt nett,
// så det ut som et brudd som aldri tok slutt.
//
// Når pingene har uteblitt lenge nok til å bli et brudd, eller ingen har svart de første sekundene etter oppstart eller
// et nettbytte, prøves det derfor en kryptert tilkobling til 1.1.1.1. Den må fullføres med et gyldig sertifikat, så en
// ruter eller et program på maskinen som svarer i stedet, teller ikke. Går den tre ganger på rad uten at en eneste ping
// svarer, er det pingen som er sperret, ikke linja som er nede.

import (
	"context"
	"crypto/tls"
	"log"
	"net"
	"time"
)

const (
	sperretHver   = 5 * time.Second  // så ofte prøves den krypterte tilkoblingen mens et brudd pågår
	sperretGrense = 3                // så mange ganger på rad må den virke før metoden byttes
	icmpProevHver = 30 * time.Minute // så ofte sees det etter om vanlig ping virker igjen
)

// tlsSvarer er sann når 1.1.1.1 fullfører en kryptert tilkobling med et gyldig sertifikat.
func tlsSvarer(ctx context.Context) bool {
	c, avbryt := context.WithTimeout(ctx, 3*time.Second)
	defer avbryt()
	ip := pingMaal[0].String()
	k, err := (&tls.Dialer{Config: &tls.Config{ServerName: ip, MinVersion: tls.VersionTLS12}}).DialContext(c, "tcp4", net.JoinHostPort(ip, "443"))
	if err != nil {
		return false
	}
	k.Close()
	return true
}

// sjekkSperret bytter til TCP når det bare er vanlig ping som ikke slipper gjennom. Det falske bruddet forkastes.
func (m *Maaler) sjekkSperret(ctx context.Context, svarer func(context.Context) bool) {
	ok := svarer(ctx)
	m.mu.Lock()
	if !ok || m.bruddFra == 0 && !m.starter.Load() || m.metode != "icmp" { // linja er nede, eller pingene svarer igjen
		m.bareTLS = 0
		m.mu.Unlock()
		return
	}
	if m.bareTLS++; m.bareTLS < sperretGrense {
		m.mu.Unlock()
		return
	}
	m.bareTLS, m.rad, m.bruddFra = 0, 0, 0
	m.p, m.metode = tcpPinger{}, "tcp"
	m.mu.Unlock()
	m.byttet.Store(true)
	m.meldMetode("tcp")
}

// proevIcmp går tilbake til vanlig ping når den virker tre ganger på rad.
func (m *Maaler) proevIcmp() {
	p, metode := nyPinger()
	if metode != "icmp" {
		return
	}
	for i := uint16(0); i < 3; i++ {
		if _, err := p.ping(pingMaal[0], 0x7000+i, pingTimeout); err != nil {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	m.mu.Lock()
	m.p, m.metode = p, metode
	m.mu.Unlock()
	m.meldMetode(metode)
}

func (m *Maaler) meldMetode(metode string) {
	log.Println("Ping-metoden er byttet til", metode)
	if m.vedMetode != nil {
		m.vedMetode(metode)
	}
}

// doedtMaal: det første målet svarer nesten aldri, det andre nesten alltid, og begge er pinget nok til å si det.
func doedtMaal(tap, andre float32, buf []pingSvar) bool {
	var n [2]int
	for _, s := range buf {
		n[s.maal]++
	}
	return n[0] >= doedtMaalMin && n[1] >= doedtMaalMin && tap >= doedtMaalTap && andre <= friskMaalTap
}
