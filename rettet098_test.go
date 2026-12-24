package main

// Tester for rettelsene i 0.9.8.

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // sommertiden i Norge, også der systemet mangler tidssonene
)

// Den som har godtatt en eldre utgave av vilkårene, skal fortsatt få oppdateringer og påminnelser om dem.
func TestOppdateringMedEldreVilkaar(t *testing.T) {
	gml := varslene
	defer func() { varslene = gml }()
	for _, x := range []struct {
		godtatt string
		nr      int
		vil     bool
	}{{"", 0, false}, {"2026-01-01", vilkarNr - 1, true}, {"2026-12-24", vilkarNr, true}} {
		varslene = &Varsler{ko: make(chan Varsel, 16), sist: map[string]int64{}}
		a := prove097(t, false)
		a.cfg.Godtatt, a.cfg.VilkarNr = x.godtatt, x.nr
		if a.harSamtykke() != x.vil {
			t.Errorf("%+v: oppdateres av seg selv: %v", x, a.harSamtykke())
		}
		a.paaminnOmOppdatering(&manifest{Versjon: "9.9.9", Nr: 999})
		if a.cfg.OppdVarsel.Nr == 999 != x.vil {
			t.Errorf("%+v: påminnelsen: %+v", x, a.cfg.OppdVarsel)
		}
	}
}

// Godtas vilkårene på nytt, skal et tidligere nei til å dele mer bli stående.
func TestNeiTilDelingOverlever(t *testing.T) {
	for _, x := range []struct{ mer, fw, vilMer, vilFW int }{
		{0, 0, delMerJa, delMerJa},
		{delMerNei, delMerNei, delMerNei, delMerNei},
		{delMerJa, delMerNei, delMerJa, delMerNei},
		{delMerNei, 0, delMerNei, delMerJa},
	} {
		a := prove097(t, false)
		a.cfg.DelMer, a.cfg.DelFW = x.mer, x.fw
		w := httptest.NewRecorder()
		a.apiGodta(w, httptest.NewRequest("POST", "/api/godta", nil), []byte(`{"ansvar":true,"deling":true,"postnr":"3181","nett":"sl","plan":"","kit":"","fart_hver":0,"ping_hver":5,"lokal":false,"ruter":""}`))
		if !strings.Contains(w.Body.String(), `"ok":true`) {
			t.Fatalf("vilkårene ble ikke godtatt: %s", w.Body.String())
		}
		if a.cfg.DelMer != x.vilMer || a.cfg.DelFW != x.vilFW {
			t.Errorf("%+v ble til %d og %d", x, a.cfg.DelMer, a.cfg.DelFW)
		}
	}
}

// Når adressen fjernes, skal ruta den ga, heller ikke sendes lenger.
func TestFjernetAdresseFjernerRuta(t *testing.T) {
	a := prove097(t, true)
	mittVaer.last(a.dir)
	defer mittVaer.sett(nil)
	adr := MinAdresse{Navn: "Prøvegata 1", Gate: "Prøvegata 1", Kommune: "Horten", Lat: 59.41, Lon: 10.48}
	if err := mittVaer.sett(&adr); err != nil {
		t.Fatal(err)
	}
	a.cfg.Lat, a.cfg.Lon = rundSted(adr.Lat, adr.Lon)
	a.cfg.Postnr = "3181"
	a.lagre()
	w := httptest.NewRecorder()
	a.apiMinAdresse(w, httptest.NewRequest("POST", "/api/min-adresse", nil), []byte(`{"fjern":true}`))
	if !strings.Contains(w.Body.String(), `"ok":true`) || a.cfg.Lat != 0 || a.cfg.Lon != 0 {
		t.Errorf("%s, ruta er %v, %v", w.Body.String(), a.cfg.Lat, a.cfg.Lon)
	}
	if c, ok := lesInnstillinger(a.dir); !ok || c.Lat != 0 || c.Lon != 0 || c.Postnr != "3181" {
		t.Errorf("på disken: %v, %v, postnummer %q", c.Lat, c.Lon, c.Postnr)
	}
}

