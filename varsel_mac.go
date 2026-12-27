//go:build darwin

package main

import (
	"context"
	"os/exec"
	"time"
)

// Varsler på Mac: som et vanlig varsel fra macOS. Det brukes bare det som følger med systemet (osascript).
// Teksten sendes som argument, aldri som en del av skriptet. Hva som varsles og hvor ofte, bestemmes i
// varsler.go, likt på alle systemer.

func macVarsel(tittel, tekst, lyd string) {
	c, stopp := context.WithTimeout(context.Background(), 15*time.Second)
	defer stopp()
	vis, arg := `display notification (item 2 of argv) with title (item 1 of argv)`, []string{tittel, tekst}
	if lyd != "" {
		vis, arg = vis+` sound name (item 3 of argv)`, append(arg, lyd)
	}
	exec.CommandContext(c, "/usr/bin/osascript", append([]string{"-e", "on run argv", "-e", vis, "-e", "end run"}, arg...)...).Run()
}

// macLyd gir hver type sin egen systemlyd (tom = uten lyd), så brudd og vær kan skilles uten å se.
func macLyd(v Varsel) string {
	if !varselLyd(v) {
		return ""
	}
	switch v.Type {
	case "brudd":
		return "Basso"
	case "tilbake":
		return "Glass"
	case "storm", "storm_naa":
		return "Sosumi"
	case "sno", "vind", "regn", "sol":
		return "Submarine"
	}
	return "Ping"
}

func macVarsler(ctx context.Context, a *App) {
	for {
		select {
		case <-ctx.Done():
			return
		case v := <-varslene.ko:
			macVarsel(varselTegn(v)+" "+v.Tittel, v.skjermTekst(), macLyd(v))
		}
	}
}
