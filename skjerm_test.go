package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Testene for skjermbildepakken (1.0.0): bare en riktig signert pakke tas i bruk, og skjermbildet i programfila
// kommer tilbake når en pakke ikke virker.

func lagSkjermZip(t *testing.T, filer map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for navn, innhold := range filer {
		w, err := z.Create(navn)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(innhold))
	}
	z.Close()
	return b.Bytes()
}

var godSkjerm = map[string]string{"index.html": "<!doctype html>ny", "app.js": "// ny", "style.css": "body{}"}

func lagSkjermInfo(t *testing.T, priv ed25519.PrivateKey, pakke []byte, endre func(*skjermInfo)) (raw, sig []byte) {
	t.Helper()
	sum := sha256.Sum256(pakke)
	m := skjermInfo{App: skjermApp, Nr: 7, Api: skjermApi, Andel: 100, Navn: "skjerm-7.zip", SHA256: hex.EncodeToString(sum[:]), Str: int64(len(pakke)),
		Utgitt: time.Now().UTC().Format(time.RFC3339), Utloper: time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)}
	if endre != nil {
		endre(&m)
	}
	raw, _ = json.Marshal(m)
	return raw, []byte(hex.EncodeToString(ed25519.Sign(priv, raw)))
}

func testNokkel(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	gammel := skjermPubHex
	skjermPubHex = hex.EncodeToString(pub)
	t.Cleanup(func() { skjermPubHex = gammel })
	return pub, priv
}

func TestSkjermInfoAvvises(t *testing.T) {
	pub, priv := testNokkel(t)
	_, annen, _ := ed25519.GenerateKey(nil)
	pakke := lagSkjermZip(t, godSkjerm)
	raw, sig := lagSkjermInfo(t, priv, pakke, nil)
	if m, err := sjekkSkjermInfo(pub, raw, sig, true); err != nil || m.Nr != 7 {
		t.Fatalf("riktig signert manifest ble avvist: %v", err)
	}
	if _, err := sjekkSkjermInfo(pub, raw, []byte("00"), true); err == nil {
		t.Error("manifest uten gyldig signatur ble godtatt")
	}
	feilRaw, feilSig := lagSkjermInfo(t, annen, pakke, nil)
	if _, err := sjekkSkjermInfo(pub, feilRaw, feilSig, true); err == nil {
		t.Error("manifest signert med en annen nøkkel ble godtatt")
	}
	endret := bytes.Replace(raw, []byte(`"nr":7`), []byte(`"nr":8`), 1)
	if _, err := sjekkSkjermInfo(pub, endret, sig, true); err == nil {
		t.Error("manifest som er endret etter signering, ble godtatt")
	}
	for navn, endre := range map[string]func(*skjermInfo){
		"feil program":       func(m *skjermInfo) { m.App = "starlink-vakt" },
		"feil api":           func(m *skjermInfo) { m.Api = skjermApi + 1 },
		"utløpt":             func(m *skjermInfo) { m.Utloper = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339) },
		"utgitt langt fram":  func(m *skjermInfo) { m.Utgitt = time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339) },
		"nummer null":        func(m *skjermInfo) { m.Nr = 0 },
		"filnavn med mappe":  func(m *skjermInfo) { m.Navn = "../skjerm-7.zip" },
		"filnavn annet sted": func(m *skjermInfo) { m.Navn = "starlink-vakt-windows-amd64.exe" },
		"for stor":           func(m *skjermInfo) { m.Str = maksSkjerm + 1 },
		"uten størrelse":     func(m *skjermInfo) { m.Str = 0 },
		"kort kontrollsum":   func(m *skjermInfo) { m.SHA256 = "ab" },
	} {
		r, s := lagSkjermInfo(t, priv, pakke, endre)
		if _, err := sjekkSkjermInfo(pub, r, s, true); err == nil {
			t.Errorf("%s: manifestet ble godtatt", navn)
		}
	}
	// Et lagret manifest som er utløpt, skal fortsatt kunne leses ved start.
	r, s := lagSkjermInfo(t, priv, pakke, func(m *skjermInfo) { m.Utloper = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339) })
	if _, err := sjekkSkjermInfo(pub, r, s, false); err != nil {
		t.Errorf("lagret, utløpt manifest ble avvist ved start: %v", err)
	}
}

