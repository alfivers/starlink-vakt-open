package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"math"
	"net"
	"sort"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Tilleggsmålinger som forklarer «tregt nett» når pingen er fin: navneoppslag (DNS), kryptert tilkobling, IPv6 og
// om maskinen i det hele tatt har nett. Alt måles sjelden og skånsomt, og ingenting av dette sendes fra maskinen.

// harNett sier om maskinen har et nettverkskort som er oppe og har en vanlig IPv4-adresse. Er svaret nei (flymodus,
// kabel ute, Wi-Fi av), er det maskinen som er frakoblet, ikke linja som er nede. Svaret huskes i fem sekunder.
//
// Et kort er ikke nok (0.9.0): virtuelle kort (Hyper-V, Docker, VirtualBox) er oppe også når Wi-Fi er av. Derfor må
// maskinen også ha en vei ut mot internett.
var (
	nettSjekket atomic.Int64
	nettOppe    atomic.Bool
	nettAdr     atomic.Value // adressen maskinen selv bruker ut (string). Skrives aldri og sendes aldri
)

// nettPaaNytt gjør at neste harNett ser etter på nytt. Brukes når en ping uteblir, så Wi-Fi av ikke rekker å bli et brudd.
func nettPaaNytt() { nettSjekket.Store(0) }

// egenAdr er adressen maskinen bruker ut mot internett. Den bytter når maskinen går over på et annet nett eller en VPN.
func egenAdr() string {
	s, _ := nettAdr.Load().(string)
	return s
}

// veiUt spør operativsystemet hvilken vei trafikken til internett ville gått. Det sendes ingenting: en UDP-kobling er
// bare et oppslag i rutetabellen.
func veiUt() (adr string, finnes bool) {
	c, err := net.Dial("udp4", "1.1.1.1:53")
	if err != nil {
		return "", !ingenVei(err)
	}
	defer c.Close()
	if u, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return u.IP.String(), true
	}
	return "", true
}

// ingenVei er sann bare når systemet selv sier at det ikke finnes noen vei ut. Ved andre feil vet vi ikke, og måler som før.
func ingenVei(err error) bool {
	var nr syscall.Errno
	if !errors.As(err, &nr) {
		return false
	}
	switch nr {
	case syscall.ENETUNREACH, syscall.EHOSTUNREACH, syscall.ENETDOWN, syscall.EADDRNOTAVAIL,
		10049, 10050, 10051, 10065: // de samme fire i Windows (WSAEADDRNOTAVAIL, WSAENETDOWN, WSAENETUNREACH, WSAEHOSTUNREACH)
		return true
	}
	return false
}

func harNett() bool {
	na := max(levNaa(), 1) // følger ikke klokka: ellers sto svaret fast når den ble stilt tilbake
	if sist := nettSjekket.Load(); sist != 0 && na-sist < int64(5*time.Second) {
		return nettOppe.Load()
	}
	nettSjekket.Store(na)
	oppe := finnesNett()
	if oppe {
		var adr string
		if adr, oppe = veiUt(); adr != "" {
			nettAdr.Store(adr)
		}
	}
	nettOppe.Store(oppe)
	return oppe
}

func finnesNett() bool {
	kort, err := net.Interfaces()
	if err != nil {
		return true // kan ikke vite: mål som før
	}
	for _, k := range kort {
		if k.Flags&net.FlagUp == 0 || k.Flags&net.FlagLoopback != 0 {
			continue
		}
		adr, _ := k.Addrs()
		for _, a := range adr {
			if n, ok := a.(*net.IPNet); ok {
				if v4 := n.IP.To4(); v4 != nil && !v4.IsLoopback() && !v4.IsLinkLocalUnicast() {
					return true
				}
			}
		}
	}
	return false
}

// harIPv6 sier om maskinen har en offentlig IPv6-adresse.
func harIPv6() bool {
	kort, _ := net.Interfaces()
	for _, k := range kort {
		if k.Flags&net.FlagUp == 0 || k.Flags&net.FlagLoopback != 0 {
			continue
		}
		adr, _ := k.Addrs()
		for _, a := range adr {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() == nil && n.IP.IsGlobalUnicast() && !n.IP.IsPrivate() {
				return true
			}
		}
	}
	return false
}

