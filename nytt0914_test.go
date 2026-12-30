package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Forbruket på andre enheter hjemme (0.9.14): på fra start når oversikten vises på hjemmenettet, og kan skjules.
func TestSerBruk(t *testing.T) {
	const selv, annen = "127.0.0.1:5000", "192.168.1.40:5000"
	for _, p := range []struct {
		fra       string
		lan, bruk bool
		vil       bool
	}{{selv, false, false, true}, {annen, false, false, false}, {annen, true, false, false}, {annen, false, true, false}, {annen, true, true, true}} {
		a := &App{}
		a.cfg.LAN, a.cfg.LANSkjulBruk = p.lan, !p.bruk
		r := httptest.NewRequest("GET", "/api/forbruk", nil)
		r.RemoteAddr = p.fra
		if a.serBruk(r) != p.vil {
			t.Errorf("%+v: ventet %v", p, p.vil)
		}
	}
	l := LokalStatus{Ruter: "192.168.1.1", Dish: &DishStatus{Ned: 42, Opp: 7}}
	if u := l.forAndre(true); u.Dish.Ned != 42 || u.Dish.Opp != 7 || u.Ruter != "" {
		t.Errorf("forAndre(true) ga %+v", u)
	}
}

func TestForbrukPaaAndreEnheter(t *testing.T) {
	gammel := sisteBrukere.t
	sisteBrukere.t = time.Now().Unix()
	defer func() { sisteBrukere.t = gammel }()
	hent := func(a *App, fra string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/forbruk", nil)
		r.RemoteAddr = fra
		w := httptest.NewRecorder()
		a.apiForbruk(w, r)
		return w
	}
	a := &App{lager: nyttLager(t.TempDir()), lokal: &Lokal{}}
	a.cfg.LAN, a.cfg.LANSkjulBruk = true, true
	if w := hent(a, "192.168.1.40:5000"); w.Code != http.StatusForbidden {
		t.Errorf("skjult: %d", w.Code)
	}
	a.cfg.LANSkjulBruk = false
	if w := hent(a, "192.168.1.40:5000"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"hvem"`) {
		t.Errorf("vist: %d, navn på enheter: %v", w.Code, strings.Contains(w.Body.String(), `"hvem"`))
	}
	if w := hent(a, "127.0.0.1:5000"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"hvem"`) {
		t.Errorf("maskinen selv: %d", w.Code)
	}
}

func TestLevendePaaAndreEnheter(t *testing.T) {
	ctx, stopp := context.WithCancel(context.Background())
	stopp()
	a := &App{lager: nyttLager(t.TempDir()), lokal: &Lokal{}}
	a.cfg.LAN = true // vilkårene er ikke godtatt, så målingen startes ikke her
	na := time.Now().Unix()
	forbruket.mu.Lock() // uten noe målt forbruk er svaret tomt
	dager, tid := forbruket.Dager, forbruket.tid
	forbruket.Dager, forbruket.tid = []ForbrukTid{{D: time.Unix(na, 0).Format("2006-01-02"), Ned: 3e9, Opp: 1e9}}, na
	forbruket.mu.Unlock()
	defer func() { forbruket.mu.Lock(); forbruket.Dager, forbruket.tid = dager, tid; forbruket.mu.Unlock() }()
	for felt, v := range map[int]float32{levNed: 50, levOpp: 5, levPCN: 7, levPCO: 1} {
		levende.legg(felt, na, v)
	}
	r := httptest.NewRequest("GET", "/api/levende", nil)
	r.RemoteAddr = "192.168.1.40:5000"
	w := httptest.NewRecorder()
	a.apiLevende(ctx)(w, r)
	var ut struct {
		Data map[string]any `json:"data"`
		P    [][]float64    `json:"p"`
	}
	if json.Unmarshal(w.Body.Bytes(), &ut) != nil || ut.Data == nil {
		t.Fatal("forbruket mangler")
	}
	for _, rad := range ut.P {
		if rad[0] == float64(na) {
			if rad[1+levNed] != 50 || rad[1+levOpp] != 5 || rad[1+levPCN] != 7 || rad[1+levPCO] != 1 {
				t.Errorf("feil rad: %v", rad)
			}
			return
		}
	}
	t.Error("fant ikke sekundet")
}

// Navnene på enhetene følger valget. Adressene deres vises bare på maskinen selv.
func TestEnheterPaaAndreEnheter(t *testing.T) {
	enheter.Lock()
	gammel := enheter.liste
	enheter.liste = []Enhet{{Mac: "02:00:00:00:00:01", IP: "192.168.1.77", Navn: "Stue-TV"}}
	enheter.Unlock()
	defer func() { enheter.Lock(); enheter.liste = gammel; enheter.Unlock() }()
	a := &App{}
	a.cfg.LAN = true
	hent := func(fra string) (int, string) {
		r := httptest.NewRequest("GET", "/api/enheter", nil)
		r.RemoteAddr = fra
		w := httptest.NewRecorder()
		a.apiEnheter(w, r)
		return w.Code, w.Body.String()
	}
	if k, b := hent("192.168.1.40:5000"); k != 200 || !strings.Contains(b, "Stue-TV") || strings.Contains(b, "192.168.1.77") || strings.Contains(b, "02:00") {
		t.Errorf("annen enhet: %d %s", k, b)
	}
	if k, b := hent("127.0.0.1:5000"); k != 200 || !strings.Contains(b, "192.168.1.77") { // lista er ikke endret av kallet over
		t.Errorf("maskinen selv: %d %s", k, b)
	}
	a.cfg.LANSkjulBruk = true
	if k, _ := hent("192.168.1.40:5000"); k != http.StatusForbidden {
		t.Errorf("skjult: %d", k)
	}
}

// Grafen for døgn, uke og måned følger samme valg.
func TestLinjeTrafikkPaaAndreEnheter(t *testing.T) {
	a := &App{}
	a.cfg.LAN = true
	for _, skjul := range []bool{false, true} {
		a.cfg.LANSkjulBruk = skjul
		r := httptest.NewRequest("GET", "/api/linje?f=ned&p=24t", nil)
		r.RemoteAddr = "192.168.1.40:5000"
		w := httptest.NewRecorder()
		a.apiLinje(w, r)
		var ut struct {
			OK bool `json:"ok"`
		}
		if json.Unmarshal(w.Body.Bytes(), &ut) != nil || ut.OK == skjul {
			t.Errorf("skjul=%v: %s", skjul, w.Body.String())
		}
	}
}
