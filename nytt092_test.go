package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// En versjon som er holdt tilbake for ett system, skal kjennes igjen før noe lastes ned eller varsles.
func TestManifestUtenSystemet(t *testing.T) {
	m := &manifest{Versjon: "0.9.1", Nr: 42, Filer: map[string]fil{"windows-amd64": {Navn: "a"}}}
	if !m.harFil("windows-amd64") || m.harFil("darwin-arm64") {
		t.Fatal("feil svar på om versjonen finnes for systemet")
	}
	if (&manifest{}).harFil("linux-amd64") {
		t.Fatal("et manifest uten filer har ingen fil")
	}
}

func TestSlettSaker(t *testing.T) {
	const na = 1797700000
	l := []Hendelse{
		{T: na - 9000, Gruppe: "nett", Tittel: "Maskinen mistet nettet", Alvor: true},
		{T: na - 8900, Gruppe: "nett", Tittel: "Maskinen har nett igjen"},
		{T: na - 5000, Gruppe: "brudd", Tittel: "Linja falt ut", Alvor: true},
		{T: na - 1000, Gruppe: "brudd", Tittel: "Linja falt ut", Alvor: true},
	}
	// Én slettet sak er borte, og det samme etterpå blir en ny sak.
	s := byggSakerUten(l, nil, map[string]int64{sakNokkel("brudd", na-5000): na - 2000}, 0, na)
	if len(s) != 2 || s[0].Fra != na-1000 || s[0].Antall != 1 || s[1].Slag != "nett" {
		t.Fatalf("én slettet: %+v", s)
	}
	// «Slett alle» tar alt som begynte før, men ikke det som kommer etterpå.
	if s = byggSakerUten(l, nil, nil, na-2000, na); len(s) != 1 || s[0].Fra != na-1000 {
		t.Fatalf("alle slettet: %+v", s)
	}
	if s = byggSakerUten(l, nil, nil, na, na); len(s) != 0 {
		t.Fatalf("ingenting skal være igjen: %+v", s)
	}
}

func TestApiSlettSak(t *testing.T) {
	gammel := hendelser
	t.Cleanup(func() { hendelser = gammel })
	fra := time.Now().Unix() - 600
	hendelser = &Logg{}
	hendelser.l = []Hendelse{{T: fra, Gruppe: "nett", Tittel: "Maskinen mistet nettet", Alvor: true}}
	a := &App{dir: t.TempDir()}
	kall := func(b string) bool {
		w := httptest.NewRecorder()
		a.apiSakSlett(w, httptest.NewRequest("POST", "/api/saker/slett", nil), []byte(b))
		return strings.Contains(w.Body.String(), `"ok":true`)
	}
	if kall(`{"slag":"nett","fra":1}`) || kall(`tull`) || len(a.saker()) != 1 {
		t.Fatal("en sak som ikke finnes, skal ikke slette noe")
	}
	if !kall(`{"slag":"nett","fra":`+strconv.FormatInt(fra, 10)+`}`) || len(a.saker()) != 0 || len(hendelser.alle()) != 1 {
		t.Fatal("saken skal være borte, og loggen skal stå")
	}
	a.cfg.SakSlettet = nil
	if !kall(`{"alle":true}`) || len(a.saker()) != 0 || a.cfg.SakSlettTil == 0 {
		t.Fatal("alle sakene skal være slettet")
	}
}

// En SSH-tunnel med en annen port: siden og forespørselen har samme adresse, og skal slippe gjennom.
// En fremmed side på samme maskin skal fortsatt avvises.
func TestEndringOrigin(t *testing.T) {
	a := &App{port: 8790, token: "abc"}
	h := a.endring(func(w http.ResponseWriter, _ *http.Request, _ []byte) { w.WriteHeader(204) })
	for _, p := range []struct {
		vert, origin string
		kode         int
	}{
		{"127.0.0.1:8790", "http://127.0.0.1:8790", 204},
		{"127.0.0.1:8790", "http://localhost:8790", 204},
		{"127.0.0.1:9000", "http://127.0.0.1:9000", 204},
		{"127.0.0.1:8790", "http://127.0.0.1:3000", 403},
		{"127.0.0.1:8790", "https://eksempel.no", 403},
	} {
		r := httptest.NewRequest("POST", "http://"+p.vert+"/api/x", strings.NewReader("{}"))
		r.RemoteAddr = "127.0.0.1:50000"
		r.Header.Set("Origin", p.origin)
		r.Header.Set("X-Vakt", "abc")
		w := httptest.NewRecorder()
		h(w, r)
		if w.Code != p.kode {
			t.Errorf("%s fra %s: fikk %d, ventet %d", p.vert, p.origin, w.Code, p.kode)
		}
	}
}

// Riktig kode gir en ny halvtime, så koden ikke utløper midt i veiviseren.
func TestKodeForlenges(t *testing.T) {
	fil := filepath.Join(t.TempDir(), "oppsettkode.txt")
	os.WriteFile(fil, []byte("123456"), 0o600)
	snart := time.Now().Add(-kodeVarighet + time.Minute)
	os.Chtimes(fil, snart, snart)
	o := oppsettKode{fil: fil}
	if _, ok := o.prov("123456"); !ok {
		t.Fatal("koden skal virke")
	}
	if st, _ := os.Stat(fil); time.Since(st.ModTime()) > time.Minute {
		t.Error("koden skulle fått ny tid")
	}
}
