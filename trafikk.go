package main

import (
	"net"
	"strings"
	"sync"
	"time"
)

// Wi-Fi-råd gis bare når trafikken faktisk går trådløst. En maskin kan stå på kabel og samtidig være koblet
// til Wi-Fi; da er signalstyrken uten betydning. Er vi i tvil (VPN, virtuelle kort), regnes det som ukjent.

var kabel struct {
	sync.Mutex
	verdi bool
	til   time.Time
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
	kabel.verdi, kabel.til = false, time.Now().Add(30*time.Second)
	if k := utKortet(); k != nil {
		kabel.verdi = !virtueltKort(k.Name) && erKabelKort(k.Index, k.Name)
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
