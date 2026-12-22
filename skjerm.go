package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Skjermbildet (sidene, tekstene og utseendet i web/) kan fra 1.0.0 hentes som en egen pakke, så en endring der
// ikke krever ny programfil. Programfila byttes da bare når målingene, lagringen eller oppdateringen endres.
//
// Sikkerheten er den samme som for programoppdateringer: pakken må være signert med eierens Ed25519-nøkkel,
// som ikke ligger på serveren. Pakken inneholder bare sider. Den kjøres aldri som program på maskinen.
//
// Sjekkene, i rekkefølge:
//  1. skjerm-<api>.json må være signert med vår nøkkel
//  2. den må gjelde skjermbildet, passe til denne programfila (api) og ikke være utløpt eller eldre enn en vi har sett
//  3. nummeret må være høyere enn skjermbildet som følger med programfila, og ikke et som har feilet her før
//  4. pakken må ha riktig størrelse og SHA-256, og bare inneholde vanlige sidefiler uten mapper
//  5. siden må selv melde at den kom opp. Gjør den ikke det, går programmet tilbake til skjermbildet i programfila
//
// Det som ligger lagret på disken, sjekkes på nytt mot signaturen ved hver start. Skjermbildet i programfila
// ligger alltid igjen som reserve.
const (
	skjermApi      = 1 // økes når en ny programfil endrer det sidene får fra programmet, så gamle programfiler ikke får nye sider
	maksSkjerm     = 8 << 20
	maksSkjermFil  = 4 << 20
	maksSkjermUt   = 16 << 20
	skjermForsok   = 3 // så mange ganger kan siden åpnes uten å melde at den virker
	skjermApp      = "starlink-vakt-skjerm"
	skjermManifest = "skjerm.json"
)

var skjermFrist = 90 * time.Second // så lenge har en åpnet side på seg til å melde at den virker

type skjermInfo struct {
	App     string `json:"app"`
	Nytt    string `json:"nytt"`
	Nr      int    `json:"nr"`
	Api     int    `json:"api"`
	Utgitt  string `json:"utgitt"`
	Utloper string `json:"utloper"`
	Andel   int    `json:"andel"`
	Pause   bool   `json:"pause"`
	Navn    string `json:"navn"`
	SHA256  string `json:"sha256"`
	Str     int64  `json:"str"`
}

// skjermTilstand huskes mellom kjøringer i skjerm-tilstand.json.
type skjermTilstand struct {
	Nr      int    `json:"nr"`      // pakken som er i bruk, 0 når skjermbildet i programfila brukes
	Forsok  int    `json:"forsok"`  // åpninger uten at siden har meldt at den virker
	Ok      bool   `json:"ok"`      // siden har meldt at den virker
	Daarlig []int  `json:"daarlig"` // pakker som ikke kom opp her. De prøves ikke igjen
	Sett    string `json:"sett"`    // tidspunktet på det nyeste signerte manifestet vi har sett
}

type skjerm struct {
	mu    sync.Mutex
	dir   string // tom: ingenting lagres (brukes i tester)
	nr    int
	filer map[string][]byte
	t     skjermTilstand
	vakt  *time.Timer
}

