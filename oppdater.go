package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Oppdateringer. Sikkerheten hviler på én ting: en Ed25519-signatur laget med eierens hemmelige nøkkel,
// som aldri ligger på serveren. Den offentlige halvdelen (offentligNokkel) er bakt inn i programmet.
// Om noen tar over serveren, kan de ikke lage en gyldig signatur, og programmet nekter å bytte.
//
// Sjekkene, i rekkefølge:
//  1. latest.json må være signert med vår nøkkel (latest.sig)
//  2. manifestet må gjelde dette programmet og ikke være utløpt (hindrer at et gammelt manifest spilles av)
//  3. versjonsnummeret må være høyere enn det som kjører (ingen nedgradering)
//  4. fila må komme fra vår adresse, være under 40 MB og ha riktig SHA-256 fra manifestet
//  5. på Windows må fila også være kodesignert av samme utgiver som versjonen som kjører
//
// Feiler én sjekk, beholdes versjonen som kjører.
const (
	oppdAdresse = nettsted + "/vakt/"
	maksFil     = 40 << 20
)

type manifest struct {
	App     string         `json:"app"`
	Nytt    string         `json:"nytt"` // hva som er nytt, vises for brukeren før hun eller han godkjenner
	Versjon string         `json:"versjon"`
	Nr      int            `json:"nr"`
	Utgitt  string         `json:"utgitt"`  // RFC 3339. Et manifest som er eldre enn et vi alt har sett, godtas ikke
	Utloper string         `json:"utloper"` // RFC 3339
	Andel   int            `json:"andel"`   // prosent av enhetene som får den automatisk (trinnvis utrulling)
	Pause   bool           `json:"pause"`   // nødbrems
	Filer   map[string]fil `json:"filer"`
}

type fil struct {
	Navn   string `json:"navn"`
	SHA256 string `json:"sha256"`
	Str    int64  `json:"str"`
}

// harFil: finnes versjonen for dette systemet?
func (m *manifest) harFil(system string) bool {
	_, ok := m.Filer[system]
	return ok
}

func osNavn() string {
	n := runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOARCH == "arm" {
		n += "v6"
	}
	return n
}

var oppdKlient = sendKlient

