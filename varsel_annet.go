//go:build !darwin

package main

// Windows varsler fra ikonet ved klokka (kurv_windows.go). Linux har ikke noe varsel.
func sierFraNyVersjon(string) {}
