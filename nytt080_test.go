package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBareMaskinen(t *testing.T) {
	h := bareMaskinen(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("hemmelig")) })
	for adr, kode := range map[string]int{"127.0.0.1:5000": 200, "192.168.1.20:5000": 403, "10.0.0.4:5000": 403} {
		r := httptest.NewRequest("GET", "/api/enheter", nil)
		r.RemoteAddr = adr
		w := httptest.NewRecorder()
		h(w, r)
		if w.Code != kode || (kode != 200 && strings.Contains(w.Body.String(), "hemmelig")) {
			t.Errorf("%s fikk %d", adr, w.Code)
		}
	}
}

func TestForAndre(t *testing.T) {
	vei := []Ledd{{Navn: "Ruter", Adr: "192.168.1.1", Ms: 2}}
	l := LokalStatus{Ruter: "192.168.1.1", Vei: vei, Wifi: &Wifi{Signal: 80, Punkt: "aa:bb"}}
	u := l.forAndre(false)
	if u.Ruter != "" || u.Vei[0].Adr != "" || u.Vei[0].Ms != 2 || u.Wifi.Punkt != "" || u.Wifi.Signal != 80 {
		t.Errorf("ble %+v", u)
	}
	if vei[0].Adr == "" || l.Wifi.Punkt == "" {
		t.Error("originalen ble endret")
	}
	bb := utenMerknad([]Brudd{{S: 1, D: 40, K: "ute", Egen: "annet", Merk: "naboen gravde"}})
	if bb[0].Merk != "" || bb[0].Egen != "" || bb[0].D != 40 {
		t.Errorf("ble %+v", bb[0])
	}
}

func TestRensTekst(t *testing.T) {
	if s := rensTekst(" <a href=\"x\">Stock\nholm</a>\x07 ", 40); strings.ContainsAny(s, "<>&\n\x07") {
		t.Errorf("ble %q", s)
	}
	if s := rensTekst("København", 40); s != "København" {
		t.Errorf("ble %q", s)
	}
	if s := rensTekst(strings.Repeat("ø", 100), 40); len([]rune(s)) != 40 {
		t.Errorf("ble %d tegn", len([]rune(s)))
	}
}

func TestIngentingSkrivesEtterSletting(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"strom.json", "manifest-sett.txt", "oppsettkode.txt", "forbruk.json.tmp", "notat.txt"} {
		os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600)
	}
	stengSkriving(true)
	defer stengSkriving(false)
	skrivTrygt(filepath.Join(dir, "forbruk.json"), []byte("{}"))
	leggTilLinje(filepath.Join(dir, "brudd.jsonl"), Brudd{S: 1})
	ryddData(dir)
	igjen, _ := os.ReadDir(dir)
	if len(igjen) != 1 || igjen[0].Name() != "notat.txt" { // andres filer røres ikke
		t.Errorf("igjen: %v", igjen)
	}
}
