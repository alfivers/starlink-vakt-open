package main

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

// Adressene linja har ut mot internett, vist i oversikten på maskinen selv. De ligger bare i minnet: de skrives aldri til
// disk (bare en kontrollsum av IPv4, se mer.go), sendes aldri til oss, og vises ikke for andre på hjemmenettet.
type minIP struct {
	V4 string `json:"v4"`
	V6 string `json:"v6"`
	T  int64  `json:"t"`            // når de ble sjekket
	N4 string `json:"n4,omitempty"` // navnet adressen har i DNS (omvendt oppslag), 0.9.0
	N6 string `json:"n6,omitempty"`
	// Venter er sant når maskinen er kommet på et annet nett og den nye adressen ikke er hentet ennå (0.9.1).
	Venter bool `json:"venter,omitempty"`
}

// nettVakt merker at maskinen har byttet nett: hjem fra jobb, over på mobildeling, VPN av eller på, eller våknet fra
// dvale et annet sted. Da gjelder ikke den gamle adressen lenger. Alt leses på maskinen, og ingenting sendes.
type nettVakt struct {
	merke string
	sist  int64
}

// steg gir sant når adressen må hentes på nytt. merke er tomt når maskinen er uten nett.
func (v *nettVakt) steg(merke string, na int64) bool {
	ny := v.sist > 0 && (merke != v.merke || na-v.sist > dvaleGrense+5)
	v.merke, v.sist = merke, na
	return ny
}

// nettMerke er maskinens egen adresse på nettet den bruker mot internett. Ruteren spørres det ikke om her: på Mac
// måtte et eget program startes hver gang. Å åpne en UDP-forbindelse sender ingenting: det spør bare operativsystemet
// hvilken vei det ville valgt.
func nettMerke() string {
	c, err := net.Dial("udp4", "1.1.1.1:53")
	if err != nil {
		return ""
	}
	defer c.Close()
	u, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok {
		return ""
	}
	return u.IP.String()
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
	v.N4, v.N6 = ipNavn(ctx, v.V4), ipNavn(ctx, v.V6)
	v.T = time.Now().Unix()
	return v
}

// ipNavn slår opp navnet på adressen i den vanlige navnetjeneren. Adressen sendes ikke noe annet sted.
func ipNavn(ctx context.Context, ip string) string {
	if ip == "" {
		return ""
	}
	c, avbryt := context.WithTimeout(ctx, 5*time.Second)
	defer avbryt()
	navn, _ := net.DefaultResolver.LookupAddr(c, ip)
	for _, n := range navn {
		if n = ryddNavn(n); n != "" {
			return n
		}
	}
	return ""
}

// ryddNavn godtar bare vanlige vertsnavn. Den som eier adressen, bestemmer selv hva som står i DNS.
func ryddNavn(n string) string {
	n = strings.TrimSuffix(strings.ToLower(n), ".")
	if len(n) > 253 || !strings.Contains(n, ".") {
		return ""
	}
	for _, c := range n {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '.' && c != '-' && c != '_' {
			return ""
		}
	}
	return n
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

// leverandor gir bare navnet på leverandøren, aldri adressen, og bare til oversikten på maskinen selv. Den er tom når
// vi ikke vet, og på VPN: da hører adressen til VPN-tjenesten.
func leverandor() string {
	v, ok := lesMinIP().(minIP)
	if !ok || vpnNaa() {
		return ""
	}
	return leverandorFra(v.N4, v.N6)
}
