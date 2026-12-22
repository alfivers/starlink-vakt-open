//go:build !windows

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// lesWifi leser signalstyrken fra Linux (/proc/net/wireless). Gir nil på kabel og på andre systemer.
func lesWifi() *Wifi {
	if runtime.GOOS == "darwin" {
		return lesWifiMac(wifiLesHver(int(wifiHver.Load()), true))
	}
	w := lesWifiProc()
	if n := lesWifiNmcli(); n != nil {
		return n
	}
	return w
}

// lesWifiNmcli spør NetworkManager om nettet maskinen er koblet til: signal, bånd og fart. Nyere Linux-utgaver
// (blant annet Fedora, og alle med Wi-Fi 7-kort) har ikke lenger /proc/net/wireless, og da ble Wi-Fi lest som kabel (0.9.2).
// Det søkes ikke etter nett, og navnet på nettet leses ikke. Svaret brukes i et halvt minutt.
var (
	nmcliMu   sync.Mutex
	nmcliTid  time.Time
	nmcliSist *Wifi
	nmcliUten bool // maskinen har ikke nmcli: ikke prøv igjen
)

func lesWifiNmcli() *Wifi {
	nmcliMu.Lock()
	defer nmcliMu.Unlock()
	if nmcliUten {
		return nil
	}
	if !nmcliTid.IsZero() && time.Since(nmcliTid) < 30*time.Second {
		return nmcliSist
	}
	nmcliTid, nmcliSist = time.Now(), nil
	if kort, _ := filepath.Glob("/sys/class/net/*/wireless"); len(kort) == 0 {
		return nil // ikke noe trådløst kort
	}
	if _, err := exec.LookPath("nmcli"); err != nil {
		nmcliUten = true
		return nil
	}
	if ut, err := kjorKort("nmcli", "-t", "-f", "IN-USE,SIGNAL,FREQ,RATE", "dev", "wifi", "list", "--rescan", "no"); err == nil {
		nmcliSist = tolkNmcliWifi(ut)
	}
	return nmcliSist
}

// tolkNmcliWifi leser linja som er merket med stjerne, for eksempel «*:72:5180 MHz:540 Mbit/s».
func tolkNmcliWifi(tekst string) *Wifi {
	for _, linje := range strings.Split(tekst, "\n") {
		f := strings.Split(strings.TrimSpace(linje), ":")
		if len(f) < 4 || f[0] != "*" {
			continue
		}
		tall := func(s string) int {
			n, _ := strconv.Atoi(strings.Fields(s + " 0")[0])
			return n
		}
		signal, frekv := tall(f[1]), tall(f[2])
		if signal <= 0 || signal > 100 {
			continue
		}
		w := &Wifi{Signal: signal, Fart: tall(f[3])}
		switch {
		case frekv >= 2400 && frekv < 2500:
			w.Baand = "2,4 GHz"
		case frekv >= 4900 && frekv < 5925:
			w.Baand = "5 GHz"
		case frekv >= 5925 && frekv < 7200:
			w.Baand = "6 GHz"
		}
		return w
	}
	return nil
}

func lesWifiProc() *Wifi {
	b, err := os.ReadFile("/proc/net/wireless")
	if err != nil || len(b) > 1<<16 {
		return nil
	}
	for _, linje := range strings.Split(string(b), "\n") {
		f := strings.Fields(linje)
		if len(f) < 4 || !strings.HasSuffix(f[0], ":") {
			continue
		}
		kval, err := strconv.ParseFloat(strings.TrimSuffix(f[2], "."), 64)
		if err != nil || kval <= 0 {
			continue
		}
		p := int(kval * 100 / 70) // Linux oppgir kvalitet som et tall opp til 70
		if p > 100 {
			p = 100
		}
		return &Wifi{Signal: p}
	}
	return nil
}

var (
	macWifiMu   sync.Mutex
	macWifiTid  time.Time
	macWifiSist *Wifi
)

// lesWifiNaa er for når brukeren selv ber om en måling og venter på svaret.
func lesWifiNaa() *Wifi {
	if runtime.GOOS == "darwin" {
		return lesWifiMac(time.Minute)
	}
	return lesWifi()
}

// glemWifi gjør at neste lesing spør på nytt, for maskinen er kommet på et annet nett.
func glemWifi() {
	macWifiMu.Lock()
	macWifiTid = time.Time{}
	macWifiMu.Unlock()
}

// lesWifiMac spør macOS om WiFi-kortet når forrige svar er eldre enn «alder». Verktøyet i macOS søker etter alle nett
// rundt maskinen hver gang, og det merkes på en eldre Mac.
func lesWifiMac(alder time.Duration) *Wifi {
	macWifiMu.Lock()
	defer macWifiMu.Unlock()
	if !macWifiTid.IsZero() && time.Since(macWifiTid) < alder {
		return macWifiSist
	}
	macWifiTid = time.Now()
	ctx, avbryt := context.WithTimeout(context.Background(), 20*time.Second)
	defer avbryt()
	// JSON-utgaven har faste nøkler. Tekstutgaven blir oversatt til språket på Mac-en.
	ut, err := exec.CommandContext(ctx, "/usr/sbin/system_profiler", "SPAirPortDataType", "-json").Output()
	if err == nil && len(ut) <= 4<<20 {
		if w, ok := tolkWifiMacJSON(ut); ok {
			macWifiSist = w
			return w
		}
	}
	ut, err = exec.CommandContext(ctx, "/usr/sbin/system_profiler", "SPAirPortDataType").Output()
	if err == nil && len(ut) <= 4<<20 {
		if w := tolkWifiMac(string(ut)); w != nil {
			macWifiSist = w
			return w
		}
	}
	macWifiSist = &Wifi{Ukjent: true} // fant ikke ut av det: ikke påstå at det er kabel
	return macWifiSist
}

// arpTekst leser maskinens ARP-tabell.
func arpTekst() string {
	if runtime.GOOS == "linux" {
		b, _ := os.ReadFile("/proc/net/arp")
		return string(b)
	}
	b, _ := kjorKort("/usr/sbin/arp", "-an")
	return b
}

// wifiNett gir «kanal:signal» per nett. Bare Linux med nmcli har en slik liste vi kan lese.
func wifiNett() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	b, _ := kjorKort("nmcli", "-t", "-f", "CHAN,SIGNAL", "dev", "wifi", "list")
	return b
}

func kjorKort(navn string, arg ...string) (string, error) {
	ctx, avbryt := context.WithTimeout(context.Background(), 8*time.Second)
	defer avbryt()
	b, err := exec.CommandContext(ctx, navn, arg...).Output()
	return string(b), err
}
