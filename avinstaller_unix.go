//go:build !windows && !darwin

package main

// Avinstallering på Linux og Raspberry Pi: tjenesten, programfila og (hvis brukeren vil) målingene.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func plattformFlagg(valg string) (int, bool) {
	if valg == "aapne" {
		return aapneApp(), true
	}
	if valg != "avinstaller" {
		return 0, false
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Println("Fant ikke programfila:", err)
		return 1, true
	}
	fmt.Print("Slette målingene og innstillingene på denne maskinen også? (j/N) ")
	svar, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	exec.Command("systemctl", "--user", "stop", "starlink-vakt.service").Run()
	if !stoppKjorende(lagretPort(filepath.Join(filepath.Dir(exe), "data"))) {
		fmt.Println("Programmet som kjører, lot seg ikke stoppe. Det blir borte når maskinen startes på nytt.")
	}
	settAutostart(false)
	fjernIkon()
	systemctl("daemon-reload")
	if err := fjernFiler(exe, strings.EqualFold(strings.TrimSpace(svar), "j")); err != nil {
		fmt.Println("Tjenesten er fjernet, men ikke alle filene:", err)
		return 1, true
	}
	fmt.Println("Starlink-vakt er fjernet. Det som alt er sendt til nettstedet, sletter du fra programmet før avinstallering.")
	return 0, true
}

// stoppKjorende ber en utgave som kjører uten systemd, om å avslutte, på samme måte som «Avslutt» i oversikten. Ellers
// målte og sendte den videre etter avinstalleringen.
func stoppKjorende(port int) bool {
	if !kjorerAllerede(port) {
		return true
	}
	adr := fmt.Sprintf("http://127.0.0.1:%d/api/", port)
	kl := &http.Client{Timeout: 5 * time.Second}
	res, err := kl.Get(adr + "status")
	if err != nil {
		return false
	}
	var s struct {
		Token string `json:"token"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&s)
	res.Body.Close()
	if err != nil || s.Token == "" {
		return false
	}
	req, _ := http.NewRequest("POST", adr+"avslutt", nil)
	req.Header.Set("X-Vakt", s.Token)
	if res, err = kl.Do(req); err != nil {
		return false
	}
	res.Body.Close()
	for range 40 {
		if !kjorerAllerede(port) {
			time.Sleep(2 * time.Second) // målingene som venter, skrives etter at oversikten er stengt
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}

// fjernFiler rører bare våre egne filer: programfila, kopien fra siste oppdatering og datamappen ved siden
// av (bare når den er vår). Mappen fjernes til slutt bare hvis den er tom.
func fjernFiler(exe string, slettData bool) error {
	if strings.HasPrefix(exe, "/usr/") {
		return fmt.Errorf("%s hører til pakken. Fjern den med: sudo apt remove starlink-vakt", exe)
	}
	if err := os.Remove(exe); err != nil {
		return err
	}
	os.Remove(exe + ".old")
	mappe := filepath.Dir(exe)
	data := filepath.Join(mappe, "data")
	if _, err := os.Stat(filepath.Join(data, "innstillinger.json")); err == nil && slettData {
		if err := os.RemoveAll(data); err != nil {
			return err
		}
	}
	os.Remove(mappe)
	return nil
}
