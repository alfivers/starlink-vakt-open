//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// På Linux byttes fila i ett trekk (rename). En kopi av den gamle beholdes som .old til neste oppstart.
func byttFil(exe string, b []byte) error {
	ny := exe + ".new"
	// Skrives helt ned på disken før byttet, så et strømbrudd midt i ikke etterlater en halv programfil.
	f, err := os.OpenFile(ny, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if err2 := f.Close(); err == nil {
		err = err2
	}
	if err != nil {
		os.Remove(ny)
		return err
	}
	if gammel, err := os.ReadFile(exe); err == nil {
		os.WriteFile(exe+".old", gammel, 0o755)
	}
	if err := os.Rename(ny, exe); err != nil {
		return err
	}
	if d, err := os.Open(filepath.Dir(exe)); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

// rullTilbake legger den forrige programfila tilbake, i ett trekk.
func rullTilbake(exe string) error {
	return os.Rename(exe+".old", exe)
}

func ryddGammel() {
	if exe, err := os.Executable(); err == nil {
		os.Remove(exe + ".new")
	}
}

// Kjører vi som systemd-tjeneste, starter systemd oss på nytt (Restart=always). Ellers startes
// den nye versjonen i samme prosess.
func startPaaNytt() {
	if erTjeneste() {
		return
	}
	startIgjen.Store(true)
}

// startIgjen settes når en ny versjon er lagt på plass. Byttet til den nye skjer i etterAvslutt, helt til slutt.
// Før ble den nye startet samtidig som programmet avsluttet. Vant avslutningen, ble programmet borte, og på Mac
// kom det ikke tilbake før neste pålogging (rettet i 0.9.2).
var startIgjen atomic.Bool

// etterAvslutt kalles sist i main, når alt er lagret og stoppet.
func etterAvslutt() {
	if !startIgjen.Load() {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	args := []string{exe}
	for _, a := range os.Args[1:] {
		if a != "-ikke-aapne" {
			args = append(args, a)
		}
	}
	syscall.Exec(exe, append(args, "-ikke-aapne"), os.Environ())
}

// erTjeneste sier om programmet kjører som sin egen systemd-tjeneste. INVOCATION_ID alene er ikke nok: programmer
// startet fra en terminal eller et menyikon kan arve den fra skrivebordet.
func erTjeneste() bool {
	if os.Getenv("INVOCATION_ID") == "" {
		return false
	}
	b, err := os.ReadFile("/proc/self/cgroup")
	return err != nil || strings.Contains(string(b), "starlink-vakt.service")
}

// stoppTjeneste ber systemd om å stoppe tjenesten. Ellers starter systemd programmet igjen ti sekunder etter at
// brukeren har trykket «Avslutt» (Restart=always).
func stoppTjeneste() {
	if runtime.GOOS == "linux" && erTjeneste() {
		exec.Command("systemctl", "--user", "stop", "--no-block", "starlink-vakt.service").Run()
	}
}

// aapneNettleser viser oversikten i et eget vindu uten adresselinje når maskinen har Chrome, Edge eller en annen
// nettleser som kan det. Safari og Firefox kan ikke, og da åpnes en vanlig fane.
func aapneNettleser(url string) {
	if !appVindu(url) {
		aapneLenke(url)
	}
}

func appVindu(url string) bool {
	arg := []string{"--app=" + url, "--window-size=1280,900", "--no-first-run"}
	if runtime.GOOS == "darwin" {
		hjem, _ := os.UserHomeDir()
		if app := macNettleser([]string{"/Applications", filepath.Join(hjem, "Applications")}); app != "" {
			return startOgVent(exec.Command("open", append([]string{"-na", app, "--args"}, arg...)...), 2*time.Second)
		}
		return false
	}
	if !harSkjerm() {
		return false
	}
	navn := linuxNettlesere
	hjem, _ := os.UserHomeDir()
	for _, m := range []string{"/var/lib/flatpak", filepath.Join(hjem, ".local/share/flatpak")} {
		for _, n := range flatpakNettlesere {
			navn = append(navn, filepath.Join(m, "exports/bin", n))
		}
	}
	for _, navn := range navn {
		if fil, err := exec.LookPath(navn); err == nil {
			c := exec.Command(fil, arg...)
			c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // vinduet skal leve videre når ikonet er ferdig
			if c.Start() == nil {
				go c.Wait()
				return true
			}
		}
	}
	return false
}

// startOgVent starter en kommando og sier om den gikk bra. Svarer den ikke innen fristen, får den gjøre seg ferdig alene:
// på en treg Mac kan «open» vente lenge på nettleseren, og da ble den ekstra kopien av programmet stående (0.9.10).
func startOgVent(c *exec.Cmd, frist time.Duration) bool {
	if c.Start() != nil {
		return false
	}
	ferdig := make(chan error, 1)
	go func() { ferdig <- c.Wait() }()
	select {
	case err := <-ferdig:
		return err == nil
	case <-time.After(frist):
		return true
	}
}

var linuxNettlesere = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "microsoft-edge-stable", "brave-browser", "vivaldi", "vivaldi-stable", "brave"}

var flatpakNettlesere = []string{"com.google.Chrome", "org.chromium.Chromium", "com.microsoft.Edge", "com.brave.Browser", "com.vivaldi.Vivaldi"}

// macNettleser gir den første nettleseren som kan vise et eget vindu, eller tom tekst.
func macNettleser(mapper []string) string {
	for _, navn := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium", "Vivaldi"} {
		for _, m := range mapper {
			sti := filepath.Join(m, navn+".app")
			if st, err := os.Stat(sti); err == nil && st.IsDir() {
				return sti
			}
		}
	}
	return ""
}

func harSkjerm() bool { return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" }

// aapneLenke bruker den nettleseren brukeren selv har valgt som standard.
func aapneLenke(url string) {
	if runtime.GOOS == "darwin" {
		exec.Command("open", url).Start()
		return
	}
	if harSkjerm() {
		exec.Command("xdg-open", url).Start()
	}
}
