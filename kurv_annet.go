//go:build !windows && !darwin

package main

import "context"

// Ikon ved klokka og installasjon finnes bare på Windows. På Linux kjører programmet som tjeneste (systemd).
func kjorKurv(ctx context.Context, a *App, adr string) { linuxVarsler(ctx) }
func overlatTilInstallert(args []string) bool          { return false }
func sikreInstallasjon()                               { ordneIkon() }
func standardDatamappe(exe string) string              { return "" }
func ventPaaKurv()                                     {}
func visFeil(tekst string)                             {}

const kanSkjules = false // bare Windows har vinduet og ikonet ved klokka

func skjulVindu() bool   { return false }
func skjulMedMini() bool { return false }
func aapneMini() bool    { return false } // minivinduet åpnes av nettleseren
func visVindu() bool     { return false }
