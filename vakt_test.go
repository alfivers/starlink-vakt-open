package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"testing"
	"time"
)

func TestSammendrag(t *testing.T) {
	var buf []pingSvar
	t0 := time.Unix(1_800_000_000, 0)
	for i := 0; i < 60; i++ {
		ms := float32(30 + i%5)
		if i >= 20 && i < 25 { // 5 sekunder uten svar = brudd på 5 sek
			ms = 0
		}
		buf = append(buf, pingSvar{maal: i % 2, ms: ms, tid: t0.Add(time.Duration(i) * time.Second)})
	}
	m, _ := sammendrag(buf, 0, nil)
	if m.N != 60 || m.O != 5 || m.L < 8 || m.L > 9 || m.A < 30 || m.A > 35 {
		t.Fatalf("feil sammendrag: %+v", m)
	}
}

func TestTimer(t *testing.T) {
	var mm []Minutt
	for i := 0; i < 120; i++ {
		mm = append(mm, Minutt{T: 1_800_000_000 - 1_800_000_000%3600 + int64(i*60), A: 30, B: 32, X: 50, J: 2, L: 1, N: 60})
	}
	tt := timer(mm)
	if len(tt) != 2 || tt[0].N != 60 || tt[0].A != 30 || tt[1].T-tt[0].T != 3600 {
		t.Fatalf("feil timer: %+v", tt)
	}
}

func TestSignatur(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	data := []byte(`{"app":"starlink-vakt","nr":2}`)
	sig := ed25519.Sign(priv, data)
	if !ed25519.Verify(pub, data, sig) {
		t.Fatal("gyldig signatur avvist")
	}
	data[5] = 'X'
	if ed25519.Verify(pub, data, sig) {
		t.Fatal("endret fil godtatt")
	}
	if _, err := hex.DecodeString(offentligNokkel); err != nil || len(offentligNokkel) != 64 {
		t.Fatal("offentlig nøkkel mangler eller er ugyldig")
	}
}

func TestUtrulling(t *testing.T) {
	n := 0
	for i := 0; i < 1000; i++ {
		if iUtrulling(tilfeldigHex(16), 10) {
			n++
		}
	}
	if n < 50 || n > 160 {
		t.Fatalf("10 %% utrulling ga %d av 1000", n)
	}
	if iUtrulling("x", 0) || !iUtrulling("x", 100) {
		t.Fatal("0 eller 100 % virker ikke")
	}
}