// Manifestet for programmet og manifestet for skjermbildet kan ikke forveksles, selv om de er signert med samme nøkkel.
func TestSkjermOgProgramForvekslesIkke(t *testing.T) {
	pub, priv := testNokkel(t)
	raw, sig := lagSkjermInfo(t, priv, lagSkjermZip(t, godSkjerm), nil)
	if _, err := sjekkManifest(pub, raw, sig); err == nil {
		t.Error("manifestet for skjermbildet ble godtatt som programoppdatering")
	}
	prog, _ := json.Marshal(manifest{App: "starlink-vakt", Versjon: "9.9.9", Nr: 999, Utgitt: time.Now().UTC().Format(time.RFC3339),
		Utloper: time.Now().Add(time.Hour).UTC().Format(time.RFC3339), Andel: 100, Filer: map[string]fil{}})
	if _, err := sjekkSkjermInfo(pub, prog, []byte(hex.EncodeToString(ed25519.Sign(priv, prog))), true); err == nil {
		t.Error("manifestet for programmet ble godtatt som skjermbilde")
	}
}

func TestSkjermPakkeAvvises(t *testing.T) {
	if f, err := pakkUtSkjerm(lagSkjermZip(t, godSkjerm)); err != nil || string(f["app.js"]) != "// ny" {
		t.Fatalf("god pakke ble avvist: %v", err)
	}
	med := func(navn, innhold string) map[string]string {
		m := map[string]string{navn: innhold}
		for k, v := range godSkjerm {
			m[k] = v
		}
		return m
	}
	for navn, filer := range map[string]map[string]string{
		"sti oppover":      med("../ond.js", "x"),
		"undermappe":       med("mappe/fil.js", "x"),
		"bakoverstrek":     med(`mappe\fil.js`, "x"),
		"program":          med("ond.exe", "x"),
		"skript uten type": med("ond", "x"),
		"store bokstaver":  med("Ond.JS", "x"),
		"skjult fil":       med(".htaccess", "x"),
		"for stor fil":     med("stor.js", strings.Repeat("x", maksSkjermFil+1)),
		"mangler forsiden": {"app.js": "x", "style.css": "x"},
		"tom forside":      {"index.html": "", "app.js": "x", "style.css": "x"},
	} {
		if _, err := pakkUtSkjerm(lagSkjermZip(t, filer)); err == nil {
			t.Errorf("%s: pakken ble godtatt", navn)
		}
	}
	if _, err := pakkUtSkjerm([]byte("ikke en pakke")); err == nil {
		t.Error("søppel ble godtatt som pakke")
	}
}

func taIBrukTest(t *testing.T, s *skjerm, priv ed25519.PrivateKey, nr int) {
	t.Helper()
	pakke := lagSkjermZip(t, godSkjerm)
	raw, sig := lagSkjermInfo(t, priv, pakke, func(m *skjermInfo) { m.Nr = nr })
	m, err := sjekkSkjermInfo(priv.Public().(ed25519.PublicKey), raw, sig, true)
	if err != nil {
		t.Fatal(err)
	}
	filer, _ := pakkUtSkjerm(pakke)
	if err := s.taIBruk(m, raw, sig, pakke, filer); err != nil {
		t.Fatal(err)
	}
}

