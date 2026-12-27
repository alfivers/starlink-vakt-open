package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
)

func TestFartVinduer(t *testing.T) {
	sted := time.FixedZone("NO", 3600)
	kl := func(dag, time_, min int) time.Time { return time.Date(2026, 12, dag, time_, min, 0, 0, sted) }
	lenge := kl(1, 0, 0) // maskinen har vært på lenge
	// Én test i hvert tidsrom, tre i døgnet, når maskinen alltid er på.
	na, siste, antall := kl(10, 0, 0), time.Time{}, [3]int{}
	for {
		n := nesteVindu(na, siste, lenge, "abc")
		if !n.Before(kl(17, 0, 0)) {
			break
		}
		if n.Before(na) {
			t.Fatalf("neste test er før nå: %v", n)
		}
		for i, v := range fartVinduer {
			if n.Hour() >= v.fra && n.Hour() < v.til {
				antall[i]++
			}
		}
		siste, na = n, n.Add(time.Minute)
	}
	if antall != [3]int{7, 7, 7} {
		t.Errorf("en uke: %v", antall)
	}
	// Maskinen slås på 19:00: kveldstesten tas, men ikke før den har hatt ti minutter ro.
	if n := nesteVindu(kl(10, 19, 0), kl(9, 20, 0), kl(10, 19, 0), "abc"); n.Before(kl(10, 19, 10)) || !n.Before(kl(11, 0, 0)) {
		t.Errorf("etter oppstart: %v", n)
	}
	// Er kveldstesten tatt, er neste om natta.
	if n := nesteVindu(kl(10, 20, 0), kl(10, 19, 0), lenge, "abc"); n.Day() != 11 || n.Hour() >= 7 {
		t.Errorf("etter kveldstesten: %v", n)
	}
}

func TestFartUvanlig(t *testing.T) {
	var alle []Fart
	for i := range 6 {
		alle = append(alle, Fart{T: int64(1000 + i), Ned: 200, KO: "kabel"})
	}
	if !fartUvanlig(Fart{T: 5000, Ned: 60, KO: "kabel"}, alle) {
		t.Error("60 av 200 er uvanlig lavt")
	}
	if fartUvanlig(Fart{T: 5000, Ned: 150, KO: "kabel"}, alle) || fartUvanlig(Fart{T: 5000, Ned: 60, KO: "wifi"}, alle) || fartUvanlig(Fart{T: 5000, Ned: 60}, alle[:4]) {
		t.Error("vanlig fart, en annen kobling eller få tester skal ikke gi ny test")
	}
	if f := fartTilSending(Fart{Ned: 60, KO: "wifi", WS: 70, WF: 300, WB: "5 GHz", UB: true}); f != (Fart{Ned: 60}) {
		t.Errorf("koblingen skal bli på maskinen: %+v", f)
	}
}

func TestTakt(t *testing.T) {
	defer sendTakt.Store(0)
	for inn, ut := range map[int]int{0: 15, 15: 15, 1: 5, 60: 60, 9999: 120, -4: 15} {
		if settTakt(inn); taktNaa() != ut {
			t.Errorf("%d ga %d, ventet %d", inn, taktNaa(), ut)
		}
	}
	settTakt(60)
	if v := nesteSending(time.Date(2026, 12, 19, 10, 3, 5, 0, time.UTC), 47, 0, false); v != 43*time.Minute+55*time.Second {
		t.Errorf("en gang i timen: %v", v)
	}
	for n, ut := range map[int]time.Duration{1: 1, 2: 2, 4: 8, 5: 15, 90: 15} {
		if ventUtenSvar(n) != ut*time.Minute {
			t.Errorf("%d uten svar: %v", n, ventUtenSvar(n))
		}
	}
}

func TestJobbKo(t *testing.T) {
	var k jobbKo
	if !k.prov("a") || k.prov("b") {
		t.Fatal("bare én om gangen")
	}
	c, stopp := context.WithCancel(context.Background())
	stopp()
	if k.vent(c, "b") {
		t.Error("skal gi opp når programmet avslutter")
	}
	if k.slipp(); !k.vent(context.Background(), "b") {
		t.Error("ledig plass skal kunne tas")
	}
}

func TestHelseSjekk(t *testing.T) {
	lag := func(rn func(i int) bool) (mm []Minutt) {
		for i := range 120 {
			m := Minutt{T: int64(i * 60), N: 60, A: 30, B: 30, D: 12}
			if rn(i) {
				m.RN, m.R = true, 1.2
			}
			mm = append(mm, m)
		}
		return
	}
	if h := helseSjekk(lag(func(i int) bool { return i < 100 })); len(h) != 1 || h[0].Navn != "Ruteren" {
		t.Errorf("ruteren sluttet å svare: %+v", h)
	}
	for navn, f := range map[string]func(int) bool{"alltid": func(int) bool { return true }, "aldri": func(int) bool { return false }, "kort": func(i int) bool { return i < 110 }} {
		if h := helseSjekk(lag(f)); h != nil {
			t.Errorf("%s: %+v", navn, h)
		}
	}
}

