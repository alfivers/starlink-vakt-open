package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Nye brukere skal ikke få et ekstra delingsspørsmål rett etter veiviseren, og de har heller ikke sagt ja til det.
// Godtar en gammel bruker nye vilkår, skal spørsmålet vises som før.
func TestNyBrukerFaarIkkeEkstraSpoersmaal(t *testing.T) {
	for _, x := range []struct {
		godtatt string
		vil     bool
	}{{"", true}, {"2026-12-01T10:00:00+01:00", false}} {
		a := prove097(t, false)
		a.cfg.Godtatt, a.cfg.DelHjem, a.cfg.HjemSpurt = x.godtatt, 0, false
		w := httptest.NewRecorder()
		a.apiGodta(w, httptest.NewRequest("POST", "/api/godta", nil), []byte(`{"ansvar":true,"deling":true,"postnr":"3181","nett":"sl","plan":"","kit":"","fart_hver":0,"ping_hver":5,"lokal":false,"ruter":""}`))
		if !strings.Contains(w.Body.String(), `"ok":true`) {
			t.Fatalf("vilkårene ble ikke godtatt: %s", w.Body.String())
		}
		if a.cfg.HjemSpurt != x.vil || a.cfg.DelHjem != 0 {
			t.Errorf("godtatt før %q: spurt %v, deler %d", x.godtatt, a.cfg.HjemSpurt, a.cfg.DelHjem)
		}
	}
}

func TestLesKoordinater(t *testing.T) {
	for s, vil := range map[string][2]float64{
		"59.4172, 10.4834":               {59.4172, 10.4834},
		" 59,4172 10,4834 ":              {59.4172, 10.4834},
		"59,4172, 10,4834":               {59.4172, 10.4834},
		"59.4172° N, 10.4834° Ø":         {59.4172, 10.4834},
		"n59.4172 e10.4834":              {59.4172, 10.4834},
		"10.4834, 59.4172":               {59.4172, 10.4834},
		"61.636389, 8.312500":            {61.636389, 8.3125},
		`59°25'02.0"N 10°29'00.2"E`:      {59.417222, 10.483389},
		`59° 25′ 02″ N, 10° 29′ 00.2″ Ø`: {59.417222, 10.483389},
		"59°25.032'N 10°29.004'E":        {59.4172, 10.4834},
	} {
		lat, lon, ok := lesKoordinater(s)
		if !ok || math.Abs(lat-vil[0]) > 1e-4 || math.Abs(lon-vil[1]) > 1e-4 {
			t.Errorf("%q ble %v, %v (%v)", s, lat, lon, ok)
		}
	}
	for _, s := range []string{"Storgata 1, Horten", "Storgata 1", "3189 Horten", "3189", "59.4172", "10 12", "Europaveg 6 59.41"} {
		if lat, lon, ok := lesKoordinater(s); ok {
			t.Errorf("%q er en adresse, men ble lest som %v, %v", s, lat, lon)
		}
	}
}

func TestPunktTreff(t *testing.T) {
	kommuneKode := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.String(), "61.6363") {
			t.Errorf("Kartverket fikk for nøyaktig punkt: %s", r.URL)
		}
		if r.URL.Path == "/p" {
			w.Write([]byte(`{"adresser":[{"postnummer":"2686"}]}`))
			return
		}
		w.WriteHeader(kommuneKode)
		if kommuneKode == 200 {
			w.Write([]byte(`{"kommunenavn":"Lom"}`))
		}
	}))
	defer srv.Close()
	k, p := kommuneOppslag, postnrOppslag
	defer func() { kommuneOppslag, postnrOppslag = k, p }()
	kommuneOppslag, postnrOppslag = srv.URL+"/k?nord=%.3f&ost=%.3f", srv.URL+"/p?lat=%.3f&lon=%.3f"

	tr, feil := punktTreff(context.Background(), 61.6363, 8.3125)
	if feil != "" || tr.Kommune != "Lom" || tr.Postnr != "2686" || tr.Gate != "" || tr.NLat != 61.6363 || tr.Navn != "61,6363° N 8,3125° Ø i Lom" {
		t.Errorf("%+v %s", tr, feil)
	}
	// Punktet skal kunne lagres som stedet ditt.
	if !gyldigAdresse(&MinAdresse{Navn: tr.Navn, Gate: tr.Gate, Kommune: tr.Kommune, Lat: tr.NLat, Lon: tr.NLon}) {
		t.Error("punktet kan ikke lagres")
	}
	kommuneKode = 404
	if _, feil := punktTreff(context.Background(), 59.33, 18.07); feil == "" {
		t.Error("Stockholm ble godtatt")
	}
	if tr, feil := punktTreff(context.Background(), 78.223, 15.64); feil != "" || tr.Navn == "" {
		t.Errorf("Svalbard ble avvist: %s", feil)
	}
	kommuneKode = 500
	if _, feil := punktTreff(context.Background(), 61.6363, 8.3125); feil != "" {
		t.Errorf("punktet skal kunne brukes når Kartverket er nede: %s", feil)
	}
	if _, feil := punktTreff(context.Background(), 40.7, 8.3); feil == "" {
		t.Error("et punkt utenfor Norge ble godtatt")
	}
}

