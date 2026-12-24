//go:build !windows && !darwin

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Autostart på Linux og Raspberry Pi: en systemd-tjeneste for brukeren (ikke root).
func tjenesteFil() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".config", "systemd", "user", "starlink-vakt.service")
}

// systemctl styrer tjenesten. Den venter høyst 20 sekunder: uten en brukerøkt kan systemctl ellers bli stående.
func systemctl(arg ...string) error {
	c, avbryt := context.WithTimeout(context.Background(), 20*time.Second)
	defer avbryt()
	return exec.CommandContext(c, "systemctl", append([]string{"--user"}, arg...)...).Run()
}

func harAutostart() bool {
	_, err := os.Stat(tjenesteFil())
	return err == nil
}

func settAutostart(paa bool) error {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return errors.New("fant ikke systemd på denne maskinen")
	}
	if !paa {
		systemctl("disable", "starlink-vakt.service")
		err := os.Remove(tjenesteFil())
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(tjenesteFil()), 0o755)
	enhet := "[Unit]\nDescription=Starlink-vakt (starlink.iversenonline.no)\nAfter=network-online.target\n\n[Service]\nExecStart=\"" + strings.ReplaceAll(exe, `"`, ``) + "\"" +
		" -ikke-aapne\nRestart=always\nRestartSec=10\nNoNewPrivileges=true\n\n[Install]\nWantedBy=default.target\n"
	if err := os.WriteFile(tjenesteFil(), []byte(enhet), 0o644); err != nil {
		return err
	}
	systemctl("daemon-reload")
	if err := systemctl("enable", "starlink-vakt.service"); err != nil {
		os.Remove(tjenesteFil()) // ellers viser Innstillinger at oppstarten er på
		return errors.New("klarte ikke å skru på tjenesten. Se veiledningen på starlink.iversenonline.no/vakt.html")
	}
	return nil
}
