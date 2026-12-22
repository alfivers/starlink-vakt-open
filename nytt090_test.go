package main

// Tester for 0.9.0: dvale og Wi-Fi av blir ikke brudd, tidsvalget i grafen, det som sies etter tre timer, og Wi-Fi-båndet.

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestOppstartHopperOverTap(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	svar := func(sek int, ms float32) pingSvar {
		return pingSvar{tid: t0.Add(time.Duration(sek) * time.Second), ms: ms}
	}
	var o oppstart
	if o.hopp(svar(0, 0)) {
		t.Error("uten oppstart skal alt telle")
	}
	o.begynn(t0)
	for i := -3; i < 20; i++ { // Wi-Fi bruker tjue sekunder på å komme opp etter dvale
		if !o.hopp(svar(i, 0)) {
			t.Fatalf("tapt ping %d s etter dvale skal ikke telle", i)
		}
	}
	if o.hopp(svar(20, 31)) || o.hopp(svar(21, 0)) {
		t.Error("etter det første svaret skal alt telle igjen")
	}
	o.begynn(t0) // et ekte brudd som varer, skal likevel komme med
	if !o.hopp(svar(29, 0)) || o.hopp(svar(30, 0)) || o.hopp(svar(31, 0)) {
		t.Error("etter et halvt minutt uten svar skal tapene telle")
	}
}

// Wi-Fi slås av: noen pinger går tapt før systemet melder fra. De skal verken bli brudd, nedetid eller pakketap.
func TestWifiAvErIkkeBrudd(t *testing.T) {
	l := nyttLager(t.TempDir())
	m := nyMaaler(l)
	m.lokal = &Lokal{}
	t0 := time.Now().Add(-5 * time.Minute).Truncate(time.Minute)
	x := minuttSamler{start: t0}
	for i := range 40 {
		s := pingSvar{tid: t0.Add(time.Duration(i) * time.Second), maal: i % 2, ms: 30}
		if i >= 32 {
			s.ms = 0
		}
		m.registrer(&s)
		x.legg(s)
	}
	if !m.naa().Brudd {
		t.Fatal("prøven skal se ut som et brudd til maskinen melder at den er uten nett")
	}
	if m.avbrytUtenNett() {
		t.Error("åtte sekunder skal ikke tas vare på")
	}
	x.glemTap()
	if m.naa().Brudd || len(l.hvertBrudd(0)) != 0 {
		t.Errorf("Wi-Fi av ble til et brudd: %+v", l.hvertBrudd(0))
	}
	if mn, _ := sammendrag(x.buf, 0, nil); mn.N != 32 || mn.O != 0 || mn.L != 0 {
		t.Errorf("Wi-Fi av ble til nedetid eller pakketap: %+v", mn)
	}
}

func TestIngenVei(t *testing.T) {
	for _, nr := range []syscall.Errno{syscall.ENETUNREACH, syscall.EHOSTUNREACH, 10051} {
		if !ingenVei(nr) {
			t.Errorf("%v betyr at det ikke finnes noen vei ut", nr)
		}
	}
	if ingenVei(errors.New("noe annet")) || ingenVei(syscall.EACCES) {
		t.Error("andre feil sier ikke noe om nettet")
	}
}

func TestLinjePunkter(t *testing.T) {
	const t0 = 1_799_999_700 // delelig med 300
	var mm []Minutt
	for i := range int64(10) {
		mm = append(mm, Minutt{T: t0 + i*60, N: 12, A: 30, L: 1})
	}
	mm[2].A, mm[7].A, mm[7].L = 0, 200, 11
	p := linjePunkter(mm, "a", t0, 300)
	if len(p) != 2 || p[0] != [3]float64{t0, 30, 30} || p[1] != [3]float64{t0 + 300, 30, 200} {
		t.Errorf("ping: %v", p)
	}
	if p := linjePunkter(mm, "tap", t0, 300); len(p) != 2 || p[1] != [3]float64{t0 + 300, 3, 11} {
		t.Errorf("tap skal være snittet: %v", p)
	}
	if p := linjePunkter(mm, "tull", t0, 300); len(p) != 0 {
		t.Errorf("ukjent felt: %v", p)
	}
	tr := linjeTrafikk([]ForbrukTid{{T: t0, Ned: 450e6, Opp: 45e6, S: 3600, TN: 90, TO: 9}, {T: t0 + 3600, S: 5}}, t0)
	if len(tr) != 1 || tr[0] != [4]float64{t0, 1, 0.1, 90} {
		t.Errorf("trafikk: %v", tr)
	}
}

// Forbruket er stengt for andre på hjemmenettet, også i grafen.
func TestLinjeTrafikkBareLokalt(t *testing.T) {
	a := &App{lager: nyttLager(t.TempDir())}
	for adr, vent := range map[string]string{"127.0.0.1:5000": `"ok":true`, "192.168.1.40:5000": `"ok":false`} {
		r := httptest.NewRequest("GET", "/api/linje?f=ned&p=24t", nil)
		r.RemoteAddr = adr
		w := httptest.NewRecorder()
		a.apiLinje(w, r)
		if !strings.Contains(w.Body.String(), vent) {
			t.Errorf("%s: %s", adr, w.Body.String())
		}
	}
}

