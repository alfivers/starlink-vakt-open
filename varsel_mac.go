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

func macVarsel(tittel, tekst string) {
	c, stopp := context.WithTimeout(context.Background(), 15*time.Second)
	defer stopp()
	exec.CommandContext(c, "/usr/bin/osascript",
		"-e", "on run argv",
		"-e", `display notification (item 2 of argv) with title (item 1 of argv)`,
		"-e", "end run", tittel, tekst).Run()
}

// På Windows sier ikonet ved klokka fra om ny versjon. På Mac kommer det som et vanlig varsel.
func sierFraNyVersjon(versjon string) {
	go macVarsel("Ny versjon tilgjengelig", "Starlink-vakt "+versjon+" er klar. Åpne oversikten og trykk «Oppdater nå».")
}

func macVarsler(ctx context.Context, a *App) {
	for {
		select {
		case <-ctx.Done():
			return
		case v := <-varslene.ko:
			macVarsel(v.Tittel, v.Tekst)
		}
	}
}