// Automatisk oppdatering står på som standard, men brukeren velger selv ved oppstart og kan slå det av i
// innstillingene. Står det på, ser programmet etter nye versjoner hver time og installerer en signert
// versjon av seg selv (bare selve programfila byttes, målinger og innstillinger beholdes). Står det av, ser det
// også etter og sier fra om ny versjon, men installerer først når brukeren trykker «Oppdater nå». Mottaket svarer
// dessuten med nyeste versjonsnummer ved hver sending, så en ny versjon oppdages i løpet av minutter.
func (a *App) oppdaterLokke(ctx context.Context) {
	if iButikk() { // nye versjoner kommer fra Microsoft Store. Programmet verken ser etter eller henter en programfil selv
		a.settOppd("Du har versjon "+versjon+". Microsoft Store oppdaterer programmet.", nil)
		a.butikkOppdaterLokke(ctx)
		return
	}
	// Den forrige programfila beholdes den første timen, så en oppdatering kan rulles tilbake for hånd.
	go func() {
		select {
		case <-time.After(time.Hour):
			ryddGammel()
		case <-ctx.Done():
		}
	}()
	vent := 30 * time.Second // første sjekk rett etter start: da ser vi også at programmet kom i gang
	var feiletNr int         // versjonen som sist feilet ved automatisk installering, og når
	var feiletTid time.Time
	feil := 0 // hvor mange ganger på rad den har feilet
	for {
		manuell := false
		select {
		case <-ctx.Done():
			return
		case manuell = <-a.oppdNa:
		case nr := <-a.installerNa:
			a.installerGodkjent(ctx, nr, false)
			continue
		case <-time.After(vent):
		}
		a.mu.Lock()
		sjekk := a.cfg.AutoOppdater // automatisk: se etter og installer signerte versjoner selv
		id := a.cfg.ID
		a.mu.Unlock()
		vent = tilNesteSjekk(id, time.Now()) // nye versjoner kommer ofte: se etter hver time, på et fast minutt per enhet
		m, err := hentManifest(ctx)
		if err != nil {
			a.settOppd(err.Error(), nil)
			continue
		}
		nr, _ := strconv.Atoi(versjonNr)
		switch {
		case m.Nr <= nr:
			a.settOppd("Du har nyeste versjon ("+versjon+").", nil)
		case !m.harFil(osNavn()):
			// Versjonen er ute, men ikke for dette systemet ennå. Det er ingen feil, så det varsles ikke (0.9.2).
			a.settOppd("Versjon "+m.Versjon+" kommer til maskinen din litt senere. Du trenger ikke gjøre noe.", nil)
		case m.Pause:
			a.settOppd("Ny versjon "+m.Versjon+" er satt på pause av starlink.iversenonline.no.", nil)
		case !manuell && !iUtrulling(id, m.Andel):
			// trinnvis utrulling: en liten del får den først, så en feil ikke rammer alle
			a.settOppd("Ny versjon "+m.Versjon+" rulles ut gradvis, og din maskin får den snart. Vil du ikke vente, trykk «Se etter oppdatering».", nil)
		case sjekk && iUtrulling(id, m.Andel) && !a.harSamtykke():
			vent = 10 * time.Minute // midt i veiviseren byttes ikke programmet ut: prøv igjen når brukeren er i gang
		case sjekk && !manuell && m.Nr == daarligVersjon(a.dir):
			// Denne versjonen kom ikke i gang her, og den forrige ble lagt tilbake (startvakt.go). Den hentes ikke på nytt
			// av seg selv. En nyere versjon installeres som vanlig.
			a.settOppd("Versjon "+m.Versjon+" kom ikke i gang på denne maskinen, så den forrige ble lagt tilbake. Neste versjon installeres av seg selv, og denne prøves igjen om en uke.", m)
		case sjekk && !manuell && m.Nr == feiletNr && time.Since(feiletTid) < oppdPause(feil):
			// Samme versjon har feilet flere ganger (for eksempel stoppet av antivirus). Fila hentes ikke på nytt hver time.
			a.settOppd("Ny versjon "+m.Versjon+" lot seg ikke installere automatisk. Programmet prøver igjen senere. Du kan også trykke «Oppdater nå».", m)
			a.oppdFeilet()
			a.paaminnOmOppdatering(m)
		case sjekk && iUtrulling(id, m.Andel):
			log.Println("Ny versjon finnes:", m.Versjon, "– installeres automatisk.")
			a.settOppd("Ny versjon "+m.Versjon+" installeres automatisk …", m)
			if !a.installerGodkjent(ctx, m.Nr, true) {
				if feiletNr != m.Nr {
					feil = 0
				}
				feil++
				feiletNr, feiletTid = m.Nr, time.Now()
				vent = min(vent, oppdPause(feil))
			}
		default:
			a.settOppd("Ny versjon "+m.Versjon+" er klar. Les hva som er nytt, og trykk «Oppdater nå» hvis du vil oppdatere.", m)
			if !manuell { // den som nettopp trykket på knappen, ser det i oversikten
				a.paaminnOmOppdatering(m)
			}
			log.Println("Ny versjon finnes:", m.Versjon)
		}
	}
}

// oppdPause er ventetiden etter at automatisk installering har feilet. De første gangene er grunnen som regel nettet,
// eller at fila ble lagt ut akkurat da, og da hjelper det å prøve igjen snart (0.9.1). Før var det alltid 12 timer.
func oppdPause(feil int) time.Duration {
	switch {
	case feil <= 1:
		return 15 * time.Minute
	case feil == 2:
		return time.Hour
	}
	return 12 * time.Hour
}

