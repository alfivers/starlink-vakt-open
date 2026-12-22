//go:build darwin

package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Skriptet skal starte, melde «klar», bli stående mens fila er fersk og avslutte av seg selv når den er gammel.
func TestMenySkriptet(t *testing.T) {
	fil := filepath.Join(t.TempDir(), "meny.txt")
	if err := os.WriteFile(fil, []byte("gronn+lyn\nStarlink-vakt\nPing nå: 30 ms"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, avbryt := context.WithTimeout(context.Background(), 40*time.Second)
	defer avbryt()
	c := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", menySkript, fil)
	ut, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(ut)
	if !sc.Scan() || sc.Text() != "klar" {
		t.Fatalf("skriptet meldte ikke klar: %q %v", sc.Text(), c.Wait())
	}
	ferdig := make(chan error, 1)
	go func() { ferdig <- c.Wait() }()
	select {
	case err := <-ferdig:
		t.Fatalf("skriptet stoppet for tidlig: %v", err)
	case <-time.After(5 * time.Second):
	}
	gammel := time.Now().Add(-3 * time.Minute)
	os.Chtimes(fil, gammel, gammel)
	select {
	case <-ferdig:
	case <-time.After(10 * time.Second):
		t.Error("skriptet avsluttet ikke selv da fila ble gammel")
	}
}

func TestMenyMerke(t *testing.T) {
	a, b := menyMerke("gronn\nStarlink-vakt\nPing nå: 30 ms"), menyMerke("gronn\nStarlink-vakt\nPing nå: 41 ms")
	if a != b {
		t.Error("et nytt pingtall alene skal ikke gi en ny skriving")
	}
	if a == menyMerke("rod\nStarlink-vakt\nBrudd siden kl. 12:00:00") {
		t.Error("et brudd skal skrives med en gang")
	}
}
