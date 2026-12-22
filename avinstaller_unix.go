//go:build !windows && !darwin

package main

// Avinstallering på Linux og Raspberry Pi: tjenesten, programfila og (hvis brukeren vil) målingene.

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	settAutostart(false)
	fjernIkon()
	exec.Command("systemctl", "--user", "daemon-reload").Run()
	if err := fjernFiler(exe, strings.EqualFold(strings.TrimSpace(svar), "j")); err != nil {
		fmt.Println("Tjenesten er fjernet, men ikke alle filene:", err)
		return 1, true
	}
	fmt.Println("Starlink-vakt er fjernet. Det som alt er sendt til nettstedet, sletter du fra programmet før avinstallering.")
	return 0, true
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
