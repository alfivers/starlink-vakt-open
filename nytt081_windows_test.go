//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNokkelMedDPAPI(t *testing.T) {
	id, nokkel := strings.Repeat("a1", 16), strings.Repeat("0f", 32)
	merke, err := lagNokkel(id, nokkel)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(merke, nokkel) {
		t.Fatal("nøkkelen er ikke kryptert")
	}
	if n, err := lesNokkel(id, merke); err != nil || n != nokkel {
		t.Fatalf("fikk ikke nøkkelen tilbake: %v", err)
	}
	if _, err := lesNokkel(strings.Repeat("b2", 16), merke); err != errNokkelBorte {
		t.Fatal("nøkkelen skal bare passe til sin egen ID")
	}
	if _, err := lesNokkel(id, merke[:len(merke)-8]); err != errNokkelBorte {
		t.Fatal("en ødelagt nøkkel ble godtatt")
	}
}

func TestUtgiverMaaVaereDenSamme(t *testing.T) {
	kjent := filepath.Join(os.Getenv("ProgramFiles"), "PowerShell", "7", "pwsh.exe")
	if _, err := os.Stat(kjent); err != nil {
		t.Skip("PowerShell 7 finnes ikke her")
	}
	if s, u := filUtgiver(kjent); s != "gyldig" || u != "Microsoft Corporation" {
		t.Fatalf("PowerShell ble %q fra %q", s, u)
	}
	exe, _ := os.Executable()
	if err := sjekkUtgiver(kjent, kjent); err != nil {
		t.Errorf("samme utgiver ble avvist: %v", err)
	}
	if sjekkUtgiver(kjent, exe) == nil {
		t.Error("en usignert fil ble godtatt av en signert versjon")
	}
	if err := sjekkUtgiver(exe, kjent); err != nil {
		t.Errorf("et eget, usignert bygg skal ikke stoppes: %v", err)
	}
}
