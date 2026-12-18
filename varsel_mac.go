//go:build darwin

package main

import (
	"context"
	"fmt"
	"os/exec"
	"time"
)

// Varsler på Mac: når linja faller ut og når den er tilbake, som et vanlig varsel fra macOS. Det brukes bare det som
// følger med systemet (osascript). Teksten sendes som argument, aldri som en del av skriptet. Samme valg som på
// Windows: varselet kan slås av med innstillingen «varsel_av», og det varsles aldri i første runde etter start.

var macAarsak = map[string]string{
	"hindring": "noe sto i veien mellom antennen og satellittene",
	"nett":     "feil i Starlink-nettet",
	"antenne":  "antennen selv",
	"lokal":    "hjemmenettet (ruter, kabel eller Wi-Fi)",
	"ute":      "utenfor huset",
}

func macVarighet(sek int) string {
	switch {
	case sek < 60:
		return fmt.Sprintf("%d sekunder", sek)
	case sek < 3600:
		return fmt.Sprintf("%d min %d sek", sek/60, sek%60)
	}
	return fmt.Sprintf("%d t %d min", sek/3600, sek%3600/60)
}

func macVarsel(tittel, tekst string) {
	c, stopp := context.WithTimeout(context.Background(), 15*time.Second)
	defer stopp()
	exec.CommandContext(c, "/usr/bin/osascript",
		"-e", "on run argv",
		"-e", `display notification (item 2 of argv) with title (item 1 of argv)`,
		"-e", "end run", tittel, tekst).Run()
}

func macVarsler(ctx context.Context, a *App) {
	var varBrudd, forste = false, true
	var bruddFra int64
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		if !a.godtatt() {
			continue
		}
		n := a.maal.naa()
		a.mu.Lock()
		varsel := !a.cfg.VarselAv
		a.mu.Unlock()
		if !forste && varsel {
			if n.Brudd && !varBrudd {
				tekst := "Ingen svar fra nettet siden kl. " + time.Unix(n.BruddFra, 0).Format("15:04:05") + "."
				if t := macAarsak[n.Aarsak]; t != "" {
					tekst += " Ser ut til å være " + t + "."
				}
				macVarsel("Linja falt ut", tekst)
			} else if !n.Brudd && varBrudd {
				tekst := "Linja svarer igjen."
				if bb := a.lager.alleBrudd(bruddFra - 5); len(bb) > 0 {
					b := bb[len(bb)-1]
					tekst = "Borte i " + macVarighet(b.D) + "."
					if t := macAarsak[b.K]; t != "" {
						tekst += " Årsak: " + t + "."
					}
				}
				macVarsel("Linja er tilbake", tekst)
			}
		}
		if n.Brudd && !varBrudd {
			bruddFra = n.BruddFra
		}
		varBrudd, forste = n.Brudd, false
	}
}
