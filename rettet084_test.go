package main

// Tester for rettelsene i 0.8.4: årsak i loggen, brudd over dvale, kvalitetsstatus som ikke flakker,
// øyeblikksbildet etter at deling er slått på, varsler som ikke ble vist, og historikken.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBruddAarsakILoggen(t *testing.T) {
	var s overvaker
	na := int64(1_800_000_000)
	n := tilstand{Nettet: "ja", Uro: "-"}
	s.steg(n, na)
	n.Brudd, n.BruddFra, n.Aarsak = true, na, "hindring" // gruppen, slik Maaler.naa gir den i Aarsak
	h := s.steg(n, na+5)
	if len(h) != 1 || !strings.Contains(h[0].Tekst, "Ser ut til å være "+varselAarsak["hindring"]) {
		t.Fatalf("årsaken mangler i «Linja falt ut»: %v", h)
	}
	if slag, _, aarsak := sakStart(h[0]); slag != "brudd" || aarsak != varselAarsak["hindring"] {
		t.Errorf("saken fikk årsaken %q", aarsak)
	}
	// Årsaken blir først kjent underveis: da skal den stå i «Linja er tilbake».
	var u overvaker
	m := tilstand{Nettet: "ja", Uro: "-"}
	u.steg(m, na)
	m.Brudd, m.BruddFra = true, na
	u.steg(m, na+5)
	m.Aarsak = "lokal"
	u.steg(m, na+10)
	for i := int64(15); i <= 60; i += 5 { // runden går hvert 5. sekund. Et hopp på et minutt er dvale
		u.steg(m, na+i)
	}
	m.Brudd, m.Aarsak, m.MaaltFra, m.MaaltTil = false, "", na, na+62
	if h := u.steg(m, na+65); len(h) != 1 || h[0].Tekst != "Borte i 1 min 2 sek. Årsak: "+varselAarsak["lokal"]+"." {
		t.Errorf("fikk %v", h)
	}
}

func TestBruddOverDvale(t *testing.T) {
	var s overvaker
	na := int64(1_800_000_000)
	n := tilstand{Nettet: "ja", Uro: "-"}
	s.steg(n, na)
	n.Brudd, n.BruddFra = true, na
	s.steg(n, na+5)
	n.Brudd = false // maskinen sov i åtte timer: måleren har lagt bort bruddet
	h := s.steg(n, na+8*3600)
	var titler []string
	for _, x := range h {
		titler = append(titler, x.Tittel)
		if x.Tittel == "Linja er tilbake" || strings.Contains(x.Tekst, "Borte i") {
			t.Errorf("tiden maskinen sov, ble til nedetid: %+v", x)
		}
	}
	if len(h) != 2 || titler[0] != "Maskinen sov eller sto stille" || titler[1] != bruddUferdig {
		t.Errorf("fikk %v", titler)
	}
	if h := s.steg(n, na+8*3600+5); len(h) != 0 {
		t.Errorf("bruddet skal være lagt bort: %v", h)
	}
}

func TestUroVaktFlakkerIkke(t *testing.T) {
	var u uroVakt
	na := int64(1_800_000_000)
	tap := &Varsel{Type: "tap", Tittel: "Pakketap oppdaget"}
	if !u.steg(tap, na) || u.aktiv != tap.Tittel {
		t.Fatal("første minutt med pakketap skal varsles")
	}
	// Tallene vipper under og over grensen hvert minutt: merket skal stå, og det skal ikke varsles igjen.
	for i := int64(1); i <= 8; i++ {
		v := tap
		if i%2 == 1 {
			v = nil
		}
		if u.steg(v, na+i*60) || u.aktiv != tap.Tittel {
			t.Fatalf("minutt %d: aktiv %q", i, u.aktiv)
		}
	}
	// Brudd eller for lite målt: løkka kaller ikke steg, og merket står som det sto.
	if u.aktiv == "" {
		t.Fatal("merket forsvant")
	}
	u.steg(nil, na+9*60)
	if u.steg(nil, na+18*60); u.aktiv != tap.Tittel {
		t.Error("ni minutter normalt er for kort til å si at det er over")
	}
	if u.steg(nil, na+19*60); u.aktiv != "" || !u.iUro {
		t.Errorf("etter ti minutter normalt skal merket bort, men perioden er ikke over: %+v", u)
	}
	if u.steg(tap, na+25*60) {
		t.Error("samme periode med uro ga et nytt varsel")
	}
	u.steg(nil, na+26*60)
	if u.steg(nil, na+56*60); u.iUro {
		t.Error("en halvtime normalt avslutter perioden")
	}
	if !u.steg(tap, na+60*60) {
		t.Error("en ny periode skal varsles")
	}
}

