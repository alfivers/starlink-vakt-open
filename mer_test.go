package main

import (
	"math"
	"testing"
	"time"
)

func TestOvervaker(t *testing.T) {
	var s overvaker
	na := int64(1_800_000_000)
	grunn := tilstand{Antenne: "ja", HarDish: true, Grunn: "-", Sw: "1", Oppe: 100, Nettet: "ja", Uro: "-", Ruter: "192.168.1.1"}
	if h := s.steg(grunn, na); len(h) != 0 {
		t.Fatalf("første måling skal ikke gi hendelser: %v", h)
	}
	n := grunn
	n.Brudd, n.BruddFra = true, na
	n.Sw, n.Oppe, n.Varsler = "2", 5, []string{"install_pending", "is_heating"}
	h := s.steg(n, na+5)
	navn := map[string]bool{}
	for _, x := range h {
		navn[x.Tittel] = true
	}
	for _, v := range []string{"Linja falt ut", "Ny programvare i antennen", "Antennen startet på nytt", "Antennen melder: programvareoppdatering venter"} {
		if !navn[v] {
			t.Errorf("mangler «%s» i %v", v, h)
		}
	}
	if navn["Antennen melder: is heating"] {
		t.Error("varmen skal meldes for seg")
	}
	n.Brudd, n.MaaltFra, n.MaaltTil = false, na, na+8
	if h := s.steg(n, na+10); len(h) != 1 || h[0].Tittel != "Linja er tilbake" {
		t.Errorf("fikk %v", h)
	}
	if h := s.steg(n, na+600); len(h) != 1 || h[0].Tittel != "Maskinen sov eller sto stille" {
		t.Errorf("hull i tiden: %v", h)
	}
}

func TestVarmeSkift(t *testing.T) {
	var s overvaker
	if paa, endret := s.varmeSkift(true); !paa || !endret {
		t.Fatal("varme på skal meldes med en gang")
	}
	for i := 0; i < 179; i++ {
		if _, endret := s.varmeSkift(false); endret {
			t.Fatalf("av meldt for tidlig (måling %d)", i+1)
		}
	}
	if paa, endret := s.varmeSkift(false); paa || !endret {
		t.Fatal("av skal meldes etter et kvarter")
	}
}

func TestByttet(t *testing.T) {
	var f nettID
	if v := byttet(&f, "203.0.113.5", "sto", "Stockholm"); len(v) != 0 {
		t.Fatalf("første gang skal ikke varsle: %v", v)
	}
	if v := byttet(&f, "", "", ""); len(v) != 0 {
		t.Fatalf("ukjent skal ikke varsle: %v", v)
	}
	if v := byttet(&f, "203.0.113.9", "osl", "Oslo"); len(v) != 2 {
		t.Fatalf("ventet to varsler: %v", v)
	}
	if tolkTrace([]byte("fl=1\nip=203.0.113.5\nts=2\n")) != "203.0.113.5" || tolkTrace([]byte("ip=<b>\n")) != "" {
		t.Error("tolkTrace")
	}
}

func TestSmaaTall(t *testing.T) {
	tap, jit, n := leddTall([]float32{10, 0, 14, 12})
	if tap != 25 || jit != 3 || n != 4 {
		t.Errorf("leddTall: %v %v %v", tap, jit, n)
	}
	if stotte(0.5, 2026) != 0 || math.Abs(stotte(1.77, 2026)-0.9) > 1e-9 || math.Abs(stotte(1.79, 2027)-0.9) > 1e-9 {
		t.Error("strømstøtte")
	}
	if ip, ferdig := tolkTraceroute("traceroute to 1.1.1.1\n 2  192.168.100.1  3.1 ms\n"); ferdig || ip.String() != "192.168.100.1" {
		t.Errorf("traceroute: %v %v", ip, ferdig)
	}
	if ip, ferdig := tolkTraceroute(" 3  100.64.0.1  30 ms"); !ferdig || ip != nil {
		t.Errorf("ute: %v %v", ip, ferdig)
	}
	for sek, vil := range map[int64]bool{12: true, 27: true, 42: true, 57: true, 5: false, 20: false} {
		if vedSatellittbytte(time.Unix(600+sek, 0)) != vil {
			t.Errorf("sekund %d", sek)
		}
	}
	d := dager([]Minutt{{T: 1_800_000_000, L: 2, O: 7}, {T: 1_800_000_060, L: 4}})
	if len(d) != 1 || d[0].Min != 2 || d[0].Tap != 3 || d[0].Brudd != 7 {
		t.Errorf("dager: %+v", d)
	}
}