// En pakke der siden aldri melder at den kom opp, forkastes, og skjermbildet i programfila vises igjen.
func TestSkjermReserveEtterForsok(t *testing.T) {
	_, priv := testNokkel(t)
	s := &skjerm{}
	s.start(t.TempDir())
	taIBrukTest(t, s, priv, 7)
	if b, ok := s.fil("index.html"); !ok || string(b) != "<!doctype html>ny" || s.aktivtNr() != 7 {
		t.Fatal("pakken ble ikke tatt i bruk")
	}
	for i := 0; i < skjermForsok; i++ {
		s.sideAapnet()
		if _, ok := s.fil("index.html"); !ok {
			t.Fatalf("pakken ble forkastet for tidlig, etter %d åpninger", i+1)
		}
	}
	s.sideAapnet()
	if _, ok := s.fil("index.html"); ok || s.aktivtNr() != innebygdSkjermNr() {
		t.Fatal("pakken er fortsatt i bruk etter for mange åpninger uten svar")
	}
	for _, f := range []string{"skjerm.zip", "skjerm.json", "skjerm.sig"} {
		if _, err := os.Stat(filepath.Join(s.dir, f)); err == nil {
			t.Errorf("%s ligger igjen etter at pakken ble forkastet", f)
		}
	}
	// Den samme pakken hentes ikke en gang til, heller ikke etter omstart.
	ny := &skjerm{}
	ny.start(s.dir)
	raw, sig := lagSkjermInfo(t, priv, lagSkjermZip(t, godSkjerm), nil)
	m, _ := sjekkSkjermInfo(priv.Public().(ed25519.PublicKey), raw, sig, true)
	if vil, _ := ny.vilHa(m); vil {
		t.Error("en pakke som har feilet her, ville blitt hentet på nytt")
	}
}

func TestSkjermReserveEtterFrist(t *testing.T) {
	_, priv := testNokkel(t)
	gammel := skjermFrist
	skjermFrist = 30 * time.Millisecond
	defer func() { skjermFrist = gammel }()
	s := &skjerm{}
	taIBrukTest(t, s, priv, 7)
	s.sideAapnet()
	time.Sleep(200 * time.Millisecond)
	if _, ok := s.fil("index.html"); ok {
		t.Fatal("pakken er fortsatt i bruk selv om siden ikke meldte seg innen fristen")
	}
}

func TestSkjermBekreftes(t *testing.T) {
	_, priv := testNokkel(t)
	gammel := skjermFrist
	skjermFrist = 30 * time.Millisecond
	defer func() { skjermFrist = gammel }()
	dir := t.TempDir()
	s := &skjerm{}
	s.start(dir)
	taIBrukTest(t, s, priv, 7)
	if !s.bekreft(7) {
		t.Error("en side som ble hentet før pakken kom, fikk ikke beskjed om å laste på nytt")
	}
	s.sideAapnet()
	if s.bekreft(6) != true {
		t.Error("en side fra et annet skjermbilde fikk ikke beskjed om å laste på nytt")
	}
	if s.bekreft(7) {
		t.Error("riktig side ble bedt om å laste på nytt")
	}
	time.Sleep(150 * time.Millisecond)
	for i := 0; i < 10; i++ {
		s.sideAapnet()
	}
	if _, ok := s.fil("index.html"); !ok {
		t.Fatal("en bekreftet pakke ble forkastet")
	}
	// Etter omstart leses pakken fra disken og er fortsatt bekreftet.
	ny := &skjerm{}
	ny.start(dir)
	if b, ok := ny.fil("app.js"); !ok || string(b) != "// ny" || !ny.t.Ok {
		t.Fatal("pakken ble ikke lest tilbake etter omstart")
	}
}

