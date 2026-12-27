package main

// Nøyaktig vær for adressen brukeren selv har lagt inn.
//
// Adressen og den nøyaktige posisjonen lagres bare i programmets egen mappe på maskinen. De sendes aldri til
// starlink.iversenonline.no, står ikke i diagnosen og vises ikke for andre på hjemmenettet. Været hentes rett
// fra Meteorologisk institutt, som da får posisjonen (og IP-adressen) for å kunne svare.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const metAdresse = "https://api.met.no/weatherapi/locationforecast/2.0/complete"

// MinAdresse er stedet brukeren har lagt inn.
type MinAdresse struct {
	Navn    string  `json:"navn"`    // «Kongens gate 1, 4610 Kristiansand»
	Gate    string  `json:"gate"`    // «Kongens gate 1»
	Kommune string  `json:"kommune"` // «Kristiansand»
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
}

// VaerTime er været én time på adressen.
type VaerTime struct {
	T      int64    `json:"t"`
	Sym    string   `json:"sym,omitempty"`
	Temp   *float64 `json:"temp,omitempty"`
	Nedbor *float64 `json:"nedbor,omitempty"`  // mm neste time
	Vind   *float64 `json:"vind,omitempty"`    // m/s
	Kast   *float64 `json:"kast,omitempty"`    // m/s
	Retn   *float64 `json:"retning,omitempty"` // grader vinden kommer fra
	Fukt   *float64 `json:"fukt,omitempty"`    // prosent
}

type minVaer struct {
	mu      sync.Mutex
	fil     string
	adr     *MinAdresse
	timer   []VaerTime
	utloper time.Time
	sistEnd string // Last-Modified fra MET, så vi ikke henter det samme to ganger
	feil    string
	henter  bool
}

var mittVaer minVaer

func (m *minVaer) last(dir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fil = filepath.Join(dir, "adresse.json")
	if b, err := lesDatafil(m.fil); err == nil && len(b) < 4096 {
		var a MinAdresse
		if json.Unmarshal(b, &a) == nil && gyldigAdresse(&a) {
			m.adr = &a
		}
	}
}

func kortTekst(s string) bool {
	return utf8.RuneCountInString(s) <= 120 && !strings.ContainsAny(s, "\r\n<>")
}

// gyldigAdresse sjekker feltene og avrunder posisjonen til fire desimaler (det MET ber om, ca. 10 meter).
func gyldigAdresse(a *MinAdresse) bool {
	if a.Navn == "" || !kortTekst(a.Navn) || !kortTekst(a.Gate) || !kortTekst(a.Kommune) {
		return false
	}
	if lat, _ := rundSted(a.Lat, a.Lon); lat == 0 {
		return false
	}
	a.Lat, a.Lon = math.Round(a.Lat*1e4)/1e4, math.Round(a.Lon*1e4)/1e4
	return true
}

// sett lagrer adressen, eller sletter den når a er nil.
func (m *minVaer) sett(a *MinAdresse) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a == nil { // fila først: blir den liggende, er adressen ikke fjernet, og da skal det heller ikke se slik ut
		if err := os.Remove(m.fil); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	m.adr, m.timer, m.utloper, m.sistEnd, m.feil = a, nil, time.Time{}, "", ""
	if a == nil {
		return nil
	}
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return skrivTrygt(m.fil, b)
}

// glemHvisFlyttet sletter adressen når brukeren har valgt et sted utenfor ruta den ligger i.
func (m *minVaer) glemHvisFlyttet(lat, lon float64) {
	m.mu.Lock()
	flyttet := false
	if m.adr != nil {
		x, y := rundSted(m.adr.Lat, m.adr.Lon)
		flyttet = x != lat || y != lon
	}
	m.mu.Unlock()
	if flyttet {
		m.sett(nil)
	}
}

// tolkMet leser svaret fra MET og gir timene fra og med inneværende time.
func tolkMet(r io.Reader, na time.Time) []VaerTime {
	var v struct {
		Properties struct {
			Timeseries []struct {
				Time time.Time `json:"time"`
				Data struct {
					Instant struct {
						Details struct {
							Temp *float64 `json:"air_temperature"`
							Vind *float64 `json:"wind_speed"`
							Kast *float64 `json:"wind_speed_of_gust"`
							Retn *float64 `json:"wind_from_direction"`
							Fukt *float64 `json:"relative_humidity"`
						} `json:"details"`
					} `json:"instant"`
					Neste struct {
						Summary struct {
							Sym string `json:"symbol_code"`
						} `json:"summary"`
						Details struct {
							Nedbor *float64 `json:"precipitation_amount"`
						} `json:"details"`
					} `json:"next_1_hours"`
				} `json:"data"`
			} `json:"timeseries"`
		} `json:"properties"`
	}
	if json.NewDecoder(io.LimitReader(r, 1<<20)).Decode(&v) != nil {
		return nil
	}
	var ut []VaerTime
	for _, x := range v.Properties.Timeseries {
		if x.Time.Before(na.Truncate(time.Hour)) || len(ut) >= 13 {
			continue
		}
		d, n := x.Data.Instant.Details, x.Data.Neste
		sym := n.Summary.Sym
		if !reSym.MatchString(sym) {
			sym = ""
		}
		ut = append(ut, VaerTime{T: x.Time.Unix(), Sym: sym, Temp: d.Temp, Nedbor: n.Details.Nedbor, Vind: d.Vind, Kast: d.Kast, Retn: d.Retn, Fukt: d.Fukt})
	}
	return ut
}

