package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---- Kontrollsum av programfila, så brukeren kan sammenligne med den som er publisert ----

var (
	egenSumEn sync.Once
	egenSumV  string
)

func egenSum() string {
	egenSumEn.Do(func() {
		sti, err := os.Executable()
		if err != nil {
			return
		}
		f, err := os.Open(sti)
		if err != nil {
			return
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err == nil {
			egenSumV = hex.EncodeToString(h.Sum(nil))
		}
	})
	return egenSumV
}

// ---- Siste sending, slik den gikk ut ----

var (
	sendtMu    sync.Mutex
	sendtTekst string
	sendtTid   int64
)

// huskSending tar vare på siste sending i minnet, med nøkkelen skjult, så brukeren kan se nøyaktig hva som ble sendt.
func huskSending(r rapport) {
	r.Nokkel = "(skjult: hemmelig nøkkel som bare beviser at sendingen kommer fra denne enheten)"
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return
	}
	sendtMu.Lock()
	sendtTekst, sendtTid = string(b), time.Now().Unix()
	sendtMu.Unlock()
}

func (a *App) apiSendt(w http.ResponseWriter, r *http.Request) {
	if !fraMaskinen(r) {
		http.Error(w, "bare fra maskinen selv", http.StatusForbidden)
		return
	}
	sendtMu.Lock()
	t, tid := sendtTekst, sendtTid
	sendtMu.Unlock()
	svarJSON(w, map[string]any{"tekst": t, "t": tid, "deler": a.deler(), "mottak": mottak})
}

// ---- Denne uka mot forrige ----

type ukeTallene struct {
	Ping    float64 `json:"ping"`    // median, ms
	Tap     float64 `json:"tap"`     // prosent
	Jitter  float64 `json:"jitter"`  // ms
	Brudd   int     `json:"brudd"`   // sekunder uten nett
	Oppetid float64 `json:"oppetid"` // prosent av målt tid
	Min     int     `json:"min"`     // minutter målt
}

var (
	ukerMu   sync.Mutex
	ukerTid  int64
	ukerSvar map[string]*ukeTallene
)

func regnUke(mm []Minutt) *ukeTallene {
	var p []float64
	var tap, jit float64
	u := &ukeTallene{}
	kval := 0
	for _, m := range mm {
		if m.N == 0 {
			continue
		}
		u.Min++
		u.Brudd += m.O
		if m.F { // vår egen hastighetstest fylte linja
			continue
		}
		kval++
		tap += float64(m.L)
		jit += float64(m.J)
		if m.A > 0 {
			p = append(p, float64(m.A))
		}
	}
	if u.Min == 0 {
		return nil
	}
	u.Ping, u.Tap, u.Jitter = median(p), tap/float64(max(kval, 1)), jit/float64(max(kval, 1))
	u.Oppetid = oppetidPst(float64(u.Brudd), float64(u.Min*60))
	return u
}

// ukene sammenligner de siste sju dagene med de sju før. Regnes høyst hvert femte minutt.
func (a *App) ukene(t int64) map[string]*ukeTallene {
	ukerMu.Lock()
	defer ukerMu.Unlock()
	if ukerSvar != nil && t-ukerTid < 300 {
		return ukerSvar
	}
	mm := a.lager.minutter(t - 14*86400)
	skille := t - 7*86400
	i := 0
	for i < len(mm) && mm[i].T < skille {
		i++
	}
	ukerSvar = map[string]*ukeTallene{"denne": regnUke(mm[i:]), "forrige": regnUke(mm[:i])}
	ukerTid = t
	return ukerSvar
}

// ---- WiFi på Mac ----

// tolkWifiMac leser bånd, kanal, signal og koblingshastighet ut av det macOS selv skriver om WiFi-kortet
// (system_profiler SPAirPortDataType). Nettnavn og adresser i teksten brukes ikke og lagres ikke.
func tolkWifiMac(tekst string) *Wifi {
	i := strings.Index(tekst, "Current Network Information:")
	if i < 0 {
		return nil
	}
	del := tekst[i:]
	if j := strings.Index(del, "Other Local Wi-Fi Networks:"); j > 0 {
		del = del[:j]
	}
	w := &Wifi{}
	funnet := false
	for _, linje := range strings.Split(del, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(linje), ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "Channel":
			f := strings.Fields(v)
			if len(f) > 0 {
				w.Kanal, _ = strconv.Atoi(strings.Trim(f[0], ","))
			}
			switch {
			case strings.Contains(v, "6GHz"):
				w.Baand = "6 GHz"
			case strings.Contains(v, "5GHz"):
				w.Baand = "5 GHz"
			case strings.Contains(v, "2GHz"), strings.Contains(v, "2.4GHz"):
				w.Baand = "2,4 GHz"
			case w.Kanal >= 1 && w.Kanal <= 14:
				w.Baand = "2,4 GHz"
			case w.Kanal >= 32:
				w.Baand = "5 GHz"
			}
		case "Signal / Noise":
			f := strings.Fields(v)
			if len(f) > 0 {
				if dbm, err := strconv.Atoi(f[0]); err == nil && dbm < 0 {
					p := 2 * (dbm + 100) // samme omregning som Windows bruker
					if p > 100 {
						p = 100
					}
					if p < 1 {
						p = 1
					}
					w.Signal, funnet = p, true
				}
			}
		case "Transmit Rate":
			w.Fart, _ = strconv.Atoi(v)
		}
	}
	if !funnet {
		return nil
	}
	return w
}

// ---- Værmelding for de neste timene (fra serveren, som henter den fra Meteorologisk institutt) ----

var (
	varselMu sync.Mutex
	varselV  []Vaer
)

func settVarsel(v []Vaer) {
	varselMu.Lock()
	varselV = append([]Vaer(nil), v...)
	varselMu.Unlock()
}

// hentVarsel gir timene som ennå ikke har vært.
func hentVarsel(t int64) []Vaer {
	varselMu.Lock()
	defer varselMu.Unlock()
	var ut []Vaer
	for _, v := range varselV {
		if v.T > t-3600 {
			ut = append(ut, v)
		}
	}
	return ut
}
