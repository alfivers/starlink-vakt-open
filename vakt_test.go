package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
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

// Hakk, sene svar og «linja var oppe» skal telles hver for seg, og bare ekte tap skal bli pakketap og brudd.
func TestHakkOgSene(t *testing.T) {
	t0 := time.Unix(1700000000, 0).Truncate(time.Minute)
	ny := func(i int, ms float32) pingSvar {
		return pingSvar{maal: i % 2, ms: ms, tid: t0.Add(time.Duration(i) * time.Second)}
	}
	var buf []pingSvar
	for i := 0; i < 40; i++ {
		buf = append(buf, ny(i, 30))
	}
	buf[5].ms = 0 // ett tapt svar: et hakk
	buf[10].ms, buf[10].sent = 0, true
	buf[20].ms, buf[21].ms, buf[22].ms, buf[23].ms = 0, 0, 0, 0 // fire på rad: brudd
	buf[30].ms, buf[30].oppe = 0, true
	buf[31].ms, buf[31].oppe = 0, true
	buf[32].ms, buf[32].oppe = 0, true // tre på rad mens et tredje mål svarte: ikke brudd
	m, rad := sammendrag(buf, 0, nil)
	if m.K != 2 { // det tapte svaret og det sene
		t.Errorf("hakk = %d, ventet 2", m.K)
	}
	if m.S != 1 {
		t.Errorf("sene = %d, ventet 1", m.S)
	}
	if m.O != 4 {
		t.Errorf("brudd = %d sekunder, ventet 4", m.O)
	}
	if rad != 0 {
		t.Errorf("rad = %d, ventet 0", rad)
	}
	if m.LA <= 0 || m.LB <= 0 || m.L <= 0 {
		t.Errorf("tap per mål mangler: %v %v %v", m.LA, m.LB, m.L)
	}
}

func TestNesteSjekk(t *testing.T) {
	na := time.Unix(1700000000, 0)
	for _, id := range []string{"a", "b", "0123456789abcdef"} {
		v := tilNesteSjekk(id, na)
		if v < 2*time.Minute || v > time.Hour+2*time.Minute {
			t.Errorf("ventetid %v for %q er utenfor en time", v, id)
		}
		if v2 := tilNesteSjekk(id, na.Add(v)); v2 < 58*time.Minute || v2 > time.Hour+time.Minute {
			t.Errorf("neste sjekk etter den første kom etter %v, ventet omtrent en time", v2)
		}
	}
}

func TestMonster(t *testing.T) {
	var m monster
	t0 := time.Unix(1700000000, 0)
	for i := 0; i < 600; i++ {
		ms := float32(30)
		if (t0.Unix()+int64(i))%15 == 12 {
			ms = 90
		}
		m.legg(t0.Add(time.Duration(i)*time.Second), ms)
	}
	if tekst := m.tekst(); !strings.Contains(tekst, "topper hvert 15. sekund") {
		t.Errorf("fant ikke mønsteret: %q", tekst)
	}
}