// installerGodkjent kjører når brukeren har trykket «Installer» for nøyaktig dette versjonsnummeret, eller når
// brukeren har valgt automatisk oppdatering (auto). Manifestet hentes og sjekkes på nytt hver gang.
// Svaret er usant når installeringen ikke lot seg gjennomføre.
func (a *App) installerGodkjent(ctx context.Context, godkjentNr int, auto bool) bool {
	m, err := hentManifest(ctx)
	if err != nil {
		a.settOppd(err.Error(), nil)
		return false
	}
	nr, _ := strconv.Atoi(versjonNr)
	if m.Nr != godkjentNr || m.Nr <= nr || m.Pause {
		a.settOppd("Versjonen du godkjente, er ikke lenger tilgjengelig. Ingenting er installert.", nil)
		return false
	}
	a.settOppd("Laster ned "+m.Versjon+" …", m)
	selvtestTving.Store(!auto)
	if err := installer(ctx, m); err != nil {
		log.Println("Oppdatering:", err)
		if errors.Is(err, errServerfil) { // feilen ligger hos oss: da skal ingen sendes ut for å laste ned for hånd
			a.settOppd("Den nye versjonen lot seg ikke hente riktig fra serveren. Ikke last ned noe for hånd nå. Programmet prøver igjen av seg selv, og versjonen du har, kjører videre.", m)
			a.oppdFeilet()
			a.mu.Lock()
			a.status.OppdServer = true
			a.mu.Unlock()
			return false
		}
		a.settOppd("Oppdateringen feilet: "+err.Error()+". Versjonen du har, kjører videre.", m)
		a.oppdFeilet()
		return false
	}
	if auto {
		log.Println("Automatisk oppdatering til", m.Versjon, "– starter på nytt.")
	} else {
		log.Println("Brukeren godkjente oppdatering til", m.Versjon, "– starter på nytt.")
	}
	a.lagre()
	startPaaNytt()
	a.avslutt()
	return true
}

func (a *App) settOppd(t string, m *manifest) {
	a.mu.Lock()
	a.status.OppdTekst = t
	a.status.NyVersjon, a.status.NyNr, a.status.Nytt = "", 0, ""
	a.status.OppdFeil, a.status.OppdServer = false, false
	if m != nil {
		a.status.NyVersjon, a.status.NyNr = m.Versjon, m.Nr
		a.status.Nytt = m.Nytt
		if len(a.status.Nytt) > 800 {
			a.status.Nytt = strings.ToValidUTF8(a.status.Nytt[:800], "")
		}
	}
	a.mu.Unlock()
}

// oppdFeilet merker at installeringen ikke gikk, så oversikten kan vise hvordan man laster ned for hånd.
func (a *App) oppdFeilet() {
	a.mu.Lock()
	a.status.OppdFeil = true
	a.mu.Unlock()
}

// tilNesteSjekk gir ventetiden til neste timesjekk: hver enhet har sitt faste minutt (2 til 57) i timen, så ikke alle
// spør mottaket samtidig. Ventetiden er aldri under to minutter.
func tilNesteSjekk(id string, na time.Time) time.Duration {
	h := sha256.Sum256([]byte("oppdater|" + id))
	minutt := 2 + int(binary.BigEndian.Uint16(h[:2])%56)
	neste := na.Truncate(time.Hour).Add(time.Duration(minutt) * time.Minute)
	if neste.Sub(na) < 2*time.Minute {
		neste = neste.Add(time.Hour)
	}
	return neste.Sub(na)
}

// iUtrulling: hver enhet har et fast tall fra 0 til 99. Andel 10 gir de 10 % med lavest tall.
func iUtrulling(id string, andel int) bool {
	h := sha256.Sum256([]byte("utrulling|" + id))
	return int(binary.BigEndian.Uint16(h[:2])%100) < andel
}

func hent(ctx context.Context, url string, maks int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon)
	req.Header.Set("Cache-Control", "no-cache")
	res, err := oppdKlient.Do(req)
	if err != nil {
		return nil, errors.New("fikk ikke kontakt med starlink.iversenonline.no")
	}
	defer res.Body.Close()
	sjekkKlokke(res.Header.Get("Date"), time.Now())
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("serveren svarte %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maks+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maks {
		return nil, errors.New("fila er for stor")
	}
	return b, nil
}