func TestDekningOgLukket(t *testing.T) {
	var mm []Minutt
	const na = 2_000_000_000
	for i := range 600 { // ti timer for seks dager siden, og ingenting siden
		mm = append(mm, Minutt{T: na - 6*86400 + int64(i*60), N: 60})
	}
	if d := dekningFor(mm, na); d == nil || d.Timer != 10 || d.Av != 144 {
		t.Errorf("dekning: %+v", d)
	}
	if dekningFor(nil, na) != nil {
		t.Error("ingen målinger, ingen dekning")
	}
	if !siFraLukket(false, 0, 0, na) || siFraLukket(true, 0, 0, na) || siFraLukket(false, 3, 0, na) || siFraLukket(false, 1, na-3600, na) || !siFraLukket(false, 1, na-90000, na) {
		t.Error("beskjeden kommer tre ganger, høyst én gang i døgnet, og aldri når varsler er av")
	}
}

func TestLeverandorFra(t *testing.T) {
	for navn, ut := range map[string]string{
		"1.2.3.4.nte.no.": "NTE", "ti0001.online.no": "Telenor", "x.customer.starlink.pop.net": "Starlink",
		"a.b.getinternet.no": "Telia", "c.nextgentel.com": "NextGenTel", "fonte.no": "", "": "",
	} {
		if v := leverandorFra("", navn); v != ut {
			t.Errorf("%q ga %q, ventet %q", navn, v, ut)
		}
	}
}

func TestTimerSparerStrom(t *testing.T) {
	var mm []Minutt
	for i := range 30 {
		m := Minutt{T: int64(7200 + i*60), N: 60, A: 30, B: 30, J: 5}
		if i >= 10 {
			m.SP, m.A, m.B, m.J = true, 90, 90, 40
		}
		mm = append(mm, m)
	}
	if tt := timer(mm); len(tt) != 1 || tt[0].A != 30 || tt[0].J != 5 || tt[0].N != 30 {
		t.Errorf("svartiden skal komme fra resten av timen: %+v", tt)
	}
	if tt := timer(mm[10:]); len(tt) != 1 || tt[0].A != 90 {
		t.Errorf("bare sparemodus: heller de tallene enn ingen: %+v", tt)
	}
}

// Serveren er nede, svarer med en feilside, eller kvitterer for mye. Ingenting skal gå tapt.
func TestServerenErNede(t *testing.T) {
	gammel := sendKlient.Transport
	defer func() { sendKlient.Transport = gammel; sendTakt.Store(0) }()
	dir := t.TempDir()
	a := &App{dir: dir, lager: nyttLager(dir), maal: &Maaler{}, lokal: &Lokal{}}
	timen := time.Now().Truncate(time.Hour).Unix()
	for i := range 180 { // tre hele timer
		a.lager.leggTilMinutt(Minutt{T: timen - 3*3600 + int64(i*60), N: 60, A: 30, B: 30})
	}
	var fikk rapport
	svar := func(kode int, tekst string) rundTur {
		return func(r *http.Request) (*http.Response, error) {
			b, _ := io.ReadAll(r.Body)
			fikk = rapport{}
			json.Unmarshal(b, &fikk)
			return &http.Response{StatusCode: kode, Status: http.StatusText(kode), Header: http.Header{}, Body: io.NopCloser(bytes.NewBufferString(tekst))}, nil
		}
	}
	steg := []struct {
		navn  string
		tur   rundTur
		feil  bool
		sendt int64
	}{
		{"ingen kontakt", func(*http.Request) (*http.Response, error) { return nil, errors.New("nede") }, true, 0},
		{"feilside", svar(502, "<html>Bad gateway</html>"), true, 0},
		{"opptatt", svar(503, `{"ok":false,"why":"opptatt"}`), true, 0},
		{"kvitterer for timen som går", svar(200, `{"ok":true,"takt":30,"time":`+jsonTall(timen)+`}`), false, timen - 3600},
	}
	for _, x := range steg {
		sendKlient.Transport = x.tur
		if err := a.send(context.Background()); (err != nil) != x.feil {
			t.Fatalf("%s: %v", x.navn, err)
		}
		if s, _ := a.lesSendt(); s.Time != x.sendt {
			t.Errorf("%s: regnes som levert til %d, ventet %d", x.navn, s.Time, x.sendt)
		}
	}
	if len(fikk.Timer) != 3 || taktNaa() != 30 {
		t.Errorf("alle tre timene skal komme fram etterpå: %d, takt %d", len(fikk.Timer), taktNaa())
	}
}

func jsonTall(n int64) string { b, _ := json.Marshal(n); return string(b) }

// Sparer maskinen strøm, sier vi fortsatt fra om pakketap, men ikke om ping og jitter.
func TestTiMinutterSparerStrom(t *testing.T) {
	var mm []Minutt
	const na = 2_000_000_040
	for i := range 10 {
		mm = append(mm, Minutt{T: na - na%60 - int64((10-i)*60), N: 60, A: 200, J: 90, L: 10, SP: true})
	}
	if tap, ping, jit, ok := tiMinutter(mm, na); !ok || tap != 10 || ping != 0 || jit != 0 {
		t.Errorf("tap %v, ping %v, jitter %v, ok %v", tap, ping, jit, ok)
	}
}

// Grensene leses av programmet når det starter. Feiler det, starter ikke programmet i det hele tatt.
func TestGrensetall(t *testing.T) {
	if g := grenserFor("fiber"); g.Ping != (grensePar{25, 50}) || grenserFor("ukjent").Ping != (grensePar{60, 100}) || grenseTall.Nok != 5 || grenseTall.Klar.Film.Ned != (grensePar{25, 8}) {
		t.Errorf("grensene: %+v", grenseTall)
	}
}