// Det som ligger på disken, er ikke til å stole på: alt sjekkes mot signaturen ved hver start.
func TestSkjermLagretSjekkesVedStart(t *testing.T) {
	_, priv := testNokkel(t)
	for navn, oedelegg := range map[string]func(dir string){
		"pakken er byttet": func(d string) {
			os.WriteFile(filepath.Join(d, "skjerm.zip"), lagSkjermZip(t, map[string]string{"index.html": "ond", "app.js": "ond", "style.css": "x"}), 0o600)
		},
		"pakken mangler":       func(d string) { os.Remove(filepath.Join(d, "skjerm.zip")) },
		"signaturen er byttet": func(d string) { os.WriteFile(filepath.Join(d, "skjerm.sig"), []byte(strings.Repeat("ab", 64)), 0o600) },
		"manifestet er endret": func(d string) {
			b, _ := os.ReadFile(filepath.Join(d, "skjerm.json"))
			os.WriteFile(filepath.Join(d, "skjerm.json"), bytes.Replace(b, []byte(`"andel":100`), []byte(`"andel":99`), 1), 0o600)
		},
		"signert med annen nøkkel": func(d string) {
			_, annen, _ := ed25519.GenerateKey(nil)
			z := lagSkjermZip(t, godSkjerm)
			raw, sig := lagSkjermInfo(t, annen, z, nil)
			os.WriteFile(filepath.Join(d, "skjerm.zip"), z, 0o600)
			os.WriteFile(filepath.Join(d, "skjerm.json"), raw, 0o600)
			os.WriteFile(filepath.Join(d, "skjerm.sig"), sig, 0o600)
		},
	} {
		dir := t.TempDir()
		s := &skjerm{}
		s.start(dir)
		taIBrukTest(t, s, priv, 7)
		oedelegg(dir)
		ny := &skjerm{}
		ny.start(dir)
		if _, ok := ny.fil("index.html"); ok || ny.aktivtNr() != innebygdSkjermNr() {
			t.Errorf("%s: det lagrede skjermbildet ble likevel brukt", navn)
		}
	}
	// En pakke som er eldre enn skjermbildet i programfila, brukes ikke (en ny programfila har nyere sider).
	dir := t.TempDir()
	s := &skjerm{}
	s.start(dir)
	taIBrukTest(t, s, priv, innebygdSkjermNr())
	ny := &skjerm{}
	ny.start(dir)
	if _, ok := ny.fil("index.html"); ok {
		t.Error("en pakke som ikke er nyere enn skjermbildet i programfila, ble brukt")
	}
}

type skjermServer map[string][]byte

func (s skjermServer) RoundTrip(r *http.Request) (*http.Response, error) {
	b, ok := s[r.URL.Path]
	if !ok {
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b)), Header: http.Header{}}, nil
}

func medSkjermServer(t *testing.T, s skjermServer) {
	t.Helper()
	g1, g2 := oppdKlient, filKlient
	oppdKlient, filKlient = &http.Client{Transport: s}, &http.Client{Transport: s}
	t.Cleanup(func() { oppdKlient, filKlient = g1, g2 })
}

