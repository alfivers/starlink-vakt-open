package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Skrivefeil (full eller skrivebeskyttet disk) var tause: minuttet lå i minnet og forsvant ved omstart. Nå logges
// den første feilen hver time, og oversikten sier fra så lenge feilen er fersk.
var skriveFeilSist, skriveFeilLogget atomic.Int64

func meldSkrivefeil(p string, err error) {
	na := time.Now().Unix()
	skriveFeilSist.Store(na)
	if na-skriveFeilLogget.Load() >= 3600 {
		skriveFeilLogget.Store(na)
		log.Printf("Fikk ikke skrevet %s: %v. Er disken full eller skrivebeskyttet?", filepath.Base(p), err)
	}
}

// skrivefeilNaa: har en skriving feilet de siste ti minuttene?
func skrivefeilNaa() bool { return time.Now().Unix()-skriveFeilSist.Load() < 600 }

var (
	skrivLaas   sync.Mutex
	skrivStengt bool // brukeren har slettet alt: ingenting skal skrives igjen før programmet er avsluttet
)

// stengSkriving venter til det som skrives nå er ferdig, og stopper alt som kommer etter.
func stengSkriving(ja bool) {
	skrivLaas.Lock()
	skrivStengt = ja
	skrivLaas.Unlock()
}

// egneFiler er alt programmet lager i datamappen, utenom dagfilene i maal.
var egneFiler = map[string]bool{
	"adresse.json": true, "antenner.json": true, "brudd.jsonl": true, "enheter.json": true, "fart.jsonl": true, "forbruk.json": true, "hendelser.json": true, hendelseNyFil: true, "himmel.json": true, "innsikt.json": true, "jorda.json": true,
	"innstillinger.json": true, "innstillinger.json.bak": true, "kobletest.json": true, "krasj.txt": true, "krasj-rapport.txt": true, "krasj-sendt.txt": true,
	"landet.json": true, "manifest-sett.txt": true, "start.json": true, "meny.txt": true, "merker.json": true, "merknader.jsonl": true,
	"nettid.json": true, "oppsettkode.txt": true, "sendt.json": true, "slutt.txt": true, "strom.json": true, "vaer.jsonl": true, "vakt.log": true,
	"vakt.log.1": true, "varsler.json": true,
}

// ryddData sletter programmets egne filer i datamappen. Filer programmet ikke har laget, blir liggende.
func ryddData(dir string) {
	os.RemoveAll(filepath.Join(dir, "maal"))
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !e.IsDir() && egneFiler[strings.TrimSuffix(strings.TrimSuffix(e.Name(), ".tmp"), ".feil")] {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// skrivTrygt skriver hele filen på nytt uten at den kan bli halvferdig: først til en midlertidig fil som tvinges
// ned på disken, så byttes den inn. Går strømmen midt i, står den forrige utgaven der fortsatt.
func skrivTrygt(p string, b []byte) (err error) {
	skrivLaas.Lock()
	defer skrivLaas.Unlock()
	if skrivStengt {
		return errors.New("alt er slettet")
	}
	if ulest[p] {
		return errors.New("fila kunne ikke leses da programmet startet, og blir ikke skrevet over")
	}
	defer func() {
		if err != nil {
			meldSkrivefeil(p, err)
		}
	}()
	tmp := p + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp, p)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// lesDatafil leser en av programmets egne filer. Er den låst (virusprogram, sikkerhetskopi) eller svarer disken ikke, prøves det
// igjen i et par sekunder. Er den fortsatt låst, er innholdet trolig i orden: da får den ligge, og programmet skriver ikke til den
// før det er startet på nytt. Andre lesefeil legger den til side som .feil, så neste lagring ikke skriver over innholdet.
func lesDatafil(p string) ([]byte, error) {
	b, err := os.ReadFile(p)
	for i := 0; i < 5 && err != nil && !errors.Is(err, fs.ErrNotExist); i++ {
		time.Sleep(400 * time.Millisecond)
		b, err = os.ReadFile(p)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("Fikk ikke lest %s: %v", filepath.Base(p), err)
		if laastFil(err) {
			vern(p)
		} else {
			tilSide(p)
		}
	}
	return b, err
}

// laastFil: et annet program holder fila (Windows-feil 32 og 33). Mac og Linux har ikke slike låser.
func laastFil(err error) bool {
	var n syscall.Errno
	return runtime.GOOS == "windows" && errors.As(err, &n) && (n == 32 || n == 33)
}

// ulest er filene skrivTrygt ikke får røre før neste oppstart. Vernet av skrivLaas.
var ulest = map[string]bool{}

func vern(p string) {
	skrivLaas.Lock()
	ulest[p] = true
	skrivLaas.Unlock()
}

// tilSide tar vare på en fil som ikke kan brukes, under navnet .feil. En eldre slik fil erstattes.
func tilSide(p string) {
	os.Remove(p + ".feil")
	if err := os.Rename(p, p+".feil"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		vern(p) // lot den seg ikke flytte, skal den i alle fall ikke skrives over
	}
}

// lesJSON leser en datafil inn i v. En ødelagt fil legges til side i stedet for å bli skrevet over.
func lesJSON(p string, maks int, v any) bool {
	b, err := lesDatafil(p)
	if err != nil || len(b) >= maks {
		return false
	}
	if err := json.Unmarshal(b, v); err != nil {
		log.Printf("Filen %s er ødelagt og er lagt til side: %v", filepath.Base(p), err)
		tilSide(p)
		return false
	}
	return true
}

// lesOppsett ser i innstillingene til en annen kopi av programmet, uten å røre dem.
func lesOppsett(dir string) (c Config, ok bool) {
	for _, n := range []string{"innstillinger.json", "innstillinger.json.bak"} {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err == nil && json.Unmarshal(b, &c) == nil {
			return c, true
		}
	}
	return Config{}, false
}

// lesInnstillinger henter innstillingene. Er filen ødelagt (f.eks. etter strømbrudd), brukes reservekopien.
// Er begge ødelagt, starter programmet på nytt med tomme innstillinger i stedet for å nekte å starte.
func lesInnstillinger(dir string) (Config, bool) {
	p := filepath.Join(dir, "innstillinger.json")
	for _, n := range []string{p, p + ".bak"} {
		b, err := lesDatafil(n)
		if err != nil {
			continue
		}
		c := Config{FartHver: fartTre, AutoOppdater: true}
		if err = json.Unmarshal(b, &c); err == nil {
			return c, true
		}
		log.Println("Filen med innstillinger er ødelagt:", filepath.Base(n))
		tilSide(n)
	}
	return Config{}, false
}
