//go:build !windows

package main

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// lesUndersokPC leser versjonen av operativsystemet. Driveren til det trådløse kortet leses bare på Windows.
func lesUndersokPC() (p undersokPC) {
	defer func() {
		if recover() != nil {
			p = undersokPC{DriverMerk: "kunne ikke leses"}
		}
	}()
	p.DriverMerk = "ikke lest på dette systemet"
	switch runtime.GOOS {
	case "linux":
		if b, err := os.ReadFile("/etc/os-release"); err == nil && len(b) < 1<<16 {
			p.OS = tolkOsRelease(string(b))
		}
	case "darwin":
		ctx, avbryt := context.WithTimeout(context.Background(), 5*time.Second)
		defer avbryt()
		if b, err := exec.CommandContext(ctx, "/usr/bin/sw_vers", "-productVersion").Output(); err == nil && len(b) < 100 {
			if v := strings.TrimSpace(string(b)); v != "" {
				p.OS = "macOS " + v
			}
		}
	}
	return p
}