func TestKanTaIgjen(t *testing.T) {
	na := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	for navn, x := range map[string]struct {
		sist time.Time
		vil  bool
	}{"aldri": {time.Time{}, true}, "i går": {na.Add(-24 * time.Hour), true}, "for en time siden": {na.Add(-time.Hour), false}, "klokka gikk feil": {na.Add(48 * time.Hour), true}} {
		if kanTaIgjen(x.sist, na) != x.vil {
			t.Error(navn)
		}
	}
}

// proveVaer lager n timer med samme vær fra og med time fra.
func proveVaer(na int64, fra, n int, temp, nedbor, vind, kast float64) (ut []VaerTime) {
	for i := range n {
		ut = append(ut, VaerTime{T: na + int64(fra+i)*3600, Temp: &temp, Nedbor: &nedbor, Vind: &vind, Kast: &kast})
	}
	return
}

func TestVaerVarsler(t *testing.T) {
	na := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local).Unix()
	vv, maal := vaerVarsler(proveVaer(na, 6, 4, -3, 1.5, 3, 5), "i Horten", "ved Storgata 1", "auto", true, nil, na)
	if len(vv) != 1 || len(maal) != 1 || vv[0].Type != "sno" || vv[0].Tittel != "Mye snø fra kl. 18" {
		t.Fatalf("snø: %+v %+v", vv, maal)
	}
	if strings.Contains(vv[0].Tekst, "Storgata") || !strings.Contains(vv[0].Tekst, "i Horten") || !strings.Contains(vv[0].skjermTekst(), "ved Storgata 1") {
		t.Errorf("gata skal bare stå på skjermen: %q / %q", vv[0].Tekst, vv[0].skjermTekst())
	}
	if b, _ := json.Marshal(vv[0]); strings.Contains(string(b), "Storgata") {
		t.Errorf("gateadressen ble med i det som lagres: %s", b)
	}
	if vv, _ := vaerVarsler(proveVaer(na, 6, 4, -3, 1.5, 3, 5), "i Horten", "i Horten", "auto", true, []Fare{{Hendelse: "snow", Start: na}}, na); len(vv) != 0 {
		t.Errorf("snøen er alt meldt i et farevarsel: %+v", vv)
	}
	if vv, _ := vaerVarsler(proveVaer(na, 1, 3, 6, 0, 25, 34), "i Horten", "i Horten", "", true, nil, na); len(vv) != 1 || vv[0].Tittel != "Storm fra kl. 13" || !strings.Contains(vv[0].Tekst, "34 m/s") {
		t.Errorf("storm: %+v", vv)
	}
	if vv, _ := vaerVarsler(proveVaer(na, 2, 1, 8, 7, 3, 5), "i Horten", "i Horten", "", true, nil, na); len(vv) != 1 || vv[0].Type != "regn" {
		t.Errorf("regn: %+v", vv)
	}
	for navn, timer := range map[string][]VaerTime{"pent vær": proveVaer(na, 1, 12, 4, 0, 5, 9), "litt snø": proveVaer(na, 1, 3, -2, 0.3, 3, 5),
		"for langt fram": proveVaer(na, 14, 5, -3, 3, 3, 5), "tall mangler": {{T: na + 3600}}, "ingen timer": nil} {
		if vv, _ := vaerVarsler(timer, "i Horten", "i Horten", "auto", true, nil, na); len(vv) != 0 {
			t.Errorf("%s: %+v", navn, vv)
		}
	}
}