var skjermNavn = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,60}\.(html|js|css|svg|txt|jpg|png|ico)$`)
var skjermPakkeNavn = regexp.MustCompile(`^skjerm-[0-9]{1,9}\.zip$`)

// innebygdSkjermNr er nummeret på skjermbildet som følger med programfila (web/skjermnr.txt).
func innebygdSkjermNr() int {
	b, err := webFiler.ReadFile("web/skjermnr.txt")
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n
}

// skjermPubHex er nøkkelen pakkene må være signert med: den samme som for programoppdateringer. Byttes bare i tester.
var skjermPubHex = offentligNokkel

func skjermNokkel() (ed25519.PublicKey, error) {
	pub, err := hex.DecodeString(skjermPubHex)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("programmet mangler signeringsnøkkel")
	}
	return ed25519.PublicKey(pub), nil
}

// sjekkSkjermInfo er kontrollen av manifestet for et skjermbilde. medUtlop er usann når et lagret manifest leses
// ved start: en pakke som er tatt i bruk, skal virke også etter at manifestet er utløpt.
func sjekkSkjermInfo(pub ed25519.PublicKey, raw, sigHex []byte, medUtlop bool) (*skjermInfo, error) {
	sig, err := hex.DecodeString(strings.TrimSpace(string(sigHex)))
	if err != nil || !ed25519.Verify(pub, raw, sig) {
		return nil, errors.New("signaturen på skjermbildet stemmer ikke")
	}
	var m skjermInfo
	if err := json.Unmarshal(raw, &m); err != nil || m.App != skjermApp {
		return nil, errors.New("ugyldig fil for skjermbildet")
	}
	if m.Api != skjermApi {
		return nil, errors.New("skjermbildet passer ikke til denne programfila")
	}
	if m.Nr <= 0 || !skjermPakkeNavn.MatchString(m.Navn) || m.Str <= 0 || m.Str > maksSkjerm || len(m.SHA256) != 64 {
		return nil, errors.New("ugyldig fil for skjermbildet")
	}
	t, err := time.Parse(time.RFC3339, m.Utgitt)
	if err != nil || t.After(time.Now().Add(48*time.Hour)) {
		return nil, errors.New("ugyldig fil for skjermbildet")
	}
	if medUtlop {
		ut, err := time.Parse(time.RFC3339, m.Utloper)
		if err != nil || time.Now().After(ut) {
			return nil, errors.New("fila for skjermbildet er utløpt")
		}
	}
	return &m, nil
}

// pakkUtSkjerm leser pakken i minnet. Ingenting pakkes ut på disken, så et filnavn kan aldri havne et annet sted.
func pakkUtSkjerm(b []byte) (map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, errors.New("pakken med skjermbildet kan ikke leses")
	}
	if len(z.File) == 0 || len(z.File) > 200 {
		return nil, errors.New("pakken med skjermbildet har feil antall filer")
	}
	ut := make(map[string][]byte, len(z.File))
	var sum int64
	for _, f := range z.File {
		if !skjermNavn.MatchString(f.Name) || f.FileInfo().IsDir() || f.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("pakken med skjermbildet har et filnavn som ikke er tillatt")
		}
		if _, finnes := ut[f.Name]; finnes {
			return nil, errors.New("pakken med skjermbildet har samme fil to ganger")
		}
		r, err := f.Open()
		if err != nil {
			return nil, errors.New("pakken med skjermbildet kan ikke leses")
		}
		inn, err := io.ReadAll(io.LimitReader(r, maksSkjermFil+1))
		r.Close()
		if err != nil || len(inn) > maksSkjermFil {
			return nil, errors.New("en fil i skjermbildet er for stor eller ødelagt")
		}
		if sum += int64(len(inn)); sum > maksSkjermUt {
			return nil, errors.New("skjermbildet er for stort")
		}
		ut[f.Name] = inn
	}
	for _, maa := range []string{"index.html", "app.js", "style.css"} {
		if len(ut[maa]) == 0 {
			return nil, errors.New("skjermbildet mangler " + maa)
		}
	}
	return ut, nil
}

func (s *skjerm) sti(navn string) string { return filepath.Join(s.dir, navn) }

func (s *skjerm) lagreTilstand() {
	if s.dir == "" {
		return
	}
	if b, err := json.Marshal(s.t); err == nil {
		skrivTrygt(s.sti("skjerm-tilstand.json"), b)
	}
}

func (s *skjerm) erDaarlig(nr int) bool {
	for _, d := range s.t.Daarlig {
		if d == nr {
			return true
		}
	}
	return false
}

// start leser det som er lagret, og tar det i bruk bare når alt stemmer. Ellers brukes skjermbildet i programfila.
func (s *skjerm) start(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dir = dir
	if b, err := os.ReadFile(s.sti("skjerm-tilstand.json")); err == nil {
		json.Unmarshal(b, &s.t)
	}
	if s.t.Nr == 0 {
		return
	}
	filer, nr, err := s.lesLagret()
	if err != nil {
		log.Println("Skjermbildet som var lagret, brukes ikke:", err)
		s.t.Nr, s.t.Forsok, s.t.Ok = 0, 0, false
		s.lagreTilstand()
		return
	}
	s.filer, s.nr = filer, nr
}

func (s *skjerm) lesLagret() (map[string][]byte, int, error) {
	pub, err := skjermNokkel()
	if err != nil {
		return nil, 0, err
	}
	raw, err := os.ReadFile(s.sti(skjermManifest))
	if err != nil {
		return nil, 0, errors.New("manifestet mangler")
	}
	sig, err := os.ReadFile(s.sti("skjerm.sig"))
	if err != nil {
		return nil, 0, errors.New("signaturen mangler")
	}
	m, err := sjekkSkjermInfo(pub, raw, sig, false)
	if err != nil {
		return nil, 0, err
	}
	if m.Nr != s.t.Nr || m.Nr <= innebygdSkjermNr() || s.erDaarlig(m.Nr) {
		return nil, 0, errors.New("det er eldre enn skjermbildet i programfila, eller har feilet før")
	}
	z, err := os.ReadFile(s.sti("skjerm.zip"))
	if err != nil || int64(len(z)) != m.Str {
		return nil, 0, errors.New("pakken mangler eller har feil størrelse")
	}
	if sum := sha256.Sum256(z); hex.EncodeToString(sum[:]) != strings.ToLower(m.SHA256) {
		return nil, 0, errors.New("kontrollsummen stemmer ikke")
	}
	filer, err := pakkUtSkjerm(z)
	return filer, m.Nr, err
}

// aktivtNr er nummeret på skjermbildet som vises nå.
func (s *skjerm) aktivtNr() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nr > 0 {
		return s.nr
	}
	return innebygdSkjermNr()
}

// fil gir en fil fra pakken som er i bruk. Finnes den ikke der, brukes den i programfila.
func (s *skjerm) fil(navn string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.filer[navn]
	return b, ok
}

// sideAapnet kalles hver gang forsiden hentes. En ny pakke som ikke har meldt at den virker, får noen få forsøk og
// en frist. Etter det forkastes den, og forsiden kommer fra programfila.
func (s *skjerm) sideAapnet() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nr == 0 || s.t.Ok {
		return
	}
	s.t.Forsok++
	if s.t.Forsok > skjermForsok {
		s.forkast("siden ble åpnet flere ganger uten å komme opp")
		return
	}
	s.lagreTilstand()
	if s.vakt == nil {
		nr := s.nr
		s.vakt = time.AfterFunc(skjermFrist, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.vakt = nil
			if s.nr == nr && !s.t.Ok {
				s.forkast("siden meldte ikke at den kom opp")
			}
		})
	}
}

// bekreft kalles når siden selv melder at den kom opp, med nummeret på skjermbildet den så i statusen.
// last er sann når siden som melder, ikke er den som gjelder nå, og bør hentes på nytt.
func (s *skjerm) bekreft(nr int) (last bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nr == 0 {
		return nr != innebygdSkjermNr()
	}
	if nr != s.nr || (!s.t.Ok && s.t.Forsok == 0) {
		return true // siden ble hentet før denne pakken ble tatt i bruk
	}
	if s.t.Ok {
		return false
	}
	s.t.Ok, s.t.Forsok = true, 0
	if s.vakt != nil {
		s.vakt.Stop()
		s.vakt = nil
	}
	s.lagreTilstand()
	return false
}

// apiSkjermOk tar imot meldingen fra siden. Den endrer ingenting annet enn at en ny pakke regnes som i orden,
// så den er åpen for alle som får se oversikten, men ikke for fremmede nettsider (Origin).
func (a *App) apiSkjermOk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "", http.StatusMethodNotAllowed)
		return
	}
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
		http.Error(w, "", http.StatusForbidden)
		return
	}
	var inn struct {
		Nr int `json:"nr"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 200)).Decode(&inn); err != nil || inn.Nr <= 0 {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"last": a.skjerm.bekreft(inn.Nr)})
}

