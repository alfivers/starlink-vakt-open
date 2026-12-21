//go:build windows

package main

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// lesUndersokPC leser Windows-versjonen og driveren til det trådløse kortet. To faste kommandoer uten vindu, begge
// bare leser. Går noe galt, blir svaret «ukjent».
func lesUndersokPC() (p undersokPC) {
	defer func() {
		if recover() != nil {
			p = undersokPC{DriverMerk: "kunne ikke leses"}
		}
	}()
	p.OS = tolkWinVer(undersokKjor("cmd", "/c", "ver"))
	if p.Driver = tolkNetshDrivere(undersokKjor("netsh", "wlan", "show", "drivers")); p.Driver == nil {
		p.DriverMerk = "fant ikke noe trådløst nettverkskort"
	}
	return p
}

// undersokKjor kjører en kommando fra systemmappa i høyst fem sekunder og gir det den skrev.
func undersokKjor(navn string, arg ...string) string {
	ctx, avbryt := context.WithTimeout(context.Background(), 5*time.Second)
	defer avbryt()
	c := exec.CommandContext(ctx, sysFil(navn+".exe"), arg...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, _ := c.Output()
	return string(b[:min(len(b), 1<<18)])
}
