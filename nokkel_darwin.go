//go:build darwin

package main

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	nokTjeneste = "starlink-vakt"
	nokMerke    = "nokkelring"
)

func nokID(id string) bool {
	return len(id) == 32 && strings.Trim(id, "0123456789abcdef") == ""
}

func sikkerhet(inn string, arg ...string) (string, error) {
	c, stopp := context.WithTimeout(context.Background(), 8*time.Second)
	defer stopp()
	k := exec.CommandContext(c, "/usr/bin/security", arg...)
	k.Stdin = strings.NewReader(inn)
	b, err := k.Output()
	return strings.TrimSpace(string(b)), err
}

// lagNokkel sender nøkkelen til macOS på standard inn, så den aldri står i listen over kjørende programmer.
func lagNokkel(id, nokkel string) (string, error) {
	if !nokID(id) || !hexNokkel(nokkel) {
		return "", errNokkelUtenLager
	}
	_, err := sikkerhet("add-generic-password -U -a "+id+" -s "+nokTjeneste+" -w "+nokkel+"\n", "-i")
	return nokMerke, err
}

func lesNokkel(id, merke string) (string, error) {
	if merke != nokMerke || !nokID(id) {
		return "", errNokkelBorte
	}
	v, err := sikkerhet("", "find-generic-password", "-a", id, "-s", nokTjeneste, "-w")
	var e *exec.ExitError
	if errors.As(err, &e) && e.ExitCode() == 44 { // finnes ikke. Alle andre feil kan gå over, for eksempel en låst nøkkelring
		return "", errNokkelBorte
	}
	return v, err
}

func glemNokkel(id string) {
	if nokID(id) {
		sikkerhet("", "delete-generic-password", "-a", id, "-s", nokTjeneste)
	}
}

func fastPlass(dir string) bool { return filepath.Clean(dir) == filepath.Clean(macDatamappe()) }
