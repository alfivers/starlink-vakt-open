//go:build !windows && !darwin

package main

import "context"

// Ikon ved klokka og installasjon finnes bare på Windows. På Linux kjører programmet som tjeneste (systemd).
func kjorKurv(ctx context.Context, a *App, adr string) { <-ctx.Done() }
func overlatTilInstallert(args []string) bool          { return false }
func sikreInstallasjon()                               {}
func plattformFlagg(valg string) (int, bool)           { return 0, false }
func standardDatamappe(exe string) string              { return "" }
func ventPaaKurv()                                     {}
func visFeil(tekst string)                             {}
