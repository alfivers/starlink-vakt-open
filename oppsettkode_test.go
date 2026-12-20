package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOppsettKode(t *testing.T) {
	dir := t.TempDir()
	kode, err := nyOppsettKode(dir)
	if err != nil || len(kode) != 6 {
		t.Fatalf("kode %q, feil %v", kode, err)
	}
	o := &oppsettKode{fil: filepath.Join(dir, "oppsettkode.txt")}
	if !o.aktiv() || o.gyldig("") {
		t.Fatal("ny kode skal være aktiv, og tom nøkkel skal avvises")
	}
	nokkel, ok := o.prov(kode)
	if !ok || !o.gyldig(nokkel) {
		t.Fatal("riktig kode skal gi en gyldig nøkkel")
	}
	for i := 0; i < kodeForsok; i++ {
		o.prov("feil")
	}
	if _, ok := o.prov(kode); ok || o.gyldig(nokkel) {
		t.Fatal("etter fem feil skal koden og nøkkelen være døde")
	}
	ny, _ := nyOppsettKode(dir)
	for ny == kode {
		ny, _ = nyOppsettKode(dir)
	}
	if _, ok := o.prov(ny); !ok {
		t.Fatal("en ny kode skal virke etter at den forrige ble sperret")
	}
	gammel := time.Now().Add(-kodeVarighet - time.Minute)
	if err := os.Chtimes(o.fil, gammel, gammel); err != nil {
		t.Fatal(err)
	}
	if o.aktiv() {
		t.Fatal("utløpt kode skal ikke virke")
	}
}