// Hele veien: hente, kontrollere og ta i bruk. Og at ingenting skjer når noe ikke stemmer.
func TestHentSkjerm(t *testing.T) {
	_, priv := testNokkel(t)
	pakke := lagSkjermZip(t, godSkjerm)
	raw, sig := lagSkjermInfo(t, priv, pakke, nil)
	api := "/vakt/skjerm-1"
	nyApp := func() *App {
		a := &App{}
		a.cfg.ID = "test-enhet"
		a.skjerm.start(t.TempDir())
		return a
	}
	ctx := context.Background()

	// Ingen pakke lagt ut: ingen feil, og skjermbildet i programfila vises.
	medSkjermServer(t, skjermServer{})
	a := nyApp()
	if err := a.hentSkjerm(ctx, false); err != nil || a.skjerm.aktivtNr() != innebygdSkjermNr() {
		t.Fatalf("uten pakke på serveren: %v, skjermbilde %d", err, a.skjerm.aktivtNr())
	}

	// Riktig pakke tas i bruk.
	medSkjermServer(t, skjermServer{api + ".json": raw, api + ".sig": sig, "/vakt/skjerm-7.zip": pakke})
	a = nyApp()
	if err := a.hentSkjerm(ctx, false); err != nil {
		t.Fatal(err)
	}
	if b, ok := a.skjerm.fil("index.html"); !ok || string(b) != "<!doctype html>ny" || a.skjerm.aktivtNr() != 7 {
		t.Fatal("riktig pakke ble ikke tatt i bruk")
	}

	// Pakken på serveren er byttet ut etter signering.
	medSkjermServer(t, skjermServer{api + ".json": raw, api + ".sig": sig, "/vakt/skjerm-7.zip": lagSkjermZip(t, map[string]string{"index.html": "ond", "app.js": "ond", "style.css": "ond!"})})
	a = nyApp()
	if err := a.hentSkjerm(ctx, false); err == nil || a.skjerm.aktivtNr() != innebygdSkjermNr() {
		t.Error("en pakke med feil kontrollsum ble tatt i bruk")
	}

	// Manifestet er signert av en annen.
	_, annen, _ := ed25519.GenerateKey(nil)
	fRaw, fSig := lagSkjermInfo(t, annen, pakke, nil)
	medSkjermServer(t, skjermServer{api + ".json": fRaw, api + ".sig": fSig, "/vakt/skjerm-7.zip": pakke})
	a = nyApp()
	if err := a.hentSkjerm(ctx, false); err == nil || a.skjerm.aktivtNr() != innebygdSkjermNr() {
		t.Error("en pakke signert med en annen nøkkel ble tatt i bruk")
	}

	// Pause, og en andel på 0, holder pakken tilbake. Den som ber om det selv, får den likevel ved andel 0.
	pRaw, pSig := lagSkjermInfo(t, priv, pakke, func(m *skjermInfo) { m.Pause = true })
	medSkjermServer(t, skjermServer{api + ".json": pRaw, api + ".sig": pSig, "/vakt/skjerm-7.zip": pakke})
	a = nyApp()
	if a.hentSkjerm(ctx, true); a.skjerm.aktivtNr() != innebygdSkjermNr() {
		t.Error("en pakke på pause ble tatt i bruk")
	}
	nRaw, nSig := lagSkjermInfo(t, priv, pakke, func(m *skjermInfo) { m.Andel = 0 })
	medSkjermServer(t, skjermServer{api + ".json": nRaw, api + ".sig": nSig, "/vakt/skjerm-7.zip": pakke})
	a = nyApp()
	if a.hentSkjerm(ctx, false); a.skjerm.aktivtNr() != innebygdSkjermNr() {
		t.Error("en pakke med andel 0 ble tatt i bruk automatisk")
	}
	if a.hentSkjerm(ctx, true); a.skjerm.aktivtNr() != 7 {
		t.Error("brukeren fikk ikke pakken da hun eller han ba om den selv")
	}

	// Et eldre signert manifest kan ikke legges tilbake.
	gRaw, gSig := lagSkjermInfo(t, priv, pakke, func(m *skjermInfo) {
		m.Nr = 9
		m.Navn = "skjerm-9.zip"
		m.Utgitt = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	})
	medSkjermServer(t, skjermServer{api + ".json": gRaw, api + ".sig": gSig, "/vakt/skjerm-9.zip": pakke})
	if err := a.hentSkjerm(ctx, true); err == nil || a.skjerm.aktivtNr() != 7 {
		t.Error("et eldre signert manifest ble brukt")
	}
}

// Nøkkelen pakkene sjekkes mot, er den samme som for programoppdateringer.
func TestSkjermBrukerProgramnokkelen(t *testing.T) {
	if skjermPubHex != offentligNokkel {
		t.Fatal("skjermbildet sjekkes mot en annen nøkkel enn programoppdateringene")
	}
	if _, err := hex.DecodeString(skjermPubHex); err != nil {
		t.Fatal(err)
	}
	if innebygdSkjermNr() < 1 {
		t.Fatal("programfila mangler nummer på skjermbildet (web/skjermnr.txt)")
	}
}
