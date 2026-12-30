package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 0.9.3: tester for det som SKAL avvises. Før var bare den vellykkede veien prøvd.

func signertManifest(t *testing.T, priv ed25519.PrivateKey, m manifest) (raw, sigHex []byte) {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return raw, []byte(hex.EncodeToString(ed25519.Sign(priv, raw)))
}

func TestManifestAvvises(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	gammel := manifestFil
	manifestFil = filepath.Join(t.TempDir(), "manifest.txt")
	defer func() { manifestFil = gammel }()
	na := time.Now().UTC()
	tid := func(d time.Duration) string { return na.Add(d).Format(time.RFC3339) }
	god := manifest{App: "starlink-vakt", Versjon: "9.9.9", Nr: 999, Utgitt: tid(-time.Hour), Utloper: tid(24 * time.Hour)}

	raw, sig := signertManifest(t, priv, god)
	if m, err := sjekkManifest(pub, raw, sig); err != nil || m.Nr != 999 {
		t.Fatalf("gyldig manifest ble avvist: %v", err)
	}
	// Én endret byte i innholdet, eller en signatur fra en annen nøkkel, skal ikke gå.
	endret := bytes.Replace(raw, []byte("999"), []byte("998"), 1)
	if _, err := sjekkManifest(pub, endret, sig); err == nil {
		t.Error("endret innhold med gammel signatur ble godtatt")
	}
	_, annen, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := sjekkManifest(pub, raw, []byte(hex.EncodeToString(ed25519.Sign(annen, raw)))); err == nil {
		t.Error("signatur fra en annen nøkkel ble godtatt")
	}
	for _, s := range []string{"", "ikke-hex", "00"} {
		if _, err := sjekkManifest(pub, raw, []byte(s)); err == nil {
			t.Errorf("signaturen %q ble godtatt", s)
		}
	}
	for navn, m := range map[string]manifest{
		"feil program":      {App: "noe-annet", Nr: 999, Utgitt: tid(-time.Hour), Utloper: tid(time.Hour)},
		"utløpt":            {App: "starlink-vakt", Nr: 999, Utgitt: tid(-time.Hour), Utloper: tid(-time.Minute)},
		"uten utløp":        {App: "starlink-vakt", Nr: 999, Utgitt: tid(-time.Hour)},
		"utgitt i framtida": {App: "starlink-vakt", Nr: 999, Utgitt: tid(72 * time.Hour), Utloper: tid(96 * time.Hour)},
		"eldre enn sett":    {App: "starlink-vakt", Nr: 999, Utgitt: tid(-2 * time.Hour), Utloper: tid(time.Hour)},
	} {
		r, s := signertManifest(t, priv, m)
		if _, err := sjekkManifest(pub, r, s); err == nil {
			t.Errorf("%s: manifestet ble godtatt", navn)
		}
	}
	// Det samme manifestet som sist skal fortsatt gå (programmet spør hver time).
	if _, err := sjekkManifest(pub, raw, sig); err != nil {
		t.Errorf("samme manifest en gang til ble avvist: %v", err)
	}
}

type fastSvar struct{ kropp []byte }

func (f fastSvar) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(f.kropp)), Header: http.Header{}}, nil
}

