package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func prove097(t *testing.T, godtatt bool) *App {
	t.Helper()
	a, err := nyApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if godtatt {
		a.cfg.Godtatt, a.cfg.VilkarNr = "2026-12-24", vilkarNr
	}
	return a
}

// Forbruket i huset skal ikke ut til andre på hjemmenettet, heller ikke gjennom minivinduet.
func TestMiniDataUtenForbrukForAndre(t *testing.T) {
	a := prove097(t, true)
	na := time.Now()
	forbruket.mu.Lock()
	gmlDager, gmlTid := forbruket.Dager, forbruket.tid
	forbruket.Dager, forbruket.tid = []ForbrukTid{{D: na.Format("2006-01-02"), Ned: 5e9, Opp: 1e9}}, na.Unix()
	forbruket.mu.Unlock()
	defer func() {
		forbruket.mu.Lock()
		forbruket.Dager, forbruket.tid = gmlDager, gmlTid
		forbruket.mu.Unlock()
	}()
	for adr, vil := range map[string]bool{"127.0.0.1:5000": true, "192.168.1.20:5000": false} {
		for _, sti := range []string{"/api/mini-data", "/api/mini-data?pc=1"} {
			r := httptest.NewRequest("GET", sti, nil)
			r.RemoteAddr = adr
			w := httptest.NewRecorder()
			a.apiMiniData(w, r)
			if har := strings.Contains(w.Body.String(), `"data"`); har != (vil && sti == "/api/mini-data") {
				t.Errorf("%s %s: forbruket var med: %v", adr, sti, har)
			}
			if !vil && strings.Contains(w.Body.String(), `"ned"`) && strings.HasSuffix(sti, "pc=1") {
				t.Errorf("%s: farten på maskinen kom ut", adr)
			}
		}
	}
}

