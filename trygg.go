package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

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
	"brudd.jsonl": true, "enheter.json": true, "fart.jsonl": true, "forbruk.json": true, "hendelser.json": true, "himmel.json": true, "innsikt.json": true, "jorda.json": true,
	"innstillinger.json": true, "innstillinger.json.bak": true, "kobletest.json": true, "krasj.txt": true, "krasj-rapport.txt": true,
	"landet.json": true, "manifest-sett.txt": true, "meny.txt": true, "merker.json": true, "merknader.jsonl": true,
	"nettid.json": true, "oppsettkode.txt": true, "sendt.json": true, "strom.json": true, "vaer.jsonl": true, "vakt.log": true,
	"vakt.log.1": true, "varsler.json": true,
}

// ryddData sletter programmets egne filer i datamappen. Filer programmet ikke har laget, blir liggende.
func ryddData(dir string) {
	os.RemoveAll(filepath.Join(dir, "maal"))
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !e.IsDir() && egneFiler[strings.TrimSuffix(e.Name(), ".tmp")] {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// skrivTrygt skriver hele filen på nytt uten at den kan bli halvferdig: først til en midlertidig fil som tvinges
// ned på disken, så byttes den inn. Går strømmen midt i, står den forrige utgaven der fortsatt.
func skrivTrygt(p string, b []byte) error {
	skrivLaas.Lock()
	defer skrivLaas.Unlock()
	if skrivStengt {
		return errors.New("alt er slettet")
	}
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

// lesInnstillinger henter innstillingene. Er filen ødelagt (f.eks. etter strømbrudd), brukes reservekopien.
// Er begge ødelagt, starter programmet på nytt med tomme innstillinger i stedet for å nekte å starte.
func lesInnstillinger(dir string) (Config, bool) {
	p := filepath.Join(dir, "innstillinger.json")
	for _, n := range []string{p, p + ".bak"} {
		b, err := os.ReadFile(n)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				log.Println("Innstillingene kunne ikke leses:", err)
			}
			continue
		}
		c := Config{FartHver: fartTre, AutoOppdater: true}
		if err = json.Unmarshal(b, &c); err == nil {
			return c, true
		}
		log.Println("Filen med innstillinger er ødelagt:", filepath.Base(n))
	}
	return Config{}, false
}
