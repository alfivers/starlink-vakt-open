package main

// Navnetjeneren (DNS): hvem som svarer på oppslagene, hvor raskt, og om skadevarefilteret er på.
//
// Programmet kan ikke lese innstillingene i ruteren, og ber aldri om passord. I stedet måles det
// utenfra, én gang i timen:
//  1. Et oppslag hos Google (o-o.myaddr.l.google.com) svarer med adressen til navnetjeneren som spurte.
//     Den adressen viser om det er Cloudflare, Google, Quad9 eller noen andre som gjør jobben.
//  2. Cloudflares eget testnavn (malware.testcategory.com) gir 0.0.0.0 når skadevarefilteret
//     (1.1.1.2) er i bruk, og en vanlig adresse ellers.
//  3. Tre vanlige navn slås opp hos navnetjeneren maskinen bruker og direkte hos 1.1.1.2, og tiden måles.
//
// Resultatet vises bare i oversikten. Ingenting av det sendes fra maskinen.

import (
	"context"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	dnsHvemNavn   = "o-o.myaddr.l.google.com"
	dnsFilterNavn = "malware.testcategory.com"
	cfFilter4     = "1.1.1.2"
	cfFilter6     = "2606:4700:4700::1112"
)

var dnsMaalNavn = []string{"vg.no", "nrk.no", "yr.no"}

// Adresseområdene navnetjenerne spør fra. Cloudflare: cloudflare.com/ips. Google: developers.google.com/speed/public-dns/faq.
var dnsNett = map[string][]string{
	"cloudflare": {"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22", "141.101.64.0/18", "108.162.192.0/18",
		"190.93.240.0/20", "188.114.96.0/20", "197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13", "104.24.0.0/14",
		"172.64.0.0/13", "131.0.72.0/22", "2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32", "2405:8100::/32",
		"2a06:98c0::/29", "2c0f:f248::/32"},
	"google": {"74.125.0.0/16", "172.217.0.0/16", "172.253.0.0/16", "173.194.0.0/16", "192.178.0.0/15", "34.64.0.0/10", "2404:6800::/32",
		"2607:f8b0::/32", "2a00:1450::/32", "2800:3f0::/32", "2c0f:fb50::/32", "2001:4860::/32"},
	"quad9": {"9.9.9.0/24", "149.112.112.0/24", "2620:fe::/48"},
}

// Adressene brukeren kan ha skrevet rett inn på maskinen eller i ruteren.
var dnsKjent = map[string]string{"1.1.1.2": "cloudflare", "1.0.0.2": "cloudflare", "1.1.1.1": "cloudflare", "1.0.0.1": "cloudflare",
	"1.1.1.3": "cloudflare", "1.0.0.3": "cloudflare", "8.8.8.8": "google", "8.8.4.4": "google", "9.9.9.9": "quad9", "149.112.112.112": "quad9"}

// DNSStatus vises i oversikten. Ingenting herfra sendes fra maskinen.
type DNSStatus struct {
	Tid    int64   `json:"tid"`
	Tjener string  `json:"tjener,omitempty"` // adressen maskinen spør (ofte ruteren)
	Ruter  bool    `json:"ruter,omitempty"`  // maskinen spør ruteren, som sender videre
	Hvem   string  `json:"hvem,omitempty"`   // cloudflare, google, quad9, annen. Tom = ukjent
	Filter bool    `json:"filter,omitempty"` // skadevarefilteret (1.1.1.2) er i bruk
	Ms     float32 `json:"ms,omitempty"`     // svartid hos navnetjeneren som brukes
	CfMs   float32 `json:"cf_ms,omitempty"`  // svartid direkte hos 1.1.1.2
	GoMs   float32 `json:"go_ms,omitempty"`  // svartid direkte hos Google (8.8.8.8), til sammenligning (0.9.5)
	V6     string  `json:"v6,omitempty"`     // «virker», «svarer ikke» eller tom (maskinen har ikke IPv6)
}

type dnsTall struct {
	mu sync.Mutex
	s  *DNSStatus
}

var dnsSist dnsTall

func (d *dnsTall) status() *DNSStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.s == nil {
		return nil
	}
	k := *d.s
	return &k
}

// dnsEier sier hvem en adresse tilhører.
func dnsEier(ip net.IP) string {
	if ip == nil {
		return ""
	}
	if h := dnsKjent[ip.String()]; h != "" {
		return h
	}
	for hvem, liste := range dnsNett {
		for _, c := range liste {
			if _, n, err := net.ParseCIDR(c); err == nil && n.Contains(ip) {
				return hvem
			}
		}
	}
	return "annen"
}

// dnsHvem tolker svaret fra Google: første tekst som er en adresse, er navnetjeneren som spurte.
func dnsHvem(txt []string) string {
	for _, t := range txt {
		if ip := net.ParseIP(strings.TrimSpace(t)); ip != nil {
			return dnsEier(ip)
		}
	}
	return ""
}

