package main

import (
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Wi-Fi-råd gis bare når trafikken faktisk går trådløst. En maskin kan stå på kabel og samtidig være koblet
// til Wi-Fi; da er signalstyrken uten betydning. Er vi i tvil (VPN, virtuelle kort), regnes det som ukjent.

var kabel struct {
	sync.Mutex
	verdi  bool
	til    time.Time
	henter bool
}

// virtueltKort: navnet tyder på VPN eller virtuelt kort, som kan gå oppå et trådløst.
func virtueltKort(navn string) bool {
	n := strings.ToLower(navn)
	for _, x := range []string{"tap", "tun", "vpn", "wireguard", "wg", "utun", "vethernet", "virtual", "tailscale", "zerotier", "bridge", "br-"} {
		if strings.Contains(n, x) {
			return true
		}
	}
	return false
}

// gaarPaaKabel er sann bare når vi vet at trafikken mot internett går gjennom et kablet kort.
func gaarPaaKabel() bool {
	kabel.Lock()
	defer kabel.Unlock()
	if time.Now().Before(kabel.til) {
		return kabel.verdi
	}
	if kabel.henter { // en annen spør alt: det forrige svaret er godt nok
		return kabel.verdi
	}
	kabel.henter = true
	kabel.Unlock()
	v := false
	if k := utKortet(); k != nil {
		v = !virtueltKort(k.Name) && erKabelKort(k.Index, k.Name)
	}
	kabel.Lock()
	kabel.verdi, kabel.til, kabel.henter = v, time.Now().Add(30*time.Second), false
	return v
}

// kabelHusket gir det siste svaret uten å vente, til måleløkka. Er det for gammelt, hentes et nytt i bakgrunnen.
func kabelHusket() bool {
	kabel.Lock()
	defer kabel.Unlock()
	if !kabel.henter && time.Now().After(kabel.til) {
		go gaarPaaKabel()
	}
	return kabel.verdi
}

// utKortet er nettverkskortet trafikken mot internett går gjennom, eller nil.
func utKortet() *net.Interface {
	c, err := net.Dial("udp4", "1.1.1.1:53") // sender ingenting: bare spør maskinen hvilken vei trafikken går
	if err != nil {
		return nil
	}
	defer c.Close()
	egen := c.LocalAddr().(*net.UDPAddr).IP
	kort, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for i := range kort {
		adr, _ := kort[i].Addrs()
		for _, a := range adr {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(egen) {
				return &kort[i]
			}
		}
	}
	return nil
}

// tolkNetstat leser linja for selve kortet i «netstat -ibn» (Mac). Kort uten MAC-adresse har én kolonne mindre, så
// det telles bakfra: … inn-pakker, feil, inn-byte, ut-pakker, feil, ut-byte, kollisjoner.
func tolkNetstat(s, navn string) (inn, ut uint64, ok bool) {
	for _, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if n := len(f); n >= 10 && strings.TrimSuffix(f[0], "*") == navn && strings.HasPrefix(f[2], "<Link") {
			a, err1 := strconv.ParseUint(f[n-5], 10, 64)
			b, err2 := strconv.ParseUint(f[n-2], 10, 64)
			return a, b, err1 == nil && err2 == nil
		}
	}
	return 0, 0, false
}