// Lar den nye versjonen seg ikke skrive, skal ingenting ligge igjen ved siden av programmet.
func TestMislykketNedlastingRyddes(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "starlink-vakt")
	for _, n := range []string{exe + ".test", exe + ".test.exe"} { // en mappe med samme navn: skrivingen feiler
		if err := os.Mkdir(n, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if proevNyVersjon(context.Background(), exe, []byte("x"), 1) == nil {
		t.Fatal("skrivingen skulle feilet")
	}
	if e, _ := os.ReadDir(dir); len(e) != 1 { // bare navnet det andre systemet bruker, er igjen
		t.Errorf("%d filer ligger igjen", len(e))
	}
}

// Et brudd måleren forkastet, er ikke nedetid i loggen, og varigheten er den målte.
func TestForkastetBruddILoggen(t *testing.T) {
	const na = int64(1_800_000_000)
	ro := tilstand{Nettet: "ja", Uro: "-", MaaltFra: na - 5000, MaaltTil: na - 4000} // et eldre brudd ligger i lista
	falt := ro
	falt.Brudd, falt.BruddFra = true, na
	slutt := func(etter tilstand) Hendelse {
		var s overvaker
		s.steg(ro, na)
		s.steg(falt, na+5)
		h := s.steg(etter, na+15)
		if len(h) != 1 || len(s.steg(etter, na+20)) != 0 {
			t.Fatalf("ventet én hendelse: %+v", h)
		}
		return h[0]
	}
	if h := slutt(ro); h.Tittel != bruddUferdig || strings.Contains(h.Tekst, "Borte i") || sakSlutt(h) != "brudd" {
		t.Errorf("et forkastet brudd ble til nedetid: %+v", h)
	}
	lagret := ro
	lagret.MaaltFra, lagret.MaaltTil = na, na+11
	if h := slutt(lagret); h.Tittel != "Linja er tilbake" || h.Tekst != "Borte i 11 sekunder." {
		t.Errorf("varigheten skal være den målte: %+v", h)
	}
	l := nyttLager(t.TempDir())
	if fra, til := l.sisteBrudd(); fra != 0 || til != 0 {
		t.Errorf("uten brudd: %d %d", fra, til)
	}
	l.leggTilBrudd(Brudd{S: na, D: 11, AL: true})
	if fra, til := l.sisteBrudd(); fra != na || til != na+11 {
		t.Errorf("siste brudd: %d %d", fra, til)
	}
}

// Et brudd rett etter at VPN er slått på, hører til VPN-en, også før neste minutt er lagret.
func TestNyLinjeVedAdressebytte(t *testing.T) {
	l := nyttLager(t.TempDir())
	m := nyMaaler(l)
	m.lokal = &Lokal{}
	m.nyLinje() // uten reserve (før oppsettet er ferdig) skjer det ingenting
	vpn := false
	m.reserve = func() bool { return vpn }
	t0 := time.Unix(time.Now().Unix()-600, 0)
	brudd := func(sek int) {
		for i := range 5 {
			m.registrer(&pingSvar{maal: i % 2, tid: t0.Add(time.Duration(sek+i) * time.Second)})
		}
		m.registrer(&pingSvar{ms: 30, tid: t0.Add(time.Duration(sek+5) * time.Second)})
	}
	m.nyLinje()
	brudd(0)
	vpn = true
	vpnHusk.mu.Lock()
	vpnHusk.tid = time.Now()
	vpnHusk.mu.Unlock()
	m.nyLinje()
	vpnHusk.mu.Lock()
	glemt := vpnHusk.tid.IsZero()
	vpnHusk.mu.Unlock()
	if !glemt {
		t.Error("svaret fra før byttet ble husket")
	}
	brudd(60)
	if bb := l.hvertBrudd(0); len(bb) != 2 || bb[0].AL || !bb[1].AL {
		t.Errorf("bruddene havnet på feil linje: %+v", bb)
	}
}

func TestFartSteg(t *testing.T) {
	na := time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC)
	for _, x := range []struct{ til, vil time.Duration }{
		{3 * time.Hour, fartStegMaks}, {4 * time.Minute, 4 * time.Minute}, {0, 0}, {-5 * time.Hour, 0}, // sist: maskinen sov forbi tidspunktet
	} {
		if fikk := fartSteg(na, na.Add(x.til)); fikk != x.vil {
			t.Errorf("%v igjen: venter %v, ventet %v", x.til, fikk, x.vil)
		}
	}
}