func TestInstallerAvviserFil(t *testing.T) {
	for _, f := range []fil{
		{Navn: "../ond", Str: 10, SHA256: "00"},
		{Navn: "mappe/fil", Str: 10, SHA256: "00"},
		{Navn: `mappe\fil`, Str: 10, SHA256: "00"},
		{Navn: "c:fil", Str: 10, SHA256: "00"},
		{Navn: "fil", Str: 0, SHA256: "00"},
		{Navn: "fil", Str: maksFil + 1, SHA256: "00"},
	} {
		m := &manifest{Nr: 999, Filer: map[string]fil{osNavn(): f}}
		if err := installer(context.Background(), m); err == nil || !strings.Contains(err.Error(), "ugyldig fil") {
			t.Errorf("%+v: ventet «ugyldig fil», fikk %v", f, err)
		}
	}
	if err := installer(context.Background(), &manifest{Nr: 999, Filer: map[string]fil{"annet-system": {Navn: "fil", Str: 10}}}); err == nil {
		t.Error("manifest uten fil for dette systemet ble godtatt")
	}
	// Fila kommer fram hel, men er ikke den manifestet lover: den skal aldri prøves eller byttes inn.
	gammel := filKlient
	filKlient = &http.Client{Transport: fastSvar{kropp: []byte("ikke programmet")}}
	defer func() { filKlient = gammel }()
	m := &manifest{Nr: 999, Filer: map[string]fil{osNavn(): {Navn: "fil", Str: 15, SHA256: strings.Repeat("ab", 32)}}}
	if err := installer(context.Background(), m); err == nil || !strings.Contains(err.Error(), "stemmer ikke") {
		t.Errorf("feil kontrollsum: ventet avvisning, fikk %v", err)
	}
	m.Filer[osNavn()] = fil{Navn: "fil", Str: 5, SHA256: strings.Repeat("ab", 32)}
	if err := installer(context.Background(), m); err == nil {
		t.Error("fil som er større enn manifestet sier, ble godtatt")
	}
}

