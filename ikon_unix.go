//go:build !windows && !darwin

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Ikonet i programmenyen på Linux. Pakken legger sitt eget ikon i /usr/share, men det følger ikke med når programmet
// oppdaterer seg selv. Derfor skriver programmet et eget i brukerens mappe. Det går foran pakkens, og åpner programmet
// i eget vindu. Uten skrivebord lages det ikke noe ikon.

const ikonFil = "starlink-vakt.desktop"

func brukerDeling() string {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return d
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "share")
}

func harSkrivebord() bool {
	for _, p := range []string{"/usr/share/applications/" + ikonFil, "/usr/share/xsessions", "/usr/share/wayland-sessions"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func ikonTekst(exe string) string {
	sti := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(exe)
	return "[Desktop Entry]\nType=Application\nName=Starlink-vakt\nComment=Følger med på Starlink-linja di\nExec=\"" + sti + "\" -aapne\n" +
		"Icon=starlink-vakt\nTerminal=false\nCategories=Network;Monitor;\nKeywords=starlink;ping;internett;\n"
}

func ordneIkon() {
	exe, err := os.Executable()
	hjem, err2 := os.UserHomeDir()
	if err != nil || err2 != nil || !strings.HasPrefix(exe, hjem+"/") || !harSkrivebord() {
		return
	}
	bilde, _ := webFiler.ReadFile("web/icon.svg")
	skrivIkon(brukerDeling(), exe, bilde)
}

func skrivIkon(deling, exe string, bilde []byte) {
	for fil, innhold := range map[string]string{
		filepath.Join(deling, "applications", ikonFil):                                     ikonTekst(exe),
		filepath.Join(deling, "icons", "hicolor", "scalable", "apps", "starlink-vakt.svg"): string(bilde),
	} {
		if b, err := os.ReadFile(fil); innhold == "" || err == nil && string(b) == innhold {
			continue
		}
		if os.MkdirAll(filepath.Dir(fil), 0o755) == nil {
			os.WriteFile(fil, []byte(innhold), 0o644)
		}
	}
}

func fjernIkon() {
	os.Remove(filepath.Join(brukerDeling(), "applications", ikonFil))
	os.Remove(filepath.Join(brukerDeling(), "icons", "hicolor", "scalable", "apps", "starlink-vakt.svg"))
}

// aapneApp er det ikonet gjør: starter programmet hvis det ikke går, og viser oversikten.
func aapneApp() int {
	exe, err := os.Executable()
	if err != nil {
		return 1
	}
	data := filepath.Join(filepath.Dir(exe), "data")
	port := lagretPort(data)
	if !kjorerAllerede(port) {
		if exec.Command("systemctl", "--user", "start", "starlink-vakt.service").Run() != nil {
			c := exec.Command(exe, "-ikke-aapne")
			c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			c.Start()
		}
		for i := 0; i < 60 && !kjorerAllerede(port); i++ {
			time.Sleep(250 * time.Millisecond)
		}
		if !kjorerAllerede(port) {
			tekst := "Programmet startet ikke. Se " + filepath.Join(data, "vakt.log")
			fmt.Println(tekst)
			exec.Command("notify-send", "Starlink-vakt", tekst).Run()
			return 1
		}
	}
	aapneNettleser(fmt.Sprintf("http://127.0.0.1:%d/", port))
	return 0
}

func lagretPort(data string) int {
	var c struct {
		Port int `json:"port"`
	}
	if b, err := os.ReadFile(filepath.Join(data, "innstillinger.json")); err == nil {
		json.Unmarshal(b, &c)
	}
	if c.Port > 0 {
		return c.Port
	}
	return standardPort
}