type ekstraTall struct {
	mu      sync.Mutex
	dns     []float64 // navneoppslag dette minuttet, ms
	tls     float64   // siste krypterte tilkobling, ms (0 = ikke målt dette minuttet)
	sistDNS float32
	sistTLS float32
	ipv6    string // «virker», «har adresse, men får ikke kontakt» eller «nei»
	begge   bool   // IPv4 og IPv6 er sammenlignet dette minuttet
	v4, v6  float32
	webNede bool // linja svarer, men nettsider åpner ikke (0.9.5)
}

var ekstra ekstraTall

// minutt gir tallene for minuttet som er ferdig, og nullstiller.
func (e *ekstraTall) minutt() (dns, tlsMs float32) {
	e.mu.Lock()
	defer e.mu.Unlock()
	dns, tlsMs = float32(median(e.dns)), float32(e.tls)
	e.dns, e.tls = e.dns[:0], 0
	return
}

func (e *ekstraTall) minuttVeier() (prov bool, v4, v6 float32) {
	e.mu.Lock()
	defer e.mu.Unlock()
	prov, v4, v6 = e.begge, e.v4, e.v6
	e.begge, e.v4, e.v6 = false, 0, 0
	return
}

// kobleTid måler tiden det tar å åpne en forbindelse. 0 = ikke noe svar.
func kobleTid(ctx context.Context, slag, adr string) float32 {
	t0 := time.Now()
	k, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, slag, adr)
	if err != nil {
		return 0
	}
	k.Close()
	return float32(math.Max(time.Since(t0).Seconds()*1000, 0.1))
}

func (e *ekstraTall) status() map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return map[string]any{"dns_ms": e.sistDNS, "tls_ms": e.sistTLS, "ipv6": e.ipv6, "web_nede": e.webNede}
}

// ekstraLokke måler navneoppslag to ganger i minuttet, kryptert tilkobling til vg.no hvert femte minutt, og
// sammenligner IPv4 med IPv6 én gang i minuttet når maskinen har begge. Målingene går 170 ms etter hele sekundet, aldri samtidig med pingene. Ingenting måles før brukeren
// har godtatt vilkårene, når målingene står på pause eller når maskinen er uten nett.
func ekstraLokke(ctx context.Context, klar func() bool) {
	opp := &net.Resolver{PreferGo: true} // spør navnetjeneren direkte, uten mellomlageret i systemet
	var runde, webFeil int
	for {
		if !ventTilFase(ctx, 20*time.Second+170*time.Millisecond, 30*time.Second) {
			return
		}
		if !klar() || maalPause.Load() || !harNett() {
			continue
		}
		runde++
		c, stopp := context.WithTimeout(ctx, 3*time.Second)
		t0 := time.Now()
		_, err := opp.LookupHost(c, vgVert)
		stopp()
		if err == nil {
			ms := time.Since(t0).Seconds() * 1000
			ekstra.mu.Lock()
			ekstra.dns = append(ekstra.dns, ms)
			ekstra.sistDNS = float32(ms)
			ekstra.mu.Unlock()
		}
		if runde%10 == 1 || webFeil > 0 { // hvert femte minutt, og et halvt minutt etter et forsøk som feilet
			d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 4 * time.Second}, Config: &tls.Config{MinVersion: tls.VersionTLS12}}
			c, stopp := context.WithTimeout(ctx, 6*time.Second)
			t0 := time.Now()
			k, err := d.DialContext(c, "tcp4", net.JoinHostPort(vgVert, "443"))
			stopp()
			if err == nil {
				ms := time.Since(t0).Seconds() * 1000
				k.Close()
				ekstra.mu.Lock()
				ekstra.tls, ekstra.sistTLS = ms, float32(ms)
				ekstra.mu.Unlock()
			}
			webFeil = webSjekk(ctx, err == nil, webFeil)
		}
		if runde%2 == 1 { // én gang i minuttet: samme tjeneste over begge, og de bytter på å gå først
			v6, prov := "nei", harIPv6()
			var a, b float32
			if prov {
				if runde%4 == 1 {
					a = kobleTid(ctx, "tcp4", "1.1.1.1:443")
				}
				b = kobleTid(ctx, "tcp6", "[2606:4700:4700::1111]:443")
				if runde%4 != 1 {
					a = kobleTid(ctx, "tcp4", "1.1.1.1:443")
				}
				if v6 = "virker"; b == 0 {
					v6 = "har adresse, men får ikke kontakt"
				}
			}
			ekstra.mu.Lock()
			ekstra.ipv6, ekstra.begge, ekstra.v4, ekstra.v6 = v6, prov, a, b
			ekstra.mu.Unlock()
		}
	}
}