func TestVaktTilgang(t *testing.T) {
	gammel := oppsett.fil
	oppsett.fil = "" // ingen oppsettkode gjelder
	defer func() { oppsett.fil = gammel }()
	for _, p := range []struct {
		navn, vert, fra string
		lan             bool
		kode            int
	}{
		{"maskinen selv", "127.0.0.1:8790", "127.0.0.1:50000", false, 200},
		{"localhost", "localhost:8790", "127.0.0.1:50000", false, 200},
		{"fremmed vertsnavn fra maskinen (DNS-rebinding)", "ond.example:8790", "127.0.0.1:50000", false, 403},
		{"fremmed vertsnavn fra maskinen, hjemmenett på", "ond.example:8790", "127.0.0.1:50000", true, 403},
		{"hjemmenettet når visning er av", "192.168.1.5:8790", "192.168.1.9:50000", false, 403},
		{"hjemmenettet når visning er på", "192.168.1.5:8790", "192.168.1.9:50000", true, 200},
		{"fremmed vertsnavn fra hjemmenettet", "ond.example:8790", "192.168.1.9:50000", true, 403},
		{"loopback-navn fra hjemmenettet når visning er av", "127.0.0.1:8790", "192.168.1.9:50000", false, 403},
		{"offentlig avsender", "192.168.1.5:8790", "8.8.8.8:50000", true, 403},
	} {
		a := &App{port: 8790}
		a.cfg.LAN = p.lan
		a.cfg.Godtatt, a.cfg.VilkarNr = "2026-01-01", vilkarNr
		h := a.vakt(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
		r := httptest.NewRequest("GET", "http://"+p.vert+"/api/status", nil)
		r.RemoteAddr = p.fra
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != p.kode {
			t.Errorf("%s: fikk %d, ventet %d", p.navn, w.Code, p.kode)
		}
	}
}

// Andre på hjemmenettet skal ikke se trafikken akkurat nå: det er det samme som forbruket.
func TestForAndreSkjulerTrafikk(t *testing.T) {
	l := LokalStatus{Ruter: "192.168.1.1", Dish: &DishStatus{Ned: 42, Opp: 7, Sw: "x"}}
	ut := l.forAndre(false)
	if ut.Dish == nil || ut.Dish.Ned != 0 || ut.Dish.Opp != 0 || ut.Dish.Sw != "x" || ut.Ruter != "" {
		t.Errorf("forAndre ga %+v", ut.Dish)
	}
	if l.Dish.Ned != 42 {
		t.Error("forAndre endret originalen")
	}
}

// Fem feil bruker opp koden for godt. En omstart skal ikke gi fem nye forsøk.
func TestKodeSlettesEtterFemFeil(t *testing.T) {
	fil := filepath.Join(t.TempDir(), "oppsettkode.txt")
	os.WriteFile(fil, []byte("123456"), 0o600)
	o := &oppsettKode{fil: fil}
	for i := 0; i < kodeForsok; i++ {
		if _, ok := o.prov("000000"); ok {
			t.Fatal("feil kode ble godtatt")
		}
	}
	if _, err := os.Stat(fil); err == nil {
		t.Error("kodefila ligger igjen etter fem feil")
	}
	if _, ok := (&oppsettKode{fil: fil}).prov("123456"); ok {
		t.Error("koden virket igjen etter «omstart»")
	}
}

// Ett mål som ikke svarer mens det andre svarer, er ikke pakketap på linja.
func TestDoedtMaalGirIkkePakketap(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	var buf []pingSvar
	for i := 0; i < 30; i++ {
		buf = append(buf, pingSvar{maal: 0, ms: 0, oppe: true, tid: t0.Add(time.Duration(2*i) * time.Second)})
		buf = append(buf, pingSvar{maal: 1, ms: 30, tid: t0.Add(time.Duration(2*i+1) * time.Second)})
	}
	mn, _ := sammendrag(buf, 0, nil)
	if mn.L != 0 || mn.O != 0 || mn.LA < 99 || mn.LB != 0 {
		t.Errorf("dødt mål: L=%v O=%v LA=%v LB=%v, ventet L=0 og LA=100", mn.L, mn.O, mn.LA, mn.LB)
	}
	// Taper begge målene litt, er det linja: da skal tapet stå.
	buf = buf[:0]
	for i := 0; i < 30; i++ {
		tapt := i%5 == 0
		for maal := 0; maal < 2; maal++ {
			s := pingSvar{maal: maal, ms: 30, tid: t0.Add(time.Duration(2*i+maal) * time.Second)}
			if tapt {
				s.ms, s.oppe = 0, true
			}
			buf = append(buf, s)
		}
	}
	if mn, _ := sammendrag(buf, 0, nil); mn.L < 15 {
		t.Errorf("tap mot begge mål: L=%v, ventet rundt 20", mn.L)
	}
}

// Tunge lesekall fra hjemmenettet: høyst to om gangen. Maskinen selv er ikke begrenset.
func TestTungForAndre(t *testing.T) {
	h := tungForAndre(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	kall := func(fra string) int {
		r := httptest.NewRequest("GET", "http://192.168.1.5:8790/api/serie", nil)
		r.RemoteAddr = fra
		w := httptest.NewRecorder()
		h(w, r)
		return w.Code
	}
	if k := kall("192.168.1.9:50000"); k != 200 {
		t.Fatalf("ledig: fikk %d", k)
	}
	tungeKall <- struct{}{}
	tungeKall <- struct{}{}
	defer func() { <-tungeKall; <-tungeKall }()
	if k := kall("192.168.1.9:50000"); k != http.StatusTooManyRequests {
		t.Errorf("fullt: fikk %d, ventet 429", k)
	}
	if k := kall("127.0.0.1:50000"); k != 200 {
		t.Errorf("maskinen selv ble stoppet: %d", k)
	}
}

func TestSkrivefeilMeldes(t *testing.T) {
	skriveFeilSist.Store(0)
	if skrivefeilNaa() {
		t.Fatal("skrivefeil uten at noe har feilet")
	}
	// En mappe som ikke finnes: skrivingen feiler, og det skal huskes.
	if err := skrivTrygt(filepath.Join(t.TempDir(), "finnes-ikke", "fil.json"), []byte("{}")); err == nil {
		t.Fatal("skriving til mappe som ikke finnes, gikk bra")
	}
	if !skrivefeilNaa() {
		t.Error("skrivefeilen ble ikke meldt")
	}
	skriveFeilSist.Store(0)
}