// Går trafikken i kabel, sier signalet på Wi-Fi ingenting, og det skal ikke gi varsel.
func TestWifiMinuttPaaKabel(t *testing.T) {
	sett := func(paa bool) {
		for {
			kabel.Lock()
			if !kabel.henter {
				kabel.verdi, kabel.til = paa, time.Now().Add(time.Minute)
				kabel.Unlock()
				return
			}
			kabel.Unlock()
			time.Sleep(10 * time.Millisecond)
		}
	}
	defer func() {
		kabel.Lock()
		kabel.til = time.Time{}
		kabel.Unlock()
	}()
	for _, x := range []struct {
		valg  string
		kabel bool
		vil   int
	}{{"", false, 40}, {"", true, 0}, {"kabel", false, 0}, {"wifi", true, 40}} {
		sett(x.kabel)
		l := &Lokal{tilkobling: x.valg, wifi: &Wifi{Signal: 40, Fart: 50}}
		if signal, fart := l.wifiMinutt(); signal != x.vil || (fart != 0) != (x.vil != 0) {
			t.Errorf("%+v: signal %d, fart %d", x, signal, fart)
		}
	}
	if signal, fart := (&Lokal{}).wifiMinutt(); signal != 0 || fart != 0 {
		t.Error("uten Wi-Fi skal begge være 0")
	}
}

// Står klokka langt fram en stund, skal ikke hele loggen bli borte.
func TestLoggenTaalerFeilKlokke(t *testing.T) {
	const dag, na = int64(86400), int64(1_800_000_000)
	g := &Logg{}
	for i := int64(50); i > 0; i-- {
		g.legg(Hendelse{T: na - i*dag, Tittel: "x"})
	}
	for i := range int64(3) { // klokka er to år foran
		g.legg(Hendelse{T: na + 730*dag + i, Tittel: "fram"})
	}
	g.legg(Hendelse{T: na, Tittel: "rettet"})
	g.leggSortert([]Hendelse{{T: na - dag/2, Tittel: "i ettertid"}})
	if n := len(g.alle()); n != 55 {
		t.Errorf("%d hendelser igjen, ventet 55", n)
	}
	// Uten hull, og når hullet selv er gammelt, kastes det som er for gammelt.
	h := &Logg{}
	for i := range int64(200) {
		h.legg(Hendelse{T: na + i*dag, Tittel: "x"})
	}
	if l := h.alle(); l[0].T != na+199*dag-hendelseAlder {
		t.Errorf("den eldste er %d dager gammel", (l[len(l)-1].T-l[0].T)/dag)
	}
	for i := range int64(120) { // maskinen var av i hundre dager
		h.legg(Hendelse{T: na + (300+i)*dag, Tittel: "x"})
	}
	if l := h.alle(); l[0].T < na+300*dag {
		t.Errorf("hendelsene fra før pausen ligger igjen: %d", len(l))
	}
}

// Startet programmet mellom kl. 02 og 03 i ukene etter at klokka var stilt fram, manglet dagen i dag.
func TestDagerTilOverSommertid(t *testing.T) {
	oslo, err := time.LoadLocation("Europe/Oslo")
	if err != nil {
		t.Fatal(err)
	}
	for _, naa := range []time.Time{
		time.Date(2027, 3, 30, 2, 30, 0, 0, oslo), time.Date(2027, 3, 28, 3, 30, 0, 0, oslo), time.Date(2027, 11, 2, 2, 30, 0, 0, oslo),
		time.Date(2026, 12, 24, 0, 0, 0, 0, oslo), time.Date(2026, 12, 24, 23, 59, 59, 0, oslo),
	} {
		dd := dagerTil(naa.AddDate(0, 0, -minnetDager), naa)
		if len(dd) != minnetDager+1 || dd[len(dd)-1].Format("2006-01-02") != naa.Format("2006-01-02") {
			t.Errorf("%v: %d dager, sist %v", naa, len(dd), dd[len(dd)-1])
		}
		for i := 1; i < len(dd); i++ {
			if dd[i].YearDay() == dd[i-1].YearDay() {
				t.Errorf("%v: dagen %v kom to ganger", naa, dd[i])
			}
		}
	}
	// Slik ble det før: klokkeslettet hoppet fra 02:30 til 03:30, og ble stående der.
	if d := time.Date(2027, 3, 27, 2, 30, 0, 0, oslo).AddDate(0, 0, 1).AddDate(0, 0, 1); d.Hour() != 3 {
		t.Errorf("klokkeslettet er %v", d)
	}
}