// webSjekk (0.9.5) fanger «linja svarer, men nettsider åpner ikke». Feiler den krypterte tilkoblingen to ganger på
// rad mens en vanlig tilkobling ut virker, føres det i loggen én gang, og igjen når det virker.
func webSjekk(ctx context.Context, ok bool, feil int) int {
	if ok {
		ekstra.mu.Lock()
		nede := ekstra.webNede
		ekstra.webNede = false
		ekstra.mu.Unlock()
		if nede { // bare når det er sagt at de ikke åpnet
			hendelser.legg(Hendelse{T: time.Now().Unix(), Gruppe: "nett", Tittel: "Nettsider åpner igjen"})
		}
		return 0
	}
	if feil == 1 && kobleTid(ctx, "tcp4", "1.1.1.1:443") > 0 {
		hendelser.legg(Hendelse{T: time.Now().Unix(), Gruppe: "nett", Tittel: "Linja svarer, men nettsider åpner ikke", Alvor: true,
			Tekst: "Programmet fikk ikke åpnet en kryptert tilkobling til " + vgVert + " to ganger på rad, mens linja ellers svarer.",
			Raad:  "Da ligger feilen sjelden i antennen. Se etter VPN, brannmur, foreldrekontroll eller annet filter, og prøv en annen navnetjener."})
		ekstra.mu.Lock()
		ekstra.webNede = true
		ekstra.mu.Unlock()
	}
	return min(feil+1, 3)
}

// Femtensekundersmønsteret: Starlink bytter satellitt på faste tidspunkter hvert 15. sekund. Da får pingen ofte en
// liten topp. Her samles svartidene etter hvor i de 15 sekundene pingen ble sendt, for den siste timen.
type monster struct {
	mu   sync.Mutex
	fra  int64
	sum  [15]float64
	n    [15]int
	tapt [15]int
}

var monster15 monster

func (m *monster) legg(t time.Time, ms float32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if na := t.Unix(); na-m.fra > 3600 {
		m.fra, m.sum, m.n, m.tapt = na, [15]float64{}, [15]int{}, [15]int{} // ny time (låsen røres ikke)
	}
	i := int(t.Unix() % 15)
	if ms > 0 {
		m.sum[i] += float64(ms)
		m.n[i]++
	} else {
		m.tapt[i]++
	}
}

// tekst sier om pingen topper i takt med satellittbyttene. Krever målinger i minst ti av de femten sekundene,
// og det får en bare når det pinges hvert 2. sekund (eller når linja er urolig og programmet selv pinger tettere).
func (m *monster) tekst() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var snitt []float64
	topp, toppSek := 0.0, 0
	for i := 0; i < 15; i++ {
		if m.n[i] < 10 {
			continue
		}
		s := m.sum[i] / float64(m.n[i])
		snitt = append(snitt, s)
		if s > topp {
			topp, toppSek = s, i
		}
	}
	if len(snitt) < 10 {
		return ""
	}
	sort.Float64s(snitt)
	vanlig := snitt[len(snitt)/2]
	if vanlig <= 0 {
		return ""
	}
	if topp > vanlig*1.3 && topp-vanlig > 8 && toppSek >= 11 && toppSek <= 13 { // omleggingen skjer på sekund 12 av 15
		return fmt.Sprintf("Pingen topper hvert 15. sekund (%.0f ms mot vanlig %.0f ms, sekund %d av 15). Det er trolig Starlinks omlegging av satellittene, og normalt.", topp, vanlig, toppSek)
	}
	if topp > vanlig*1.3 && topp-vanlig > 8 {
		return fmt.Sprintf("Pingen topper i sekund %d av 15 (%.0f ms mot vanlig %.0f ms), men ikke når Starlink legger om satellittene.", toppSek, topp, vanlig)
	}
	return fmt.Sprintf("Ingen tydelig topp ved satellittbyttene hvert 15. sekund (jevnt rundt %.0f ms).", vanlig)
}
