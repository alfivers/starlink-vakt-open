package main

// Krasjrapport (0.8.1): stopper programmet på grunn av en feil, skriver Go hvor i koden det skjedde til data/krasj.txt.
// Ved neste start får brukeren se teksten og velger selv om den skal sendes. Ingenting sendes av seg selv.

import (
	"encoding/json"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"time"
)

const krasjMaks = 3800 // tegn. Mottaket tar imot 4000

var (
	krasjIP  = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b|\b[0-9a-fA-F]{1,4}(:[0-9a-fA-F]{0,4}){3,7}`)
	krasjHex = regexp.MustCompile(`\b[0-9a-fA-F]{32,}\b`)
	krasjPek = regexp.MustCompile(`0x[0-9a-fA-F]+`)
	krasjArg = regexp.MustCompile(`\([^()]*0x…[^()]*\)$`)
)

func krasjRapportFil(dir string) string { return filepath.Join(dir, "krasj-rapport.txt") }

// startKrasjvakt tar vare på rapporten fra forrige gang, og ber Go skrive en ny hvis programmet stopper av en feil.
func (a *App) startKrasjvakt() {
	dir := a.dir
	p := filepath.Join(dir, "krasj.txt")
	if b, err := os.ReadFile(p); err == nil && len(b) < 4<<20 {
		naar := time.Now()
		if st, err := os.Stat(p); err == nil {
			naar = st.ModTime()
		}
		if t := rensKrasj(string(b), naar, krasjPersonlig()); t != "" {
			skrivTrygt(krasjRapportFil(dir), []byte(t))
			a.startLogg = append(a.startLogg, Hendelse{T: naar.Unix(), Gruppe: "program", Tittel: "Programmet stoppet av en feil", Tekst: "På hovedsiden kan du se rapporten og velge om den skal sendes."})
		}
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return
	}
	f.WriteString("Starlink-vakt " + versjon + " (" + osNavn() + ")\n")
	debug.SetCrashOutput(f, debug.CrashOptions{})
	f.Close()
}

func krasjPersonlig() []string {
	var ut []string
	if h, err := os.UserHomeDir(); err == nil {
		ut = append(ut, h, filepath.ToSlash(h))
	}
	if n, err := os.Hostname(); err == nil {
		ut = append(ut, n)
	}
	if u, err := user.Current(); err == nil {
		n := u.Username
		ut = append(ut, n, n[strings.LastIndexAny(n, `\/`)+1:], u.Name)
	}
	return ut
}

// rensKrasj beholder feilen og stedet i koden, og tar bort adresser, nøkler, brukernavn og alt fra minnet.
func rensKrasj(b string, naar time.Time, personlig []string) string {
	i := strings.Index(b, "goroutine ")
	if i < 0 {
		return "" // bare topplinja: programmet ble avsluttet på vanlig måte
	}
	hode, _, _ := strings.Cut(b, "\n")
	feil := b[strings.Index(b, "\n")+1 : i]
	stakk, _, _ := strings.Cut(b[i:], "\n\n") // den første tråden er den som feilet
	t := feil + stakk
	for _, p := range personlig {
		if len(p) > 2 {
			t = strings.ReplaceAll(t, p, "[fjernet]")
		}
	}
	t = krasjHex.ReplaceAllString(krasjIP.ReplaceAllString(t, "[adresse]"), "[fjernet]")
	var l []string
	for _, x := range strings.Split(krasjPek.ReplaceAllString(t, "0x…"), "\n") {
		l = append(l, krasjArg.ReplaceAllString(x, "(…)"))
	}
	r := []rune(hode + "\nStoppet " + naar.Format("2006-01-02 15:04") + "\n\n" + strings.TrimSpace(strings.Join(l, "\n")))
	return string(r[:min(len(r), krasjMaks)])
}

func lesKrasj(dir string) string {
	b, err := os.ReadFile(krasjRapportFil(dir))
	if err != nil || len(b) > 4*krasjMaks {
		return ""
	}
	return string(b)
}

func (a *App) apiKrasj(w http.ResponseWriter, _ *http.Request) {
	svarJSON(w, map[string]any{"tekst": lesKrasj(a.dir)})
}

// apiKrasjSvar: brukeren har sett rapporten og trykket «Send» eller «Slett». Det er teksten på disken som sendes.
func (a *App) apiKrasjSvar(w http.ResponseWriter, r *http.Request, b []byte) {
	var in struct {
		Send bool `json:"send"`
	}
	t := lesKrasj(a.dir)
	if json.Unmarshal(b, &in) != nil || t == "" {
		svarJSON(w, map[string]any{"ok": false, "why": "Det er ingen rapport å sende."})
		return
	}
	if in.Send {
		if ok, why := a.sendMelding(r.Context(), "Krasjrapport fra programmet. Sendt av brukeren.", "", t); !ok {
			svarJSON(w, map[string]any{"ok": false, "why": why})
			return
		}
	}
	os.Remove(krasjRapportFil(a.dir))
	svarJSON(w, map[string]any{"ok": true})
}