// forkast går tilbake til skjermbildet i programfila og husker at pakken ikke virket her. Kalles med låsen holdt.
func (s *skjerm) forkast(hvorfor string) {
	log.Printf("Skjermbilde %d brukes ikke lenger: %s. Skjermbildet i programfila brukes.", s.nr, hvorfor)
	if !s.erDaarlig(s.nr) {
		s.t.Daarlig = append(s.t.Daarlig, s.nr)
		if len(s.t.Daarlig) > 20 {
			s.t.Daarlig = s.t.Daarlig[len(s.t.Daarlig)-20:]
		}
	}
	s.nr, s.filer = 0, nil
	s.t.Nr, s.t.Forsok, s.t.Ok = 0, 0, false
	if s.vakt != nil {
		s.vakt.Stop()
		s.vakt = nil
	}
	s.lagreTilstand()
	if s.dir != "" {
		os.Remove(s.sti("skjerm.zip"))
		os.Remove(s.sti(skjermManifest))
		os.Remove(s.sti("skjerm.sig"))
	}
}

// vilHa svarer på om et kontrollert manifest skal hentes: nyere enn det som vises, ikke på pause, ikke feilet her før
// og ikke eldre enn et manifest vi alt har sett (så ingen kan legge tilbake et gammelt).
func (s *skjerm) vilHa(m *skjermInfo) (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	utgitt, _ := time.Parse(time.RFC3339, m.Utgitt)
	if sett, err := time.Parse(time.RFC3339, s.t.Sett); err == nil && utgitt.Before(sett) {
		return false, "fila for skjermbildet er eldre enn en vi alt har sett"
	}
	if s.t.Sett != m.Utgitt {
		s.t.Sett = m.Utgitt
		s.lagreTilstand()
	}
	aktiv := s.nr
	if aktiv == 0 {
		aktiv = innebygdSkjermNr()
	}
	switch {
	case m.Nr <= aktiv:
		return false, ""
	case m.Pause:
		return false, ""
	case s.erDaarlig(m.Nr):
		return false, ""
	}
	return true, ""
}

