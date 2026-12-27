package main

// Oppstartsvakt (0.9.4): sikkerhetsnettet etter en oppdatering.
//
// En ny versjon prøves før den installeres (selvtesten i oppdater.go), men den kan likevel svikte på akkurat
// denne maskinen når den skal kjøre for alvor. Da skal ikke brukeren sitte igjen med et program som ikke starter.
//   - Hver oppstart telles. Har programmet gått i to minutter, regnes oppstarten som vellykket, og telleren nullstilles.
//   - Fire oppstarter på et kvarter uten at noen av dem varte i to minutter, er en feil.
//   - Har versjonen aldri gått i to minutter, og den forrige programfila ligger der ennå, legges den forrige tilbake.
//     Versjonen som sviktet, huskes og installeres ikke automatisk igjen. En nyere versjon installeres som vanlig.
//   - Ellers (versjonen har virket før, eller den forrige fila er borte) ses det etter en nyere versjon med en gang,
//     før resten av programmet starter. Slik kan en rettelse nå fram også til et program som ikke kommer i gang.
//     Det gjøres høyst hver sjette time, og bare når brukeren har automatisk oppdatering på.
//
// Alt som installeres her, går gjennom de samme kontrollene som ellers: signert manifest, riktig fil, samme utgiver
// og selvtest. Vakten rører ikke målinger eller innstillinger.

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"
)

const (
	startFrisk    = 2 * time.Minute // så lenge må programmet gå før oppstarten regnes som vellykket
	startVindu    = 15 * 60         // sekunder: oppstartene telles innenfor dette tidsrommet
	startMaks     = 4               // så mange mislykkede oppstarter på rad er en feil
	startNodPause = 6 * 3600        // sekunder mellom hver gang det ses etter en rettelse ved oppstart
	startDaarlig  = 7 * 24 * 3600   // sekunder en tilbakerullet versjon holdes unna; så får den prøve igjen
)

// startTilstand er det vakten husker mellom oppstartene (start.json i datamappen).
type startTilstand struct {
	Nr      int   `json:"nr"`                // versjonen tellingen gjelder
	Forsok  int   `json:"forsok"`            // oppstarter som ikke har vart i to minutter
	Forste  int64 `json:"forste"`            // når den første av dem var
	Frisk   bool  `json:"frisk,omitempty"`   // versjonen har gått i to minutter minst én gang
	Daarlig int   `json:"daarlig,omitempty"` // versjonen som ble rullet tilbake, og som ikke installeres automatisk
	Nod     int64 `json:"nod,omitempty"`     // sist det ble sett etter en rettelse ved oppstart
	Tid     int64 `json:"tid,omitempty"`     // når Daarlig ble satt
}

// startSteg teller én oppstart av versjon nr og sier hva som skal gjøres: "" (ingenting), "rull" (legg den
// forrige versjonen tilbake) eller "nod" (se etter en nyere versjon nå). harGammel: den forrige programfila finnes.
func startSteg(s startTilstand, nr int, na int64, harGammel bool) (startTilstand, string) {
	if s.Nr != nr {
		s = startTilstand{Nr: nr, Daarlig: s.Daarlig, Tid: s.Tid, Nod: s.Nod}
	}
	if s.Forsok == 0 || na-s.Forste > startVindu || na < s.Forste {
		s.Forsok, s.Forste = 0, na
	}
	s.Forsok++
	if s.Forsok < startMaks {
		return s, ""
	}
	s.Forsok = 0
	if !s.Frisk && harGammel {
		s.Daarlig, s.Tid = nr, na
		return s, "rull"
	}
	if na-s.Nod >= startNodPause || na < s.Nod {
		s.Nod = na
		return s, "nod"
	}
	return s, ""
}

func startFil(dir string) string { return filepath.Join(dir, "start.json") }

func lesStart(dir string) (s startTilstand) {
	if b, err := os.ReadFile(startFil(dir)); err == nil && len(b) < 4096 {
		if json.Unmarshal(b, &s) != nil {
			s = startTilstand{}
		}
	}
	return s
}

func skrivStart(dir string, s startTilstand) {
	if b, err := json.Marshal(s); err == nil {
		skrivTrygt(startFil(dir), b)
	}
}

// daarligVersjon gir versjonen som ble rullet tilbake på denne maskinen den siste uka (0 = ingen).
func daarligVersjon(dir string) int {
	s := lesStart(dir)
	if d := time.Now().Unix() - s.Tid; d < 0 || d > startDaarlig {
		return 0
	}
	return s.Daarlig
}

// startDir er datamappen vakten teller i. Tom til startVakt har kjørt.
var startDir string

// startPent trekker tilbake tellingen av denne oppstarten. Brukes når programmet stopper av en grunn som ikke er
// en feil i versjonen: brukeren avsluttet det, eller porten var opptatt av en annen kopi.
// webOppe er sann når oversikten har startet.
var webOppe atomic.Bool

