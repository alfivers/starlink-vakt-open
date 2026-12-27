//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"syscall"
)

// På Windows kan ikke en kjørende .exe overskrives, men den kan få nytt navn. Den gamle blir hetende
// starlink-vakt.exe.old og slettes ved neste oppstart. Feiler byttet, settes den gamle tilbake.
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
	os.Remove(exe + ".old")
	if err := os.Rename(exe, exe+".old"); err != nil {
		os.Remove(ny)
		return err
	}
	if err := os.Rename(ny, exe); err != nil {
		os.Rename(exe+".old", exe)
		return err
	}
	return nil
}

// rullTilbake legger den forrige programfila tilbake. Den som kjører, kan ikke slettes, men den kan få nytt navn.
func rullTilbake(exe string) error {
	os.Remove(exe + ".bad")
	if err := os.Rename(exe, exe+".bad"); err != nil {
		return err
	}
	if err := os.Rename(exe+".old", exe); err != nil {
		os.Rename(exe+".bad", exe)
		return err
	}
	return nil
}

func ryddGammel() {
	if exe, err := os.Executable(); err == nil {
		os.Remove(exe + ".old")
		os.Remove(exe + ".bad")
		os.Remove(exe + ".new")
	}
}

func stoppTjeneste() {}

// startIgjen settes når en ny versjon er lagt på plass. Den startes først når denne har lagret alt (0.9.12). Før leste den
// nye filene mens den gamle fortsatt skrev, og de siste minuttene kunne gå tapt.
var startIgjen atomic.Bool

func startPaaNytt() { startIgjen.Store(true) }

// etterAvslutt kalles sist i main, når alt er lagret og stoppet.
func etterAvslutt() {
	if !startIgjen.Load() {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	args := append([]string{}, os.Args[1:]...)
	args = append(args, "-ikke-aapne")
	c := exec.Command(exe, args...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	c.SysProcAttr = &syscall.SysProcAttr{}
	c.Start()
}

// aapneNettleser viser oversikten i et eget vindu uten adresselinje (Edge følger med Windows 10 og 11), så det
// ser ut som et vanlig program. Finnes ikke Edge, åpnes standardnettleseren.
func aapneNettleser(url string) {
	if !edgeApp(url, "--window-size=1280,900") {
		aapneLenke(url)
	}
}

// edgeFil gir stien til Edge, eller tom tekst når den ikke er installert.
func edgeFil() string {
	for _, rot := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
		if rot == "" {
			continue
		}
		edge := filepath.Join(rot, "Microsoft", "Edge", "Application", "msedge.exe")
		if st, err := os.Stat(edge); err == nil && !st.IsDir() {
			return edge
		}
	}
	return ""
}

func edgeApp(url, storrelse string) bool {
	edge := edgeFil()
	return edge != "" && exec.Command(edge, "--app="+url, storrelse, "--no-first-run").Start() == nil
}

// aapneLenke bruker den nettleseren brukeren selv har valgt som standard.
func aapneLenke(url string) {
	exec.Command(sysFil("rundll32.exe"), "url.dll,FileProtocolHandler", url).Start()
}
