package main

import (
	"testing"
	"time"
)

func TestPlassering(t *testing.T) {
	alle := []float64{19.1, 28.8, 29.3, 30.2, 31.4, 33.2, 34.1, 36.3}
	if p := plassering(29.3, alle, true); p == nil || p.Bedre != 69 || p.Antall != 8 || p.Midt != 30.8 {
		t.Fatalf("ping 29,3: %+v", p)
	}
	if p := plassering(10, alle, true); p == nil || p.Bedre != 100 {
		t.Fatalf("lavest ping skal være bedre enn alle: %+v", p)
	}
	if p := plassering(99, alle, true); p == nil || p.Bedre != 0 {
		t.Fatalf("høyest ping skal være bedre enn ingen: %+v", p)
	}
	fart := []float64{90, 185, 208}
	if p := plassering(200, fart, false); p == nil || p.Bedre != 67 || p.Midt != 185 {
		t.Fatalf("fart 200: %+v", p)
	}
	if plassering(30, []float64{1, 2}, true) != nil {
		t.Fatal("under tre tall skal ikke gi plassering")
	}
	if plassering(0, alle, true) != nil {
		t.Fatal("uten egen verdi skal det ikke gis plassering")
	}
}

func TestSisteSw(t *testing.T) {
	x := &Innsikt{}
	if x.sisteSw() != "" {
		t.Fatal("tom liste skal gi tom tekst")
	}
	x.Sw = []Programvare{{Sw: "2026.11.01.mr1"}, {Sw: "2026.12.08.mr54321.2"}}
	if x.sisteSw() != "2026.12.08.mr54321.2" {
		t.Fatalf("fikk %q", x.sisteSw())
	}
	x.Sw = append(x.Sw, Programvare{Sw: "rar verdi <script>"})
	if x.sisteSw() != "" {
		t.Fatal("verdi med andre tegn skal ikke sendes")
	}
}

// Den tette målingen (mens vinduet er åpent) skal aldri pinge et mål den vanlige målingen nettopp har pinget.
func TestIngenDobbelPing(t *testing.T) {
	m := &Maaler{}
	if m.pingetNaa(0, 100) || m.pingetNaa(1, 100) {
		t.Fatal("ingenting er sendt ennå")
	}
	m.sendtSek[0].Store(100)
	if !m.pingetNaa(0, 100) || m.pingetNaa(1, 100) || m.pingetNaa(0, 101) {
		t.Fatal("bare mål 0 i sekund 100 skal regnes som pinget")
	}
	for _, c := range []struct {
		sek    int64
		hver   int
		hurtig bool
		vil    bool
	}{{10, 5, false, true}, {11, 5, false, false}, {11, 5, true, false}, {12, 5, true, true}, {12, 5, false, false}, {60, 60, false, true}, {7, 0, false, true}} {
		if ruterTur(c.sek, c.hver, c.hurtig) != c.vil {
			t.Fatalf("ruterTur(%d, %d, %v) skulle vært %v", c.sek, c.hver, c.hurtig, c.vil)
		}
	}
	// Plassene i sekundet: ingen to pinger nærmere hverandre enn 70 ms.
	plasser := []time.Duration{0, faseLev, faseLev + 110*time.Millisecond, fasePingVG, faseOppslagVG, 500 * time.Millisecond, fasePingRuter, faseLev + 620*time.Millisecond, fasePingVei}
	for i := 1; i < len(plasser); i++ {
		if d := plasser[i] - plasser[i-1]; d < 70*time.Millisecond {
			t.Fatalf("plass %d ligger bare %v etter den forrige", i, d)
		}
	}
}