func startPent() {
	if startDir == "" {
		return
	}
	if s := lesStart(startDir); s.Forsok > 0 {
		s.Forsok--
		skrivStart(startDir, s)
	}
}

// gammelVirker prøver den forrige programfila før den legges tilbake. En halv eller ødelagt fil skal ikke på plass.
func gammelVirker(exe string) bool {
	c, stopp := context.WithTimeout(context.Background(), 30*time.Second)
	defer stopp()
	ut, err := exec.CommandContext(c, exe+".old", "-selvtest").Output()
	return err == nil && bytes.HasPrefix(bytes.TrimSpace(ut), []byte("starlink-vakt selvtest ok"))
}

// selvtestSperret sier om denne programfila er versjonen som nettopp ble rullet tilbake på maskinen. Da svarer
// selvtesten nei, så heller ikke en eldre versjon uten oppstartsvakt installerer den på nytt med en gang.
func selvtestSperret() bool {
	exe, err := os.Executable()
	nr, _ := strconv.Atoi(versjonNr)
	if err != nil || nr <= 0 {
		return false
	}
	dir := filepath.Join(filepath.Dir(exe), "data")
	if d := standardDatamappe(exe); d != "" {
		dir = d
	}
	return daarligVersjon(dir) == nr
}

// startVakt kjøres tidlig i oppstarten, før noe annet er satt i gang. Feiler noe her, starter programmet som vanlig.
func startVakt(dir string) {
	defer func() {
		if r := recover(); r != nil {
			log.Println("Oppstartsvakten:", r)
		}
	}()
	nr, _ := strconv.Atoi(versjonNr)
	if nr <= 0 || iButikk() { // i pakken fra Microsoft Store kan ingen fil byttes. Ellers: bygg uten versjonsnummer (utvikling og tester)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	startDir = dir
	manifestFil = filepath.Join(dir, "manifest-sett.txt") // vernet mot et gammelt manifest gjelder også her
	_, gErr := os.Stat(exe + ".old")
	s, hva := startSteg(lesStart(dir), nr, time.Now().Unix(), gErr == nil)
	skrivStart(dir, s)
	if hva == "rull" && !gammelVirker(exe) {
		log.Println("Den forrige versjonen lar seg ikke starte, så den legges ikke tilbake.")
		hva = "nod"
	}
	switch hva {
	case "rull":
		log.Println("Versjon", versjon, "kom ikke i gang på denne maskinen. Legger tilbake den forrige versjonen.")
		if err := rullTilbake(exe); err != nil {
			log.Println("Klarte ikke å legge tilbake den forrige versjonen:", err)
			return
		}
		startNyOgAvslutt()
	case "nod":
		log.Println("Programmet har ikke kommet i gang flere ganger på rad. Ser etter en nyere versjon.")
		if nodOppdatering(dir, nr, s.Daarlig) {
			startNyOgAvslutt()
		}
	}
	go func() { // to minutter uten krasj: oppstarten var vellykket
		time.Sleep(startFrisk)
		if !webOppe.Load() { // står og venter på en opptatt port: da vet vi ikke om versjonen virker
			return
		}
		f := lesStart(dir)
		if f.Nr == nr {
			f.Frisk, f.Forsok = true, 0
			skrivStart(dir, f)
		}
	}()
}

// nodOppdatering installerer en nyere versjon hvis det finnes en, og brukeren har automatisk oppdatering på.
// Trinnvis utrulling ses det bort fra: programmet virker ikke, så det har ingenting å vente på. Pausen respekteres.
func nodOppdatering(dir string, nr, daarlig int) bool {
	var c struct {
		Auto    bool   `json:"auto_oppdater"`
		Godtatt string `json:"godtatt"`
	}
	b, err := os.ReadFile(filepath.Join(dir, "innstillinger.json"))
	if err != nil || json.Unmarshal(b, &c) != nil || !c.Auto || c.Godtatt == "" {
		return false
	}
	kort, stoppKort := context.WithTimeout(context.Background(), 10*time.Second) // uten nett skal ikke oppstarten henge
	m, err := hentManifest(kort)
	stoppKort()
	if err != nil || m.Nr <= nr || m.Nr == daarlig || m.Pause || !m.harFil(osNavn()) {
		return false
	}
	ctx, stopp := context.WithTimeout(context.Background(), 8*time.Minute)
	defer stopp()
	if err := installer(ctx, m); err != nil {
		log.Println("Rettelsen lot seg ikke installere:", err)
		return false
	}
	log.Println("Installerte", m.Versjon, "fordi programmet ikke kom i gang. Starter på nytt.")
	return true
}

// startNyOgAvslutt starter programfila som nå ligger på plass, og avslutter denne.
func startNyOgAvslutt() {
	startPaaNytt()
	etterAvslutt()
	os.Exit(1) // som tjeneste er det systemd som starter oss igjen
}
