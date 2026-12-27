//go:build !windows && !darwin

package main

// Varsler på Linux med skrivebord: notify-send (libnotify), og en kort lyd hvis canberra-gtk-play finnes.
// Uten skjerm, som på en Raspberry Pi i et skap, finnes det ingen steder å vise dem, og de står bare i loggen.

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func linuxVarsel(tittel, tekst string, alvor, lyd bool) {
	c, stopp := context.WithTimeout(context.Background(), 15*time.Second)
	defer stopp()
	haster := "normal"
	if alvor {
		haster = "critical"
	}
	uten := strings.NewReplacer("<", "‹", ">", "›", "&", "+") // varselvisningen kan ellers tolke navn på enheter som formatering
	tittel, tekst = uten.Replace(tittel), uten.Replace(tekst)
	if exec.CommandContext(c, "notify-send", "-a", "Linjevakt", "-u", haster, "--", tittel, tekst).Run() == nil && lyd {
		exec.CommandContext(c, "canberra-gtk-play", "-i", "message-new-instant").Run()
	}
}

func linuxVarsler(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case v := <-varslene.ko:
			linuxVarsel(varselTegn(v)+" "+v.Tittel, v.skjermTekst(), v.Alvor, varselLyd(v))
		}
	}
}