// To funksjoner med samme navn i oversikten gjør at den siste stille overtar for den første (skjedde i 0.4.0).
func TestIngenDobleFunksjoner(t *testing.T) {
	b, err := webFiler.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	sett := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^  function ([A-Za-z0-9_]+)\(`).FindAllStringSubmatch(string(b), -1) {
		if sett[m[1]] {
			t.Errorf("funksjonen %s er definert to ganger i web/app.js", m[1])
		}
		sett[m[1]] = true
	}
	if len(sett) < 20 {
		t.Fatalf("fant bare %d funksjoner, mønsteret treffer ikke", len(sett))
	}
}

func TestWifiMac(t *testing.T) {
	tekst := "Wi-Fi:\n\n      Interfaces:\n        en0:\n          Card Type: Wi-Fi\n          Status: Connected\n          Current Network Information:\n            Hjemme:\n              PHY Mode: 802.11ax\n              Channel: 44 (5GHz, 80MHz)\n              Network Type: Infrastructure\n              Security: WPA2 Personal\n              Signal / Noise: -58 dBm / -93 dBm\n              Transmit Rate: 864\n              MCS Index: 9\n          Other Local Wi-Fi Networks:\n            Nabo:\n              Channel: 6 (2GHz, 20MHz)\n              Signal / Noise: -80 dBm / -90 dBm\n"
	w := tolkWifiMac(tekst)
	if w == nil || w.Baand != "5 GHz" || w.Kanal != 44 || w.Signal != 84 || w.Fart != 864 {
		t.Fatalf("feil tolkning: %+v", w)
	}
	if tolkWifiMac("Wi-Fi:\n  Status: Off\n") != nil {
		t.Fatal("skal gi nil uten tilkobling")
	}
}

func TestMedTilkobling(t *testing.T) {
	lest := &Wifi{Signal: 80}
	if medTilkobling("", nil) != nil || medTilkobling("", lest) != lest {
		t.Fatal("uten valg skal det programmet fant, stå")
	}
	if medTilkobling("kabel", lest) != nil {
		t.Fatal("valgt kabel skal gi kabel")
	}
	if w := medTilkobling("wifi", nil); w == nil || !w.Ukjent {
		t.Fatalf("valgt WiFi uten trådløst kort: %+v", w)
	}
	if medTilkobling("wifi", lest) != lest {
		t.Fatal("valgt WiFi skal beholde signalet som ble lest")
	}
}

func TestUke(t *testing.T) {
	u := regnUke([]Minutt{{T: 60, A: 20, N: 6, J: 4}, {T: 120, A: 40, N: 6, J: 6, L: 50, O: 30}, {T: 180}})
	if u == nil || u.Min != 2 || u.Brudd != 30 || u.Ping != 30 || u.Tap != 25 || u.Oppetid != 75 {
		t.Fatalf("feil uketall: %+v", u)
	}
	if regnUke(nil) != nil {
		t.Fatal("tom uke skal gi nil")
	}
}

func TestVentEtterAvvisning(t *testing.T) {
	for n, vil := range map[int]time.Duration{0: 0, 1: 5 * time.Minute, 2: 10 * time.Minute, 3: 20 * time.Minute, 4: 40 * time.Minute, 5: time.Hour, 50: time.Hour} {
		if fikk := ventEtterAvvisning(n); fikk != vil {
			t.Fatalf("etter %d avvisninger: fikk %v, ventet %v", n, fikk, vil)
		}
	}
	if !errors.Is(errForMange, errIngenKontakt) {
		t.Fatal("for mange sendinger skal vises som ingen kontakt")
	}
}

func TestGyldigVaer(t *testing.T) {
	na := int64(1797631200) // en hel time
	sym, stygg := "lightrain", "<b>regn</b>"
	kaldt, umulig := -12.5, 900.0
	if !gyldigVaer(Vaer{T: na, Sym: &sym, Temp: &kaldt}, na-3600, na+3600) {
		t.Fatal("vanlig vær skal godtas")
	}
	for navn, v := range map[string]Vaer{
		"for gammel": {T: na - 7200}, "fram i tid": {T: na + 7200}, "ikke hel time": {T: na + 60},
		"fremmed tekst": {T: na, Sym: &stygg}, "umulig tall": {T: na, Temp: &umulig},
	} {
		if gyldigVaer(v, na-3600, na+3600) {
			t.Fatalf("%s skal avvises", navn)
		}
	}
}

func TestSamleTarMedHakkOgRuterTap(t *testing.T) {
	ut := samle([]Minutt{{T: 900, A: 30, N: 12, K: 1, S: 2, RN: true, RL: 100}, {T: 960, A: 32, N: 12, K: 2, RN: true, R: 2, RL: 0}}, 900)
	if len(ut) != 1 || ut[0].K != 3 || ut[0].S != 2 || !ut[0].RN || ut[0].RL != 50 || ut[0].R != 2 {
		t.Fatalf("feil sammenslåing: %+v", ut)
	}
}