// Programfila er på rundt 15 MB. På en treg linje tar det minutter, så nedlastingen har ingen kort frist slik de små
// forespørslene har. Den gis opp først når det ikke har kommet noe på filStille, eller etter filFrist i alt.
var (
	filKlient = &http.Client{Transport: sendKlient.Transport, CheckRedirect: sendKlient.CheckRedirect}
	filStille = 45 * time.Second
	filFrist  = 30 * time.Minute
)

func hentFil(ctx context.Context, url string, str int64) ([]byte, error) {
	c, stopp := context.WithTimeout(ctx, filFrist)
	defer stopp()
	vakt := time.AfterFunc(filStille, stopp)
	defer vakt.Stop()
	req, err := http.NewRequestWithContext(c, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon)
	req.Header.Set("Cache-Control", "no-cache")
	res, err := filKlient.Do(req)
	if err != nil {
		return nil, errors.New("fikk ikke kontakt med starlink.iversenonline.no")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("serveren svarte %d", res.StatusCode)
	}
	b := bytes.NewBuffer(make([]byte, 0, str+1))
	del := make([]byte, 64<<10)
	for {
		n, err := res.Body.Read(del)
		if n > 0 {
			vakt.Reset(filStille)
			b.Write(del[:n])
			if int64(b.Len()) > str {
				return nil, errors.New("fila er større enn den skal være")
			}
		}
		if err == io.EOF {
			return b.Bytes(), nil
		}
		if err != nil {
			return nil, fmt.Errorf("nedlastingen stoppet etter %.1f av %.1f MB", float64(b.Len())/1e6, float64(str)/1e6)
		}
	}
}

func hentManifest(ctx context.Context) (*manifest, error) {
	pub, err := hex.DecodeString(offentligNokkel)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("programmet mangler signeringsnøkkel, så det kan ikke oppdatere seg selv")
	}
	// Hentes gjennom mottaket, som teller starter (uten ID). Svarer det ikke, hentes fila direkte. Signaturen
	// sjekkes uansett under, så det spiller ingen rolle hvilken vei innholdet kom.
	raw, err := hent(ctx, nettsted+"/vakt.php?siste=1", 16<<10)
	if err != nil || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{\"app\"")) {
		raw, err = hent(ctx, oppdAdresse+"latest.json", 16<<10)
	}
	if err != nil {
		return nil, err
	}
	sigHex, err := hent(ctx, oppdAdresse+"latest.sig", 1024)
	if err != nil {
		return nil, err
	}
	return sjekkManifest(ed25519.PublicKey(pub), raw, sigHex)
}

// sjekkManifest er selve kontrollen av en hentet versjonsfil: signatur, riktig program, utløp og at den ikke er
// eldre enn en vi alt har sett. Skilt ut fra hentingen så hver avvisning kan prøves i testene (0.9.3).
func sjekkManifest(pub ed25519.PublicKey, raw, sigHex []byte) (*manifest, error) {
	sig, err := hex.DecodeString(strings.TrimSpace(string(sigHex)))
	if err != nil || !ed25519.Verify(pub, raw, sig) {
		return nil, errors.New("signaturen på oppdateringen stemmer ikke. Den blir ikke installert")
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil || m.App != "starlink-vakt" {
		return nil, errors.New("ugyldig oppdateringsfil")
	}
	ut, err := time.Parse(time.RFC3339, m.Utloper)
	if err != nil || time.Now().After(ut) {
		return nil, errors.New("oppdateringsfila er utløpt")
	}
	if !nyesteManifest(m.Utgitt) {
		return nil, errors.New("oppdateringsfila er eldre enn en vi alt har sett. Den blir ikke brukt")
	}
	return &m, nil
}

// manifestFil er der programmet husker tidspunktet på det nyeste signerte manifestet det har sett. Da kan ikke
// noen som styrer serveren, legge tilbake et eldre signert manifest (for eksempel for å oppheve en pause).
var manifestFil string

func nyesteManifest(utgitt string) bool {
	t, err := time.Parse(time.RFC3339, utgitt)
	if err != nil || t.After(time.Now().Add(48*time.Hour)) {
		return false
	}
	if manifestFil == "" {
		return true
	}
	if b, err := os.ReadFile(manifestFil); err == nil {
		if sett, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b))); err == nil {
			if t.Before(sett) {
				return false
			}
			if t.Equal(sett) {
				return true
			}
		}
	}
	skrivTrygt(manifestFil, []byte(t.UTC().Format(time.RFC3339)))
	return true
}

