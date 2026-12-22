package main

import (
	"runtime"
	"sync/atomic"
	"time"
)

// Hvor ofte antennen og Wi-Fi leses (0.9.1). Brukeren velger selv, men ikke så sjelden at statistikken får hull:
// høyst 30 sekunder for antennen og et kvarter for Wi-Fi. 0 = det programmet velger.
var (
	antHverValg  = map[int]bool{0: true, 10: true, 20: true, 30: true}
	wifiHverValg = map[int]bool{0: true, 1: true, 5: true, 15: true}
	antHver      atomic.Int64 // sekunder
	wifiHver     atomic.Int64 // minutter
	wifiEndret   atomic.Bool  // maskinen er på et annet nett: les Wi-Fi med en gang
)

// settIntervall tar i bruk valgene. Ukjente verdier i en gammel eller endret fil gir standarden.
func (c *Config) settIntervall() {
	if !antHverValg[c.AntHver] {
		c.AntHver = 0
	}
	if !wifiHverValg[c.WifiHver] {
		c.WifiHver = 0
	}
	antHver.Store(int64(c.AntHver))
	wifiHver.Store(int64(c.WifiHver))
}

// dishHver er sekunder mellom hver lesing av antennen når alt er i orden. Pinges det sjeldnere enn standarden, følger
// antennen med, som før.
func dishHver(valgt, ping int) int {
	if valgt > 0 {
		return valgt
	}
	return max(ping, 10)
}

// wifiLesHver er tiden mellom hver lesing av Wi-Fi. macOS bruker et tungt verktøy, så der er grensen strengere.
func wifiLesHver(valgt int, mac bool) time.Duration {
	switch {
	case valgt == 0 && mac:
		return 15 * time.Minute
	case valgt == 0:
		return 30 * time.Second
	case mac:
		return max(3*time.Minute, time.Duration(valgt)*time.Minute)
	}
	return time.Duration(valgt) * time.Minute
}

var egetStart = time.Now()

// egetForbruk er hva programmet selv bruker på maskinen siden det startet: prosent av én prosessorkjerne og MB minne.
func egetForbruk() map[string]any {
	sek := time.Since(egetStart).Seconds()
	cpu := egenCPU().Seconds()
	if sek < 60 || cpu <= 0 {
		return nil
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return map[string]any{"cpu": float64(int(cpu/sek*1000+0.5)) / 10, "mb": int((m.Sys - m.HeapReleased) >> 20)}
}