func TestNaarOrd(t *testing.T) {
	na := time.Date(2026, 12, 31, 20, 0, 0, 0, time.Local) // også over nyttår
	for d, vil := range map[time.Duration]string{0: "nå", 2 * time.Hour: "fra kl. 22", 10 * time.Hour: "fra i morgen kl. 06", 36 * time.Hour: "fra lørdag kl. 08"} {
		if s := naarOrd(na.Add(d).Unix(), na.Unix()); s != vil {
			t.Errorf("%v: %q, ventet %q", d, s, vil)
		}
	}
}

func TestBruddIdag(t *testing.T) {
	lang := Brudd{S: 1, D: bruddVarselSek}
	if s := bruddIdag([]Brudd{lang, {S: 2, D: 1}}); s != "" {
		t.Errorf("ett brudd og et hakk: %q", s)
	}
	if s := bruddIdag([]Brudd{lang, lang, lang}); !strings.Contains(s, "3 brudd") {
		t.Errorf("tre brudd: %q", s)
	}
}

// Krasjrapporten sendes av seg selv bare når brukeren har sagt ja, deler målinger og har godtatt vilkårene.
func TestKrasjAuto(t *testing.T) {
	ja := Config{KrasjSend: delMerJa, Godtatt: "2026-12-27"}
	if !ja.krasjAuto() {
		t.Error("ja ble ikke fulgt")
	}
	ikke, lokalt, uten := ja, ja, ja
	ikke.KrasjSend, lokalt.IkkeDel, uten.Godtatt = 0, true, ""
	for navn, c := range map[string]Config{"ikke spurt": ikke, "bare lokalt": lokalt, "før oppsettet": uten} {
		if c.krasjAuto() {
			t.Error(navn)
		}
	}
}

// Med programvaren fra desember 2026 oppgir ikke antennen hvorfor den startet.
func TestStromUtenOppstartsaarsak(t *testing.T) {
	const na = int64(1_800_000_000)
	dish := func(tid int64, oppe uint64, sw string) tilstand {
		return tilstand{HarDish: true, DishTid: tid, Oppe: oppe, Sw: sw}
	}
	svar := func(s string) func(int64, int64) string { return func(int64, int64) string { return s } }
	s := stromVakt{maalt: na - 3000}
	if h := s.steg(dish(na, 300, "a"), na, na-250, svar("")); h == nil || h.Tittel != "Strømbrudd" {
		t.Errorf("maskinen og antennen startet samtidig: %+v", h)
	}
	for navn, x := range map[string]struct {
		hvor, sw string
		vil      bool
	}{"på batteri": {"batteri", "a", true}, "hadde strøm": {"nett", "a", false}, "vet ikke": {"", "a", false}, "ny programvare": {"batteri", "b", false}} {
		s := stromVakt{maalt: na - 60}
		s.steg(dish(na, 90000, "a"), na, na-90000, svar("nett"))
		if h := s.steg(dish(na+600, 100, x.sw), na+600, na-90000, svar(x.hvor)); (h != nil) != x.vil {
			t.Errorf("%s: %+v", navn, h)
		}
	}
}

// Et svar med de feltene en Mini ga 27. desember 2026, uten serienummer.
func TestDishSvarDesember2026(t *testing.T) {
	tall := func(nr int, v uint64) []byte {
		return binary.AppendUvarint(binary.AppendUvarint(nil, uint64(nr)<<3), v)
	}
	b := append(tall(3, 45), pbBlokk(2004,
		pbBlokk(1, pbBlokk(2, []byte("mini1_pez_proto1")), pbBlokk(3, []byte("2026.12.09.cr93135.1")), pbBlokk(4, []byte("NO")), tall(8, 12)),
		pbBlokk(2, tall(1, 388570)),
		pbBlokk(1004, pbDes(4, 388400), pbDes(7, float32(math.NaN())), tall(10, 6911), tall(11, 1)),
		pbDes(1007, 107100), pbDes(1008, 102300), pbDes(1009, 26.38),
		pbBlokk(1015, tall(1, 1), tall(2, 30)), tall(1016, 1000), tall(1024, 1),
		pbBlokk(1027, pbDes(3, 20.01), pbDes(4, -12.34), pbDes(5, 70.61), pbDes(8, -24.98), pbDes(9, 72.04)),
		pbDes(1057, 1), pbBlokk(1059, pbBlokk(2), pbBlokk(3)), pbBlokk(2000, tall(9, 3), tall(11, 1)))...)
	s, ok := tolkDishSvar(b)
	if !ok || s.Api != 45 || s.Hw != "mini1_pez_proto1" || s.Sw != "2026.12.09.cr93135.1" || s.Land != "NO" || s.Starter != 12 || s.Oppe != 388570 {
		t.Fatalf("grunnlaget: %v %+v", ok, s)
	}
	if s.PopPing != 26.4 || s.Hindring != 0 || s.HindrMellom != 0 || !s.GpsOk || s.GpsSat != 30 || s.Kabel != 1000 || s.Signal != 100 {
		t.Errorf("tallene: %+v", s)
	}
	if !s.Retning || s.Asimut != -12.3 || s.OnsketHoyde != 72 || s.Smelting != "auto" || s.Stromspar || s.OppdKl != 3 {
		t.Errorf("retning og innstillinger: %+v", s)
	}
	if s.Oppstart != "" || s.Sperre != "" || s.Aarsak != "" || s.Batteri != nil {
		t.Errorf("noe ble funnet på: %+v", s)
	}
}

