//go:build !windows

package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Sporing ledd for ledd finnes bare på Windows. Ellers ser programmet på ruteren og de vanlige adressene.
func sporLedd(nr int) (net.IP, bool) { return nil, true }

// lesWifi leser signalstyrken fra Linux (/proc/net/wireless). Gir nil på kabel og på andre systemer.
func lesWifi() *Wifi {
	if runtime.GOOS == "darwin" {
		return lesWifiMac()
	}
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

// lesWifiMac spør macOS om WiFi-kortet, høyst hvert tredje minutt (kommandoen bruker et par sekunder).
func lesWifiMac() *Wifi {
	macWifiMu.Lock()
	defer macWifiMu.Unlock()
	if !macWifiTid.IsZero() && time.Since(macWifiTid) < 3*time.Minute {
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