// Før vilkårene er godtatt, lagres ingen adresse, og ingen får posisjonen.
func TestAdresseVenterPaaSamtykke(t *testing.T) {
	a := prove097(t, false)
	w := httptest.NewRecorder()
	a.apiMinAdresse(w, httptest.NewRequest("POST", "/api/min-adresse", nil), []byte(`{"navn":"Prøvegata 1","gate":"Prøvegata 1","kommune":"Horten","lat":59.41,"lon":10.48,"postnr":"3181"}`))
	if !strings.Contains(w.Body.String(), `"ok":false`) {
		t.Errorf("adressen ble tatt imot: %s", w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(a.dir, "adresse.json")); err == nil {
		t.Error("adressen ble lagret før samtykke")
	}
}

// Står klokka langt fram, ser alle dagene gamle ut. Da skal ingenting slettes av seg selv.
func TestRyddTrygtMedFeilKlokke(t *testing.T) {
	dir := t.TempDir()
	l := nyttLager(dir)
	os.MkdirAll(filepath.Join(dir, "maal"), 0o700)
	lag := func(fra, n int) {
		for i := 0; i < n; i++ {
			os.WriteFile(filepath.Join(dir, "maal", time.Now().AddDate(0, 0, -fra-i).Format("2006-01-02")+".jsonl"), []byte("{}\n"), 0o600)
		}
	}
	antall := func() int { e, _ := os.ReadDir(filepath.Join(dir, "maal")); return len(e) }
	lag(900, 20) // slik det ser ut når klokka er to og et halvt år foran
	l.ryddTrygt()
	if n := antall(); n != 20 {
		t.Fatalf("%d av 20 dager igjen", n)
	}
	lag(0, ryddMinst) // en uke med ferske dager: klokka stemmer
	l.ryddTrygt()
	if n := antall(); n != ryddMinst {
		t.Errorf("%d dager igjen, ventet %d", n, ryddMinst)
	}
}

// Kan ikke merket for «sendt til hit» leses, skal ingenting sendes.
func TestLesSendt(t *testing.T) {
	a := prove097(t, true)
	fil := filepath.Join(a.dir, "sendt.json")
	os.Remove(fil)
	if s, err := a.lesSendt(); err != nil || s.Time != 0 {
		t.Errorf("uten fil: %+v %v", s, err)
	}
	os.WriteFile(fil, []byte("{ødelagt"), 0o600)
	if s, err := a.lesSendt(); err != nil || time.Now().Unix()-s.Time > 3700 {
		t.Errorf("ødelagt fil skal gi «fra nå av»: %+v %v", s, err)
	}
	os.Remove(fil)
	os.Mkdir(fil, 0o700) // en mappe med samme navn: verken lese eller skrive går
	if _, err := a.lesSendt(); err == nil {
		t.Error("lesefeilen ble borte")
	}
	if a.startKoNaa() == nil {
		t.Error("skrivefeilen ble borte")
	}
	a.cfg.IkkeDel, a.cfg.Postnr = true, "3181"
	if ok, hvorfor := a.bruk([]byte(`{"deler":true}`)); ok || hvorfor == "" || !a.cfg.IkkeDel {
		t.Errorf("delingen ble slått på uten at merket var skrevet: %v %q", ok, hvorfor)
	}
}

type dovPinger struct{}

func (dovPinger) ping(net.IP, uint16, time.Duration) (time.Duration, error) {
	return 0, errors.New("sperret")
}

// Er det bare vanlig ping som er sperret, byttes metoden, og det falske bruddet kommer ikke i loggen.
func TestSperretPingErIkkeBrudd(t *testing.T) {
	l := nyttLager(t.TempDir())
	m := nyMaaler(l)
	m.p, m.metode = dovPinger{}, "icmp"
	meldt := ""
	m.vedMetode = func(s string) { meldt = s }
	t0 := time.Now().Add(-20 * time.Second)
	falt := func(i int) { m.registrer(&pingSvar{maal: i % 2, tid: t0.Add(time.Duration(i) * time.Second)}) }
	for i := 0; i < 5; i++ {
		falt(i)
	}
	ja, nei := func(context.Context) bool { return true }, func(context.Context) bool { return false }
	for i := 0; i < 5; i++ { // linja er nede: ingenting byttes, uansett hvor lenge det varer
		m.sjekkSperret(context.Background(), nei)
	}
	if m.hentMetode() != "icmp" || !m.naa().Brudd {
		t.Fatal("et ekte brudd ble tatt for sperret ping")
	}
	m.sjekkSperret(context.Background(), ja)
	m.sjekkSperret(context.Background(), ja)
	if m.hentMetode() != "icmp" {
		t.Fatal("byttet for tidlig")
	}
	m.sjekkSperret(context.Background(), ja)
	if m.hentMetode() != "tcp" || meldt != "tcp" || !m.byttet.Load() || m.naa().Brudd || len(l.hvertBrudd(0)) != 0 {
		t.Errorf("metode %s, meldt %q, brudd %v, i loggen %d", m.hentMetode(), meldt, m.naa().Brudd, len(l.hvertBrudd(0)))
	}

	// Mens oppstarten venter på det første svaret, byttes det før det i det hele tatt blir et brudd (0.9.8).
	n := nyMaaler(l)
	n.p, n.metode = dovPinger{}, "icmp"
	for i := 0; i < 5; i++ { // pingene svarer, og ingen venter: ingenting å bytte
		n.sjekkSperret(context.Background(), ja)
	}
	n.starter.Store(true)
	n.sjekkSperret(context.Background(), ja)
	n.sjekkSperret(context.Background(), ja)
	n.sjekkSperret(context.Background(), nei) // nettet er nede: tellingen begynner på nytt
	n.sjekkSperret(context.Background(), ja)
	n.sjekkSperret(context.Background(), ja)
	if n.hentMetode() != "icmp" {
		t.Fatal("byttet uten tre svar på rad")
	}
	n.sjekkSperret(context.Background(), ja)
	if n.hentMetode() != "tcp" || !n.byttet.Load() || n.naa().Brudd || len(l.hvertBrudd(0)) != 0 {
		t.Errorf("under oppstart: metode %s, brudd %v, i loggen %d", n.hentMetode(), n.naa().Brudd, len(l.hvertBrudd(0)))
	}
}

// Klokka stilles to timer tilbake: minuttene skal fortsatt lagres.
func TestMinuttSamlerKlokkaTilbake(t *testing.T) {
	t0 := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	x := minuttSamler{start: t0}
	x.legg(pingSvar{ms: 30, tid: t0.Add(5 * time.Second)})
	n := 0
	for i := 0; i < 180; i++ {
		n += len(x.legg(pingSvar{ms: 30, tid: t0.Add(-2*time.Hour + time.Duration(i)*time.Second)}))
	}
	n += len(x.alt())
	if n != 3 {
		t.Errorf("%d minutter, ventet 3", n)
	}
	// En etternøler fra forrige minutt er ikke en klokke som er stilt.
	y := minuttSamler{start: t0}
	y.legg(pingSvar{ms: 30, tid: t0.Add(50 * time.Second)})
	y.legg(pingSvar{ms: 30, tid: t0.Add(61 * time.Second)})
	y.legg(pingSvar{ms: 30, tid: t0.Add(59 * time.Second)})
	if ut := y.alt(); len(ut) != 2 || len(ut[0].buf) != 2 {
		t.Errorf("etternøleren havnet feil: %+v", ut)
	}
}

// Ett mål som aldri svarer, skal ikke gi hakk på linja.
func TestDoedtMaalGirIkkeHakk(t *testing.T) {
	t0 := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	var buf []pingSvar
	for i := 0; i < 60; i++ {
		s := pingSvar{maal: i % 2, tid: t0.Add(time.Duration(i) * time.Second)}
		if s.maal == 0 {
			s.ms = 25
		}
		buf = append(buf, s)
	}
	mn, _ := sammendrag(buf, 0, nil)
	if mn.K != 0 || mn.L != 0 {
		t.Errorf("hakk %d, tap %v", mn.K, mn.L)
	}
}

func TestOppetidRundesNed(t *testing.T) {
	for _, x := range []struct{ ute, alt, vil float64 }{{0, 86400, 100}, {1, 30 * 86400, 99.999}, {86400, 86400, 0}, {90000, 86400, 0}, {0, 0, 0}} {
		if v := oppetidPst(x.ute, x.alt); v != x.vil {
			t.Errorf("%v av %v: %v, ventet %v", x.ute, x.alt, v, x.vil)
		}
	}
}

func TestKorteBruddErPakketap(t *testing.T) {
	na := int64(1_800_000_030)
	var mm []Minutt
	for i := int64(1); i <= 10; i++ {
		mm = append(mm, Minutt{T: na - na%60 - 60*i, A: 40, J: 8, L: 10, O: 6, N: 24})
	}
	if tap, _, _, ok := tiMinutter(mm, na); !ok || tap != 10 {
		t.Errorf("mange korte brudd ble ikke vurdert: %v %v", tap, ok)
	}
}

// Mange som spør samtidig, og en nettside som er nede, skal ikke gi mange forespørsler.
func TestSideHentesSjelden(t *testing.T) {
	sideMu.Lock()
	gml := sideLagr
	sideLagr = map[string]sideSvar{}
	sideMu.Unlock()
	defer func() { sideMu.Lock(); sideLagr = gml; sideMu.Unlock() }()
	n := 0
	nede := func(context.Context, string, int64) ([]byte, error) { n++; return nil, errors.New("nede") }
	for i := 0; i < 5; i++ {
		if _, ok := hentSide(context.Background(), "personvern", nede); ok {
			t.Fatal("ok uten svar")
		}
	}
	if n != 1 {
		t.Errorf("%d forespørsler etter en feil, ventet 1", n)
	}
	a := prove097(t, false)
	w := httptest.NewRecorder()
	a.apiSide(w, httptest.NewRequest("GET", "/api/side?navn=nyheter", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ok":false`) {
		t.Errorf("siden ble hentet før samtykke: %s", w.Body.String())
	}
}

func TestLoggenBytterFil(t *testing.T) {
	p := filepath.Join(t.TempDir(), "vakt.log")
	l, err := aapneLogg(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { l.f.Close() }()
	l.maks = 50
	for i := 0; i < 10; i++ {
		l.Write([]byte("en linje i loggen\n"))
	}
	if st, err := os.Stat(p); err != nil || st.Size() > 100 {
		t.Errorf("loggen er ikke delt: %v %v", st, err)
	}
	if _, err := os.Stat(p + ".1"); err != nil {
		t.Error("den gamle loggen mangler")
	}
}