// En ødelagt fil legges til side. Den skal ikke bli skrevet over.
func TestOedelagtFilLeggesTilSide(t *testing.T) {
	p := filepath.Join(t.TempDir(), "forbruk.json")
	os.WriteFile(p, []byte(`{"dager":`), 0o600)
	var v map[string]any
	if lesJSON(p, 1<<20, &v) {
		t.Fatal("en ødelagt fil ble godtatt")
	}
	if b, _ := os.ReadFile(p + ".feil"); string(b) != `{"dager":` {
		t.Errorf("innholdet er borte: %q", b)
	}
	if lesJSON(p, 1<<20, &v) {
		t.Error("filen skulle vært flyttet")
	}
}

// Linjer som ikke kom på disken, skrives når det går igjen, i samme rekkefølge.
func TestLinjerVenterTilDiskenVirker(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "borte")
	p := filepath.Join(dir, "brudd.jsonl")
	leggTilLinje(p, 1)
	leggTilLinje(p, 2)
	os.MkdirAll(dir, 0o700)
	leggTilLinje(p, 3)
	if b, _ := os.ReadFile(p); string(b) != "1\n2\n3\n" {
		t.Errorf("fikk %q", b)
	}
}

// En Raspberry Pi uten nett etter strømbrudd har feil klokke. Et brudd som da ender før siste måling, lagres ikke.
func TestBruddMedFeilKlokke(t *testing.T) {
	klokkeSikker.Store(false)
	dir := t.TempDir()
	na := time.Now().Unix()
	l := nyttLager(dir)
	l.leggTilMinutt(Minutt{T: na - 600, A: 30, N: 12})
	l = nyttLager(dir)
	l.leggTilBrudd(Brudd{S: na - 90000, D: 60})
	if bb := l.alleBrudd(0); len(bb) != 0 {
		t.Errorf("bruddet ble lagret på feil tid: %+v", bb)
	}
	l.leggTilBrudd(Brudd{S: na - 700, D: 650})
	if bb := l.alleBrudd(0); len(bb) != 1 {
		t.Errorf("et brudd som varte forbi omstarten, mangler: %+v", bb)
	}
}

// Spørsmålet om riktig nett kommer én gang, og bare når det er sikkert nok.
func TestNettTvil(t *testing.T) {
	a := &App{cfg: Config{Nett: "fiber", Godtatt: "2026-12-27"}}
	if a.nettTvil(true, false) {
		t.Error("én sending er ikke nok")
	}
	if a.nettTvil(true, true) || a.nettTvil(true, false) {
		t.Error("VPN skal nullstille tellingen")
	}
	if !a.nettTvil(true, false) || a.cfg.NettSpurt != nettSpurt {
		t.Error("to på rad skal gi spørsmålet")
	}
	if a.nettTvil(true, false) {
		t.Error("spurte to ganger")
	}
	for navn, c := range map[string]Config{"Starlink valgt": {Nett: "sl", Godtatt: "x"}, "eldre oppsett": {Godtatt: "x"}, "før oppsettet": {Nett: "fiber"}, "besvart": {Nett: "fiber", Godtatt: "x", NettSpurt: nettSvart}} {
		b := &App{cfg: c}
		if b.nettTvil(true, false) || b.nettTvil(true, false) || b.nettTvil(true, false) {
			t.Error(navn)
		}
	}
}