func TestIkkeVistBrukerIkkeOppRoen(t *testing.T) {
	v := &Varsler{ko: make(chan Varsel, 64), sist: map[string]int64{}}
	na := int64(1_800_000_000)
	v.stilleTil = na + 3600
	if v.leggTil(Varsel{Type: "oppdatering"}, true, na) {
		t.Fatal("vist under «ikke forstyrr»")
	}
	if v.leggTil(Varsel{Type: "oppdatering"}, true, na+600) || len(v.logg) != 1 {
		t.Errorf("forsøket ti minutter etter skal verken vises eller loggføres på nytt: %d linjer", len(v.logg))
	}
	if v.leggTil(Varsel{Type: "oppdatering"}, true, na+3500) || len(v.logg) != 1 {
		t.Errorf("fortsatt stille: skal ikke loggføres en gang til, %d linjer", len(v.logg))
	}
	if !v.leggTil(Varsel{Type: "oppdatering"}, true, na+2*3600) {
		t.Error("to timer senere er det ikke stille lenger: varselet skal vises, ikke vente i 20 timer")
	}
	if v.leggTil(Varsel{Type: "oppdatering"}, true, na+3*3600) {
		t.Error("etter at det er vist, gjelder roen på 20 timer")
	}
	// Slått av av brukeren: hele roen gjelder, så loggen ikke fylles.
	if v.leggTil(Varsel{Type: "kabel"}, false, na) || v.leggTil(Varsel{Type: "kabel"}, false, na+7200) {
		t.Error("vist selv om det er slått av")
	}
	n := 0
	for _, x := range v.logg {
		if x.Type == "kabel" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("kabelvarselet står %d ganger i loggen", n)
	}
	// Etter en omstart: det som ikke ble vist, bruker fortsatt ikke opp roen.
	u := &Varsler{ko: make(chan Varsel, 4), sist: map[string]int64{}}
	fil := filepath.Join(t.TempDir(), "varsler.json")
	if err := os.WriteFile(fil, []byte(`[{"t":1800000000,"type":"sno","tittel":"x","tekst":"y"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	u.last(fil)
	if !u.leggTil(Varsel{Type: "sno"}, true, na+3600) {
		t.Error("et varsel som ikke ble vist før omstarten, sperret i 20 timer")
	}
}

func TestSekunderTekst(t *testing.T) {
	if sekunderTekst(1) != "1 sekund" || sekunderTekst(0) != "0 sekunder" || varselVarighet(1) != "1 sekund" || varselVarighet(42) != "42 sekunder" {
		t.Error("ett sekund skal stå i entall")
	}
}

func TestNaaEtterAtDelingErSlaattPaa(t *testing.T) {
	timen := int64(1_800_000_000) - 1_800_000_000%3600
	na := timen + 40*60
	var mm []Minutt
	for i := int64(60); i >= 1; i-- { // de siste 60 minuttene: dårlig linje fram til delingen ble slått på
		m := Minutt{T: na - i*60, A: 30, B: 32, V: 35, J: 4, N: 12}
		if i > 5 {
			m.A, m.L, m.O = 400, 50, 20
		}
		mm = append(mm, m)
	}
	alt := regnNaa(mm, nil, timen, 0)
	if alt.M != 60 || alt.O != 35*20 || alt.A != 400 {
		t.Fatalf("uten grense: %+v", alt)
	}
	delt := na - 5*60 // delingen ble slått på for fem minutter siden
	nu := regnNaa(mm, nil, timen, delt)
	if nu.M != 5 || nu.O != 0 || nu.L != 0 || nu.A != 30 || nu.P != 30 {
		t.Errorf("minutter fra før delingen ble slått på, kom med: %+v", nu)
	}
	if tom := regnNaa(mm, nil, timen, na+60); tom.M != 0 || tom.A != 0 || tom.P != 0 || tom.O != 0 {
		t.Errorf("ingenting er målt etter at delingen ble slått på: %+v", tom)
	}
	// Feil i hjemmenettet trekkes fra som før.
	lok := regnNaa(mm, []Brudd{{S: timen + 60, D: 100, K: "lokal"}}, timen, 0)
	if lok.O != 35*20-100 {
		t.Errorf("brudd i hjemmenettet: %d", lok.O)
	}
	// Antennen startet på nytt (0.9.11): heller ikke det er brudd på linja.
	if ant := regnNaa(mm, []Brudd{{S: timen + 60, D: 100, K: "antenne"}}, timen, 0); ant.O != 35*20-100 {
		t.Errorf("omstart av antennen: %d", ant.O)
	}
}

func TestHistorikkUtenReserveFartOgEtterRydd(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "maal"), 0o700); err != nil {
		t.Fatal(err)
	}
	glemHistorikk()
	naa := time.Date(2026, 12, 20, 12, 0, 30, 0, time.Local)
	l := &Lager{dir: dir, vaer: map[int64]Vaer{}, merk: map[int64]Merknad{}}
	l.settBehold(31)
	for i := 10; i >= 1; i-- {
		m := Minutt{T: naa.Unix() - 30 - int64(i*60), A: 30, B: 34, N: 12}
		leggTilLinje(l.dagFil(time.Unix(m.T, 0)), m)
		l.min = append(l.min, m)
	}
	// To fartstester i samme rute: den ene gikk over reservelinja og skal ikke trekke ned grafen.
	ft := naa.Unix() - 330
	l.fart = []Fart{{T: ft, Ned: 200, Opp: 20}, {T: ft + 10, Ned: 10, Opp: 1, AL: true}}
	h := l.historikk("1t", 0, naa)
	funnet := false
	for _, p := range h.Punkter {
		if p.Ned > 0 {
			funnet = true
			if p.Ned != 200 || p.Opp != 20 {
				t.Errorf("testen over reservelinja kom med i grafen: %+v", p)
			}
		}
	}
	if !funnet || h.Sum.Tester != 1 || h.Sum.Ned != 200 {
		t.Errorf("fartstesten mangler: funnet %v, sum %+v", funnet, h.Sum)
	}
	// En dag for 100 dager siden: ferdig dag som huskes. Når rydd sletter fila, skal året ikke vise den lenger.
	gammel := naa.AddDate(0, 0, -100)
	leggTilLinje(l.dagFil(gammel), Minutt{T: gammel.Unix(), A: 50, B: 50, N: 12})
	if aar := l.historikk("1aa", 0, naa); aar.Sum.Min != 11 {
		t.Fatalf("året før rydding: %d minutter", aar.Sum.Min)
	}
	l.rydd() // sletter etter klokka nå: fila fra 100 dager før 20.12.2026 er uansett eldre enn 31 dager
	if _, err := os.Stat(l.dagFil(gammel)); err == nil {
		t.Skip("klokka på maskinen står før testdatoen: rydd slettet ikke fila")
	}
	if aar := l.historikk("1aa", 0, naa); len(aar.Dager) != 1 {
		t.Errorf("året viser fortsatt en dag som er slettet: %d dager", len(aar.Dager))
	}
}
