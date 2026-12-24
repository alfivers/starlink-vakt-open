package main

// VPN (0.9.5): går trafikken ut gjennom en tunnel på maskinen, sier programmet «VPN» i stedet for «reservelinja».
// Ingenting sendes: det leses bare hvilket nettverkskort maskinen selv ville brukt ut, og hva det heter.

import (
	"net"
	"strings"
	"sync"
	"time"
)

// vpnOrd er navn tunnelkort vanligvis har. Navnet settes av VPN-programmet, så lista dekker de vanlige.
var vpnOrd = []string{"vpn", "wireguard", "tailscale", "zerotier", "nordlynx", "proton", "anyconnect", "globalprotect", "fortinet", "forticlient", "zscaler", "mullvad", "teleport", "pangp", "cloudflarewarp", "warp"}

// vpnStart er forstavelser tunnelkort får av systemet (wg0, tun0, tap0, utun3, ipsec0). «ppp» er ikke med: det er også
// mobilt bredbånd, altså en reservelinje.
var vpnStart = []string{"wg", "tun", "tap", "utun", "ipsec", "gpd"}

// vpnNavn sier om et nettverkskort ser ut som en tunnel, ut fra navnet.
func vpnNavn(navn string) bool {
	n := strings.ToLower(strings.TrimSpace(navn))
	if n == "" {
		return false
	}
	for _, o := range vpnOrd {
		if strings.Contains(n, o) {
			return true
		}
	}
	for _, s := range vpnStart {
		// Etter forstavelsen kommer et tall eller ingenting (tun0). WireGuard på Windows lager navn som «wgab12cd».
		if rest, ok := strings.CutPrefix(n, s); ok && (s == "wg" || rest == "" || rest[0] < 'a' || rest[0] > 'z') {
			return true
		}
	}
	return false
}

// utKort finner nettverkskortet maskinen selv ville brukt ut på nettet. Det åpnes en UDP-kobling uten at noe sendes,
// bare for å lese hvilken lokal adresse systemet velger.
func utKort() string {
	c, err := net.DialTimeout("udp4", "1.1.1.1:53", time.Second)
	if err != nil {
		return ""
	}
	la, _ := c.LocalAddr().(*net.UDPAddr)
	c.Close()
	if la == nil {
		return ""
	}
	kort, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, k := range kort {
		aa, err := k.Addrs()
		if err != nil {
			continue
		}
		for _, a := range aa {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(la.IP) {
				return k.Name
			}
		}
	}
	return ""
}

var vpnHusk struct {
	mu  sync.Mutex
	tid time.Time
	paa bool
}

// glemVpn glemmer det huskede svaret, når maskinen har byttet adresse.
func glemVpn() {
	vpnHusk.mu.Lock()
	vpnHusk.tid = time.Time{}
	vpnHusk.mu.Unlock()
}

// vpnNaa sier om trafikken går ut gjennom en tunnel akkurat nå. Svaret huskes i et halvt minutt.
func vpnNaa() bool {
	vpnHusk.mu.Lock()
	defer vpnHusk.mu.Unlock()
	if time.Since(vpnHusk.tid) < 30*time.Second {
		return vpnHusk.paa
	}
	vpnHusk.tid, vpnHusk.paa = time.Now(), vpnNavn(utKort())
	return vpnHusk.paa
}