// taIBruk lagrer pakken og viser den fra neste gang en side hentes.
func (s *skjerm) taIBruk(m *skjermInfo, raw, sig, pakke []byte, filer map[string][]byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dir != "" {
		// Pakken skrives først og manifestet sist. Blir det avbrutt, stemmer ikke settet, og start() bruker det ikke.
		for _, f := range []struct {
			navn string
			b    []byte
		}{{"skjerm.zip", pakke}, {"skjerm.sig", sig}, {skjermManifest, raw}} {
			if err := skrivTrygt(s.sti(f.navn), f.b); err != nil {
				return errors.New("skjermbildet lot seg ikke lagre")
			}
		}
	}
	if s.vakt != nil {
		s.vakt.Stop()
		s.vakt = nil
	}
	s.nr, s.filer = m.Nr, filer
	s.t.Nr, s.t.Forsok, s.t.Ok = m.Nr, 0, false
	s.lagreTilstand()
	return nil
}

// hentSkjerm ser etter et nyere skjermbilde og tar det i bruk når alle sjekkene går gjennom. Finnes det ikke noe
// å hente, eller feiler en sjekk, beholdes skjermbildet som vises. manuell er sann når brukeren selv har bedt om det.
func (a *App) hentSkjerm(ctx context.Context, manuell bool) error {
	pub, err := skjermNokkel()
	if err != nil {
		return err
	}
	adr := oppdAdresse + "skjerm-" + strconv.Itoa(skjermApi)
	raw, err := hent(ctx, adr+".json", 4<<10)
	if err != nil {
		return nil // ingen pakke lagt ut for denne programfila, eller ikke nett akkurat nå
	}
	sigHex, err := hent(ctx, adr+".sig", 1024)
	if err != nil {
		return nil
	}
	m, err := sjekkSkjermInfo(pub, raw, sigHex, true)
	if err != nil {
		return err
	}
	vil, hvorfor := a.skjerm.vilHa(m)
	if hvorfor != "" {
		return errors.New(hvorfor)
	}
	a.mu.Lock()
	id := a.cfg.ID
	a.mu.Unlock()
	if !vil || (!manuell && !iUtrulling(id, m.Andel)) {
		return nil
	}
	pakke, err := hentFil(ctx, oppdAdresse+m.Navn, m.Str)
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(pakke); int64(len(pakke)) != m.Str || hex.EncodeToString(sum[:]) != strings.ToLower(m.SHA256) {
		return errors.New("kontrollsummen på skjermbildet stemmer ikke. Det blir ikke brukt")
	}
	filer, err := pakkUtSkjerm(pakke)
	if err != nil {
		return err
	}
	if err := a.skjerm.taIBruk(m, raw, sigHex, pakke, filer); err != nil {
		return err
	}
	log.Printf("Nytt skjermbilde %d er tatt i bruk.", m.Nr)
	return nil
}
