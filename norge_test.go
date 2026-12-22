package main

import "testing"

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
