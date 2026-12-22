package main

// Oppsett fra en annen maskin, for Raspberry Pi og andre maskiner uten skjerm.
//
// «starlink-vakt -kode» skrives i terminalen på maskinen selv og lager en sekssifret kode. Bare mens koden
// gjelder, og bare før vilkårene er godtatt, kan oppsettet fullføres fra en nettleser på hjemmenettet.
// Koden varer i 30 minutter, og etter fem feil forsøk virker den ikke. Uten koden er alt som før:
// bare maskinen selv kan endre noe.

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	kodeVarighet = 30 * time.Minute
	kodeForsok   = 5
)

type oppsettKode struct {
	mu     sync.Mutex
	fil    string
	feil   int
	kode   string // koden feil og nøkkel hører til. Ny kode nullstiller begge
	nokkel string // gis til nettleseren som har skrevet riktig kode
}

var oppsett oppsettKode

// nyOppsettKode lager en ny kode og lagrer den der bare brukeren som kjører programmet kan lese den.
func nyOppsettKode(dir string) (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	kode := fmt.Sprintf("%06d", n.Int64())
	fil := filepath.Join(dir, "oppsettkode.txt")
	os.Remove(fil)
	return kode, os.WriteFile(fil, []byte(kode), 0o600)
}

// les gir koden som gjelder nå, eller tom streng. Kalles med låsen holdt.
func (o *oppsettKode) les() string {
	st, err := os.Stat(o.fil)
	if o.fil == "" || err != nil || time.Since(st.ModTime()) > kodeVarighet {
		return ""
	}
	b, err := os.ReadFile(o.fil)
	if err != nil || len(b) > 16 {
		return ""
	}
	k := strings.TrimSpace(string(b))
	if k != o.kode {
		o.kode, o.feil, o.nokkel = k, 0, ""
	}
	return k
}

func (o *oppsettKode) aktiv() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.les() != "" && o.feil < kodeForsok
}

// prov sjekker koden og gir en nøkkel som gjelder til oppsettet er ferdig.
func (o *oppsettKode) prov(kode string) (string, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	riktig := o.les()
	if riktig == "" || o.feil >= kodeForsok {
		return "", false
	}
	if subtle.ConstantTimeCompare([]byte(kode), []byte(riktig)) != 1 {
		o.feil++
		if o.feil >= kodeForsok {
			// Koden er brukt opp. Fila slettes, så en omstart av programmet ikke gir fem nye forsøk på samme kode.
			os.Remove(o.fil)
		}
		return "", false
	}
	// Riktig kode gir en ny halvtime til å fullføre veiviseren, så den ikke utløper mens brukeren leser vilkårene (0.9.2).
	na := time.Now()
	os.Chtimes(o.fil, na, na)
	if o.nokkel == "" {
		b := make([]byte, 24)
		if _, err := rand.Read(b); err != nil {
			return "", false
		}
		o.nokkel = hex.EncodeToString(b)
	}
	return o.nokkel, true
}

func (o *oppsettKode) gyldig(nokkel string) bool {
	if !o.aktiv() {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.nokkel != "" && subtle.ConstantTimeCompare([]byte(nokkel), []byte(o.nokkel)) == 1
}

func (o *oppsettKode) ferdig() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.nokkel = ""
	if o.fil != "" {
		os.Remove(o.fil)
	}
}

// oppsettAktiv: koden gjelder, og oppsettet er ikke fullført.
func (a *App) oppsettAktiv() bool { return !a.godtatt() && oppsett.aktiv() }

// Forespørselen må komme fra vår egen side, ikke fra et annet nettsted nettleseren har åpent.
func egenOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o == "" || o == "http://"+r.Host
}

func (a *App) apiOppsettKode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !fraHjemmenett(r) || !egenOrigin(r) || !a.oppsettAktiv() {
		http.Error(w, "", http.StatusForbidden)
		return
	}
	var inn struct {
		Kode string `json:"kode"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 256)).Decode(&inn) != nil {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	nokkel, ok := oppsett.prov(strings.TrimSpace(inn.Kode))
	if !ok {
		svarJSON(w, map[string]any{"ok": false, "why": "Feil kode, eller koden er utløpt. Lag en ny på maskinen der programmet kjører, med «~/starlink-vakt/starlink-vakt -kode»."})
		return
	}
	svarJSON(w, map[string]any{"ok": true, "token": nokkel})
}