// hent spør MET når forrige svar er utløpt.
func (m *minVaer) hent(ctx context.Context) {
	m.mu.Lock()
	if m.adr == nil || m.henter || time.Now().Before(m.utloper) {
		m.mu.Unlock()
		return
	}
	a, sist := *m.adr, m.sistEnd
	m.henter = true
	m.mu.Unlock()

	var timer []VaerTime
	var utloper time.Time
	var endret, feil string
	uendret := false
	c, avbryt := context.WithTimeout(ctx, 15*time.Second)
	defer avbryt()
	req, _ := http.NewRequestWithContext(c, "GET", fmt.Sprintf("%s?lat=%.4f&lon=%.4f", metAdresse, a.Lat, a.Lon), nil)
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon+" "+nettsted) // MET krever at programmet sier hvem det er
	if sist != "" {
		req.Header.Set("If-Modified-Since", sist)
	}
	res, err := sendKlient.Do(req)
	if err != nil {
		feil = "Fikk ikke kontakt med Meteorologisk institutt."
	} else {
		defer res.Body.Close()
		if t, err := http.ParseTime(res.Header.Get("Expires")); err == nil {
			utloper = t
		}
		switch res.StatusCode {
		case http.StatusOK, http.StatusNonAuthoritativeInfo:
			timer, endret = tolkMet(res.Body, time.Now()), res.Header.Get("Last-Modified")
		case http.StatusNotModified:
			uendret = true
		default:
			feil = "Meteorologisk institutt svarte ikke som ventet."
		}
	}
	// Aldri oftere enn hvert tiende minutt, uansett hva svaret sier.
	if min := time.Now().Add(10 * time.Minute); utloper.Before(min) {
		utloper = min
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.henter = false
	if m.adr == nil || *m.adr != a { // adressen ble endret mens vi spurte
		return
	}
	m.utloper, m.feil = utloper, feil
	if len(timer) > 0 {
		m.timer, m.sistEnd = timer, endret
	} else if !uendret && feil == "" {
		m.feil = "Meteorologisk institutt sendte ingen tall."
	}
}

// status gir adressen og været framover til oversikten på maskinen selv.
func (m *minVaer) status(na time.Time) map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.adr == nil {
		return nil
	}
	timer := []VaerTime{}
	for _, t := range m.timer {
		if t.T >= na.Truncate(time.Hour).Unix() {
			timer = append(timer, t)
		}
	}
	return map[string]any{"adresse": *m.adr, "timer": timer, "feil": m.feil}
}

// tall gir bare værtallene, uten adressen og posisjonen: til dem som ser oversikten fra hjemmenettet,
// for eksempel eieren av en Pi uten skjerm.
func (m *minVaer) tall(na time.Time) map[string]any {
	v := m.status(na)
	if v == nil {
		return nil
	}
	return map[string]any{"timer": v["timer"], "feil": v["feil"]}
}

// vaerLokke holder været ferskt.
func (a *App) vaerLokke(ctx context.Context) {
	for {
		if a.godtatt() {
			mittVaer.hent(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

// apiMinAdresse lagrer eller fjerner adressen. Bare fra maskinen selv.
func (a *App) apiMinAdresse(w http.ResponseWriter, r *http.Request, b []byte) {
	var inn struct {
		Fjern bool `json:"fjern"`
		MinAdresse
		Postnr string `json:"postnr"`
	}
	if json.Unmarshal(b, &inn) != nil {
		svarJSON(w, map[string]any{"ok": false, "why": "Ugyldig adresse."})
		return
	}
	if inn.Fjern {
		if err := mittVaer.sett(nil); err != nil {
			svarJSON(w, map[string]any{"ok": false, "why": "Klarte ikke å slette adressen."})
			return
		}
		// Ruta kom fra adressen, og skal ikke sendes videre når adressen er fjernet.
		a.mu.Lock()
		a.cfg.Lat, a.cfg.Lon = 0, 0
		a.mu.Unlock()
		if a.lagre() != nil {
			svarJSON(w, map[string]any{"ok": false, "why": "Klarte ikke å slette adressen."})
			return
		}
		svarJSON(w, map[string]any{"ok": true})
		return
	}
	if !a.godtatt() { // før vilkårene er godtatt, lagres ingen adresse, og ingen får posisjonen
		svarJSON(w, map[string]any{"ok": false, "why": "Adressen kan lagres når vilkårene er godtatt."})
		return
	}
	adr := inn.MinAdresse
	if !gyldigAdresse(&adr) {
		svarJSON(w, map[string]any{"ok": false, "why": "Adressen må ligge i Norge."})
		return
	}
	if err := mittVaer.sett(&adr); err != nil {
		svarJSON(w, map[string]any{"ok": false, "why": "Klarte ikke å lagre adressen."})
		return
	}
	// Det vi får, er som før: en rute på noen kilometer og postnummeret.
	a.mu.Lock()
	a.cfg.Lat, a.cfg.Lon = rundSted(adr.Lat, adr.Lon)
	// Postnummeret følger stedet. Ble det endret, eller fant ikke Kartverket noe nytt, får skjermen vite det.
	ut := map[string]any{"ok": true}
	if gml := a.cfg.Postnr; rePostnr.MatchString(inn.Postnr) {
		a.cfg.Postnr = inn.Postnr
		if gml != "" && gml != inn.Postnr {
			ut["postnr_ny"] = inn.Postnr
		}
	} else if gml != "" {
		ut["postnr_sjekk"] = gml
	}
	a.mu.Unlock()
	a.lagre()
	a.bestillSending() // kan ha ventet på stedet, se manglerSted
	mittVaer.hent(r.Context())
	svarJSON(w, ut)
}