// Er disken full eller skrivebeskyttet, skal minuttene som venter, ikke bli borte.
func TestMinutterVenterVedSkrivefeil(t *testing.T) {
	paaKort.Store(true)
	defer paaKort.Store(false)
	defer skriveFeilSist.Store(0)
	l := nyttLager(t.TempDir())
	maal := filepath.Join(l.dir, "maal")
	os.Remove(maal)
	os.WriteFile(maal, nil, 0o600) // en fil der mappen skulle vært: ingenting lar seg skrive
	t0 := time.Now().Truncate(time.Minute).Unix() - 3600
	for i := range int64(12) {
		l.leggTilMinutt(Minutt{T: t0 + i*60, N: 24})
	}
	if len(l.vent) != 12 {
		t.Fatalf("%d minutter venter, ventet 12", len(l.vent))
	}
	os.Remove(maal)
	os.Mkdir(maal, 0o700)
	l.leggTilMinutt(Minutt{T: t0 + 12*60, N: 24})
	if mm := nyttLager(l.dir).alleMinutter(0); len(mm) != 13 || len(l.vent) != 0 {
		t.Errorf("%d minutter på disken, %d venter", len(mm), len(l.vent))
	}
	l.vent = make([]Minutt, kortVentMaks+5)
	for i := range l.vent {
		l.vent[i].T = t0 + int64(i)
	}
	os.RemoveAll(maal)
	os.WriteFile(maal, nil, 0o600)
	if l.skrivVentende(); len(l.vent) != kortVentMaks || l.vent[0].T != t0+5 {
		t.Errorf("%d minutter beholdt", len(l.vent))
	}
}

// Den siste halvtimen kommer alltid i minutter, og som en tom liste når ingenting er målt.
func TestSerieHarSisteHalvtime(t *testing.T) {
	a := prove097(t, true)
	siste := func() []Minutt {
		r := httptest.NewRequest("GET", "/api/serie?p=30d", nil)
		r.RemoteAddr = "127.0.0.1:5000"
		w := httptest.NewRecorder()
		a.apiSerie(w, r)
		var ut struct {
			Siste []Minutt `json:"siste"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &ut); err != nil {
			t.Fatal(err)
		}
		return ut.Siste
	}
	if s := siste(); s == nil || len(s) != 0 {
		t.Errorf("uten målinger: %v", s)
	}
	na := time.Now().Unix()
	for _, siden := range []int64{45, 20, 10} {
		a.lager.leggTilMinutt(Minutt{T: na - siden*60, A: 30, N: 12})
	}
	if s := siste(); len(s) != 2 || s[1].T != na-600 {
		t.Errorf("den siste halvtimen: %+v", s)
	}
}

// VPN holdes utenfor tallene på alle nett, også fiber, mobil og kabel.
func TestVpnHoldesUtenforPaaAlleNett(t *testing.T) {
	a := prove097(t, true)
	sett := func(paa bool) {
		vpnHusk.mu.Lock()
		vpnHusk.tid, vpnHusk.paa = time.Now(), paa
		vpnHusk.mu.Unlock()
	}
	defer glemVpn()
	for _, nett := range []string{"", "sl", "fiber", "mobil", "kabel", "annet"} {
		a.cfg.Nett = nett
		sett(true)
		if !a.ikkeStarlinkNaa() {
			t.Errorf("nett %q: minutter på VPN skal holdes utenfor", nett)
		}
		sett(false)
		if a.ikkeStarlinkNaa() {
			t.Errorf("nett %q: uten VPN og uten reservelinje skal målingene telle", nett)
		}
	}
}
