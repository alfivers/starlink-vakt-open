//go:build !windows

package main

// Bare Windows kan svare på hvem som har kodesignert en fil. Ellers gjelder signaturen i manifestet.
func sjekkUtgiver(_, _ string) error { return nil }
