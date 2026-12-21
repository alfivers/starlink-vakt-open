package main

import (
	"context"
	"net"
	"sync"
	"time"
)

// Adressene linja har ut mot internett, vist i oversikten på maskinen selv. De ligger bare i minnet: de skrives aldri til
// disk (bare en kontrollsum av IPv4, se mer.go), sendes aldri til oss, og vises ikke for andre på hjemmenettet.
type minIP struct {
	V4 string `json:"v4"`
	V6 string `json:"v6"`
	T  int64  `json:"t"` // når de ble sjekket
}

var (
	minIPLaas sync.Mutex
	minIPNaa  minIP
)

func settMinIP(v minIP) {
	minIPLaas.Lock()
	minIPNaa = v
	minIPLaas.Unlock()
}

// lesMinIP gir nil til de er sjekket første gang.
func lesMinIP() any {
	minIPLaas.Lock()
	defer minIPLaas.Unlock()
	if minIPNaa.T == 0 {
		return nil
	}
	return minIPNaa
}

// riktigSlag godtar bare en adresse av slaget vi spurte om.
func riktigSlag(ip string, v6 bool) string {
	p := net.ParseIP(ip)
	if p == nil || (p.To4() == nil) != v6 {
		return ""
	}
	return p.String()
}

// spoerMinIP spør Cloudflare hvilke adresser linja har, over IPv4 og IPv6 hver for seg.
func spoerMinIP(ctx context.Context) (v minIP) {
	en := func(url string, v6 bool) string {
		c, avbryt := context.WithTimeout(ctx, 10*time.Second)
		defer avbryt()
		b, err := hent(c, url, 4<<10)
		if err != nil {
			return ""
		}
		return riktigSlag(tolkTrace(b), v6)
	}
	v.V4 = en("https://1.1.1.1/cdn-cgi/trace", false)
	if harIPv6() {
		v.V6 = en("https://[2606:4700:4700::1111]/cdn-cgi/trace", true)
	}
	v.T = time.Now().Unix()
	return v
}

// skalSpoerreIP: en gang i timen, og på nytt når et brudd er over, for da kan adressen være byttet.
func skalSpoerreIP(na, sist int64, fant bool, bb []Brudd) bool {
	if !fant {
		return na-sist >= 120
	}
	if na-sist >= 3600 {
		return true
	}
	for _, b := range bb {
		if slutt := b.S + int64(b.D); slutt > sist && slutt <= na && na-sist >= 60 {
			return true
		}
	}
	return false
}
