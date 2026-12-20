package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"
)

var skrivLaas sync.Mutex

// skrivTrygt skriver hele filen på nytt uten at den kan bli halvferdig: først til en midlertidig fil som tvinges
// ned på disken, så byttes den inn. Går strømmen midt i, står den forrige utgaven der fortsatt.
func skrivTrygt(p string, b []byte) error {
	skrivLaas.Lock()
	defer skrivLaas.Unlock()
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