// dnsFiltrert sier om svaret på testnavnet er sperret (0.0.0.0 eller ::).
func dnsFiltrert(adr []string) bool {
	for _, a := range adr {
		if ip := net.ParseIP(a); ip != nil && ip.IsUnspecified() {
			return true
		}
	}
	return false
}

// dnsMot gir en oppslager som bare spør én fast adresse.
func dnsMot(adr string) *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, nett, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, nett, net.JoinHostPort(adr, "53"))
	}}
}

// dnsTid slår opp navnene og gir medianen i millisekunder (0 hvis ingen svarte).
func dnsTid(ctx context.Context, r *net.Resolver) float32 {
	var ms []float64
	for _, navn := range dnsMaalNavn {
		c, stopp := context.WithTimeout(ctx, 3*time.Second)
		t0 := time.Now()
		_, err := r.LookupHost(c, navn)
		stopp()
		if err == nil {
			ms = append(ms, time.Since(t0).Seconds()*1000)
		}
	}
	if len(ms) == 0 {
		return 0
	}
	sort.Float64s(ms)
	return float32(int(ms[len(ms)/2]*10+0.5)) / 10
}

// sjekkDNS gjør hele kontrollen. Tar noen sekunder og sender et titalls små oppslag.
func sjekkDNS(ctx context.Context, harV6 bool) *DNSStatus {
	s := &DNSStatus{Tid: time.Now().Unix()}
	var mu sync.Mutex
	// Oppslageren under spør navnetjeneren maskinen er satt opp med, uten mellomlageret i systemet.
	// Adressen den ringer til, er navnetjeneren: slik får vi vite hvem maskinen spør.
	egen := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, nett, adr string) (net.Conn, error) {
		if vert, _, err := net.SplitHostPort(adr); err == nil {
			mu.Lock()
			if s.Tjener == "" {
				s.Tjener = vert
			}
			mu.Unlock()
		}
		return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, nett, adr)
	}}
	c, stopp := context.WithTimeout(ctx, 4*time.Second)
	txt, _ := egen.LookupTXT(c, dnsHvemNavn)
	stopp()
	s.Hvem = dnsHvem(txt)
	c, stopp = context.WithTimeout(ctx, 4*time.Second)
	adr, _ := egen.LookupHost(c, dnsFilterNavn)
	stopp()
	s.Filter = dnsFiltrert(adr)
	s.Ms = dnsTid(ctx, egen)
	s.CfMs = dnsTid(ctx, dnsMot(cfFilter4))
	s.GoMs = dnsTid(ctx, dnsMot("8.8.8.8"))
	mu.Lock()
	tjener := s.Tjener
	mu.Unlock()
	if ip := net.ParseIP(tjener); ip != nil {
		s.Ruter = ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLoopback()
		if h := dnsKjent[ip.String()]; h != "" && s.Hvem == "" {
			s.Hvem = h
		}
	}
	if s.Hvem == "" && s.Ms == 0 {
		return nil // ingen svar i det hele tatt: nettet er nede, prøv igjen senere
	}
	if harV6 {
		s.V6 = "svarer ikke"
		c, stopp := context.WithTimeout(ctx, 3*time.Second)
		if _, err := dnsMot(cfFilter6).LookupHost(c, dnsMaalNavn[0]); err == nil {
			s.V6 = "virker"
		}
		stopp()
	}
	return s
}

var dnsSjekkes sync.Mutex

// dnsSjekkNaa er knappen «Sjekk nå»: tester navnetjeneren med en gang. Høyst én om gangen, og høyst hvert 10. sekund.
func dnsSjekkNaa(ctx context.Context) bool {
	if !dnsSjekkes.TryLock() {
		return false
	}
	defer dnsSjekkes.Unlock()
	if s := dnsSist.status(); s != nil && time.Now().Unix()-s.Tid < 10 {
		return true
	}
	ekstra.mu.Lock()
	harV6 := ekstra.ipv6 == "virker"
	ekstra.mu.Unlock()
	s := sjekkDNS(ctx, harV6)
	if s == nil {
		return false
	}
	dnsSist.mu.Lock()
	dnsSist.s = s
	dnsSist.mu.Unlock()
	return true
}

// dnsLokke sjekker navnetjeneren ett minutt etter start og så én gang i timen. Oppslagene går 420 ms
// etter hele sekundet, aldri samtidig med pingene.
func dnsLokke(ctx context.Context, klar func() bool) {
	minutt := 0
	for {
		if !ventTilFase(ctx, 40*time.Second+420*time.Millisecond, time.Minute) {
			return
		}
		minutt++
		if minutt%60 != 1 && dnsSist.status() != nil {
			continue
		}
		if !klar() || maalPause.Load() || !harNett() {
			continue
		}
		ekstra.mu.Lock()
		harV6 := ekstra.ipv6 == "virker"
		ekstra.mu.Unlock()
		if s := sjekkDNS(ctx, harV6); s != nil {
			dnsSist.mu.Lock()
			dnsSist.s = s
			dnsSist.mu.Unlock()
		}
	}
}