// Har brukeren valgt fiber, men går ut via Starlink, vises antennen. Da skal den også leses.
func TestLesAntennen(t *testing.T) {
	ja, nei := true, false
	for _, p := range []struct {
		nett string
		sett *bool
		vil  bool
	}{{"", nil, true}, {"sl", nil, true}, {"sl", &nei, true}, {"fiber", nil, false}, {"fiber", &nei, false}, {"fiber", &ja, true}} {
		a := &App{cfg: Config{Nett: p.nett}}
		a.status.Starlink = p.sett
		if a.lesAntennen() != p.vil {
			t.Errorf("%q: ventet %v", p.nett, p.vil)
		}
	}
}

// Velger brukeren fiber i veiviseren, men er på Starlink, skal spørsmålet likevel komme.
func TestNettSpoersmaalEtterVeiviser(t *testing.T) {
	a := prove097(t, false)
	a.cfg.Godtatt = ""
	w := httptest.NewRecorder()
	a.apiGodta(w, httptest.NewRequest("POST", "/api/godta", nil), []byte(`{"ansvar":true,"deling":true,"postnr":"3181","nett":"fiber","plan":"","kit":"","fart_hver":0,"ping_hver":5,"lokal":false,"ruter":""}`))
	if a.cfg.NettSpurt != 0 || a.nettTvil(true, false) || !a.nettTvil(true, false) {
		t.Errorf("spurt %d: %s", a.cfg.NettSpurt, w.Body.String())
	}
}

// Klokka stilles under et brudd: bruddet skal flyttes med. Sover maskinen, skal det ikke flyttes.
func TestKlokkaStilles(t *testing.T) {
	var k klokkeVakt
	if k.steg(1000, 100) != 0 || k.steg(1010, 110) != 0 {
		t.Error("vanlig gang ble regnet som en stilt klokke")
	}
	if s := k.steg(5000, 4100); s != 0 {
		t.Errorf("dvale ble regnet som en stilt klokke: %d", s)
	}
	if s := k.steg(9000, 4101); s != 3999 {
		t.Errorf("klokka ble stilt 3999 s, fikk %d", s)
	}
	if s := k.steg(8001, 4102); s != -1000 {
		t.Errorf("klokka ble stilt tilbake 1000 s, fikk %d", s)
	}
	if k.steg(9999, 0) != 0 {
		t.Error("ukjent tid skal ikke gi noe")
	}
	m := &Maaler{rad: 8, bruddFra: 100, tapFra: 100, tapSist: 130}
	m.flyttBrudd(5000)
	if m.bruddFra != 5100 || m.tapSist != 5130 {
		t.Errorf("bruddet ble ikke flyttet: %d–%d", m.bruddFra, m.tapSist)
	}
}

// Har et svar fra nettet vist at klokka er riktig, skal et minutt som ligger fram i tid, ikke stoppe bruddene.
func TestBruddEtterFramtidigMinutt(t *testing.T) {
	klokkeSikker.Store(false)
	defer klokkeSikker.Store(false)
	dir, na := t.TempDir(), time.Now()
	l := nyttLager(dir)
	l.leggTilMinutt(Minutt{T: na.Unix() + 3600, A: 30, N: 12})
	l = nyttLager(dir)
	sjekkKlokke(na.Add(-time.Hour).UTC().Format(http.TimeFormat), na)
	if klokkeSikker.Load() {
		t.Fatal("en klokke som går en time feil, ble godtatt")
	}
	sjekkKlokke(na.UTC().Format(http.TimeFormat), na)
	l.leggTilBrudd(Brudd{S: na.Unix() - 60, D: 30})
	if len(l.alleBrudd(0)) != 1 {
		t.Error("bruddet mangler")
	}
}

// En fil som ikke kunne leses, skal ikke bli skrevet over.
func TestUlestFilSkrivesIkkeOver(t *testing.T) {
	p := filepath.Join(t.TempDir(), "forbruk.json")
	os.WriteFile(p, []byte("godt innhold"), 0o600)
	vern(p)
	if skrivTrygt(p, []byte("tomt")) == nil {
		t.Error("fila ble skrevet over")
	}
	if b, _ := os.ReadFile(p); string(b) != "godt innhold" {
		t.Errorf("fikk %q", b)
	}
}