func TestTidligeMonstre(t *testing.T) {
	start := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	lag := func(n int) (mm []Minutt) {
		for i := range n {
			mm = append(mm, Minutt{T: start.Add(time.Duration(i) * time.Minute).Unix(), N: 12, A: float32(30 + i%3)})
		}
		return mm
	}
	if s := tidligeMonstre(lag(179), nil, time.UTC); s.Tekst != "" || s.Min != 179 {
		t.Errorf("under tre timer: %+v", s)
	}
	mm := lag(180)
	if s := tidligeMonstre(mm, nil, time.UTC); s.Tekst == "" || len(s.Liste) != 0 {
		t.Errorf("en jevn linje har ingen mønstre, men skal få en tekst: %+v", s)
	}
	for i := 10; i < 180; i += 20 {
		mm[i].K = 1
	}
	for i := 120; i < 180; i++ {
		mm[i].A = 50
	}
	s := tidligeMonstre(mm, nil, time.UTC)
	if len(s.Liste) != 2 || !strings.Contains(s.Liste[0].Tittel, "hvert 20. minutt") || !strings.Contains(s.Liste[1].Tittel, "kl. 12 og 13") {
		t.Errorf("fikk %+v", s)
	}
	for _, i := range []int{3, 9, 40, 47, 120, 171} { // tilfeldige tidspunkter
		mm[i].K = 1
	}
	if s := tidligeMonstre(mm, nil, time.UTC); strings.Contains(s.Liste[0].Tittel, "hvert") {
		t.Errorf("tilfeldige hakk er ikke en takt: %+v", s.Liste)
	}
	mm = lag(180)
	mm[5].K, mm[5].KS, mm[60].K, mm[60].KS = 4, 4, 4, 3
	if s := tidligeMonstre(mm, nil, time.UTC); len(s.Liste) != 1 || !strings.Contains(s.Liste[0].Tittel, "bytter satellitt") {
		t.Errorf("satellittbytter: %+v", s.Liste)
	}
}

func TestLinjeNaa(t *testing.T) {
	l := nyttLager(t.TempDir())
	na := time.Now().Truncate(time.Minute).Unix()
	for i := range int64(40) {
		l.leggTilMinutt(Minutt{T: na - (60-i)*60, N: 12, A: 30, AL: true})
	}
	if mm, _, annen := l.linjeNaa(0, 30); !annen || len(mm) != 40 {
		t.Errorf("på VPN skal linja som er i bruk, vises: %d %v", len(mm), annen)
	}
	for i := range int64(20) {
		l.leggTilMinutt(Minutt{T: na - (20-i)*60, N: 12, A: 30})
	}
	if mm, _, annen := l.linjeNaa(0, 20); annen || len(mm) != 20 {
		t.Errorf("med nok målinger fra Starlink er det bare de som gjelder: %d %v", len(mm), annen)
	}
}

func TestWifiKanalBaand(t *testing.T) {
	for _, x := range []struct {
		kanal int
		ny    bool
		vent  string
	}{{6, false, "2,4 GHz"}, {1, true, ""}, {6, true, "2,4 GHz"}, {44, true, "5 GHz"}, {149, false, "5 GHz"}, {149, true, ""}, {37, true, "6 GHz"}, {229, true, "6 GHz"}, {0, true, ""}} {
		if f := wifiKanalBaand(x.kanal, x.ny); f != x.vent {
			t.Errorf("kanal %d (ny %v): %q, ventet %q", x.kanal, x.ny, f, x.vent)
		}
	}
	if b := baandFraTekst("    SSID                   : 5 GHz\r\n    Band                   : 2.4 GHz\r\n    Channel : 1\r\n"); b != "2,4 GHz" {
		t.Errorf("båndet ble lest som %q", b)
	}
	if b := baandFraTekst("    Profil : 6 GHz\r\n    Kanal : 5\r\n"); b != "" {
		t.Errorf("navnet på nettet ble lest som bånd: %q", b)
	}
}

func TestNorgeDogn(t *testing.T) {
	var n norgeTallene
	if n.dogn() != nil {
		t.Error("ingenting er hentet")
	}
	rader := make([]string, 0, 24)
	for h := range 24 {
		rader = append(rader, fmt.Sprintf(`{"t":%d,"ping":%d}`, h, 30+(h+19)%24))
	}
	n.raa = []byte(`{"dogn":[` + strings.Join(rader[:11], ",") + `]}`)
	if n.dogn() != nil {
		t.Error("elleve timer er for lite")
	}
	n.raa = []byte(`{"dogn":[` + strings.Join(rader, ",") + `,{"t":99,"ping":1}]}`)
	if d := n.dogn(); d == nil || !d.Norge || d.Best != 5 || d.Treg != 4 || d.Timer != 24 {
		t.Errorf("fikk %+v", d)
	}
}