func installer(ctx context.Context, m *manifest) error {
	if iButikk() {
		return errors.New("Microsoft Store oppdaterer programmet")
	}
	f, ok := m.Filer[osNavn()]
	if !ok {
		return errors.New("ingen fil for " + osNavn())
	}
	if f.Str <= 0 || f.Str > maksFil || strings.ContainsAny(f.Navn, `/\:`) || strings.Contains(f.Navn, "..") {
		return errors.New("ugyldig fil i manifestet")
	}
	b, err := hentFil(ctx, oppdAdresse+f.Navn, f.Str)
	if err != nil {
		return fmt.Errorf("%w: %v", errServerfil, err)
	}
	sum := sha256.Sum256(b)
	if int64(len(b)) != f.Str || !strings.EqualFold(hex.EncodeToString(sum[:]), f.SHA256) {
		return fmt.Errorf("%w: fila stemmer ikke med signaturen", errServerfil)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := proevNyVersjon(ctx, exe, b, m.Nr); err != nil {
		return err
	}
	return byttFil(exe, b)
}

// kjorSelvtest kjøres av en nedlastet versjon før den får erstatte den som kjører. Den sjekker at
// programmet starter, at oversikten og signeringsnøkkelen er med, og skriver versjonsnummeret.
// Den rører ikke data, nett eller innstillinger.
func kjorSelvtest() int {
	if pub, err := hex.DecodeString(offentligNokkel); err != nil || len(pub) != ed25519.PublicKeySize {
		return 2
	}
	if b, err := webFiler.ReadFile("web/index.html"); err != nil || len(b) < 1000 {
		return 3
	}
	if _, err := webFiler.ReadFile("web/app.js"); err != nil {
		return 4
	}
	if os.Getenv("STARLINK_VAKT_TVING") == "" && selvtestSperret() { // «Oppdater nå» fra brukeren går likevel
		return 5
	}
	fmt.Println("starlink-vakt selvtest ok nr=" + versjonNr)
	return 0
}

// errServerfil: fila kom ikke riktig fram fra serveren (nedlasting, størrelse eller kontrollsum).
var errServerfil = errors.New("fila fra serveren")

// selvtestTving: brukeren har selv bedt om installeringen. Da prøves også en versjon som ble rullet tilbake.
var selvtestTving atomic.Bool

// proevNyVersjon skriver den nye fila ved siden av den gamle og kjører selvtesten. Starter den ikke, eller
// melder den et annet versjonsnummer enn manifestet, blir den ikke installert, og den gamle kjører videre.
func proevNyVersjon(ctx context.Context, exe string, b []byte, nr int) error {
	test := exe + ".test"
	if runtime.GOOS == "windows" {
		test = strings.TrimSuffix(exe, ".exe") + ".test.exe"
	}
	defer os.Remove(test) // også når skrivingen feiler: en full disk etterlater en halv fil
	if err := os.WriteFile(test, b, 0o755); err != nil {
		return err
	}
	if err := sjekkUtgiver(exe, test); err != nil { // før den nye fila får kjøre
		return err
	}
	c, stopp := context.WithTimeout(ctx, 30*time.Second)
	defer stopp()
	kmd := exec.CommandContext(c, test, "-selvtest")
	if selvtestTving.Load() {
		kmd.Env = append(os.Environ(), "STARLINK_VAKT_TVING=1")
	}
	ut, err := kmd.Output()
	if err != nil {
		return errors.New("den nye versjonen startet ikke på denne maskinen")
	}
	if strings.TrimSpace(string(ut)) != "starlink-vakt selvtest ok nr="+strconv.Itoa(nr) {
		return errors.New("den nye versjonen meldte feil versjonsnummer")
	}
	return nil
}
