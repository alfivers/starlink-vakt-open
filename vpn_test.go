package main

import "testing"

func TestVpnNavn(t *testing.T) {
	for navn, vil := range map[string]bool{
		"wgab12cd34ef": true, "wg0": true, "tun0": true, "utun3": true, "tap0": true, "ProtonVPN": true, "Tailscale": true,
		"NordLynx": true, "Cisco AnyConnect": true, "ipsec0": true,
		"WiFi": false, "Wi-Fi": false, "Ethernet": false, "eth0": false, "wlan0": false, "en0": false, "wlp2s0": false,
		"ppp0": false, "vEthernet (Default Switch)": false, "Mobilnett": false, "": false, "tunfisk": false,
	} {
		if fikk := vpnNavn(navn); fikk != vil {
			t.Errorf("%q: fikk %v, ville ha %v", navn, fikk, vil)
		}
	}
}
