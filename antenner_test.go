package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func nyBok(t *testing.T) (*antBok, string) {
	dir := t.TempDir()
	b := &antBok{}
	b.last(dir)
	t.Cleanup(func() { antAndre.Store(nil); antSalt.Store(nil) })
	return b, dir
}

// ID-en skal aldri havne i fila, og avtrykket skal være likt hver gang på samme maskin og ulikt på en annen.
func TestAntennetrykk(t *testing.T) {
	b, dir := nyBok(t)
	id := []byte("ut-hemmelig-serienummer")
	x := antennetrykk(id)
	if len(x) != 16 || x != antennetrykk(id) || x == antennetrykk([]byte("ut-en-annen")) {
		t.Fatalf("avtrykket duger ikke: %q", x)
	}
	b.sett(x, 1000)
	f, _ := os.ReadFile(b.fil)
	if !strings.Contains(string(f), x) || strings.Contains(string(f), "hemmelig") {
		t.Errorf("fila: %s", f)
	}
	(&antBok{}).last(dir) // samme nøkkel etter omstart
	if antennetrykk(id) != x {
		t.Error("avtrykket ble et annet etter omstart")
	}
	(&antBok{}).last(t.TempDir())
	if antennetrykk(id) == x {
		t.Error("to maskiner ga samme avtrykk")
	}
	if antennetrykk(nil) != "" {
		t.Error("en antenne uten ID skal ikke få avtrykk")
	}
}

func TestToSteder(t *testing.T) {
	b, _ := nyBok(t)
	na := int64(600000)
	if h, _ := b.sett("hjem", na); h != antSamme || b.Spoer || b.Sted != 1 {
		t.Fatal("den første antennen skal ikke gi spørsmål")
	}
	b.sett("hytte", na+600)
	if h, _ := b.sett("hjem", na+610); h != antSamme || len(b.Perioder) != 1 {
		t.Fatal("én avlesning er ikke nok til å bytte")
	}
	b.sett("hytte", na+1200)
	if h, _ := b.sett("hytte", na+1210); h != antNy || !b.Spoer {
		t.Fatal("en ny antenne skal gi spørsmål")
	}
	if annetSted(na) || annetSted(na+1300) {
		t.Error("før svaret skal ingenting holdes utenfor")
	}
	if _, why := b.svar("nytt", " ", 0); why == "" {
		t.Error("et sted uten navn ble godtatt")
	}
	id, why := b.svar("nytt", "Hytta <b>", 0)
	if why != "" || id != 2 || b.sted(2).Navn != "Hytta b" {
		t.Fatalf("svaret ga %d %q %+v", id, why, b.Steder)
	}
	b.Sted = id // som byttSted gjør
	b.regnUt()
	if !annetSted(na) || annetSted(na+1300) {
		t.Error("på hytta skal tallene hjemmefra holdes utenfor")
	}
	b.sett("hjem", na+9000)
	h, sted := b.sett("hjem", na+9010)
	if h != antTilbake || sted != 1 || b.Spoer {
		t.Fatalf("hjemme igjen: %v %d", h, sted)
	}
	b.Sted = sted
	b.regnUt()
	if annetSted(na) || !annetSted(na+1300) || annetSted(na+9100) {
		t.Error("hjemme skal tallene fra hytta holdes utenfor")
	}
	if b.sammeSted("hjem", "hytte", na+9100) {
		t.Error("to steder ble regnet som ett")
	}
}

func TestByttetAntenneOgAngre(t *testing.T) {
	b, _ := nyBok(t)
	b.sett("gammel", 60000)
	b.sett("ny", 120000)
	b.sett("ny", 120010)
	if id, why := b.svar("byttet", "", 0); id != 0 || why != "" || b.Spoer {
		t.Fatalf("%d %q", id, why)
	}
	if annetSted(60000) || annetSted(130000) || !b.sammeSted("gammel", "ny", 130000) {
		t.Error("byttet antenne: alt hører til samme sted")
	}
	if id, why := b.svar("angre", "", 0); id != 0 || why != "" || !b.Spoer || !b.Igjen {
		t.Fatalf("angre: %d %q", id, why)
	}
	id, _ := b.svar("nytt", "Hytta", 0)
	b.Sted = id
	b.ryddSteder()
	if tilbake, _ := b.svar("angre", "", 0); tilbake != 0 || len(b.Steder) != 2 || b.kjent("ny").Sted != id {
		t.Errorf("angre skal ikke endre noe før svaret: %d %+v", tilbake, b.Steder)
	}
	if id, why := b.svar("sted", "", 1); id != 1 || why != "" || b.Spoer || b.Igjen {
		t.Fatalf("tilbake til Hjemme: %d %q", id, why)
	}
	b.Sted = 1
	b.ryddSteder()
	if len(b.Steder) != 1 {
		t.Errorf("stedet uten antenne ble liggende: %+v", b.Steder)
	}
}

// Innsikten følger den nye antennen når nøkkelen er ny, eller når spørsmålet ikke er besvart etter et døgn.
func TestInnsiktenFoelgerAntennen(t *testing.T) {
	antenner.last(t.TempDir())
	t.Cleanup(func() { antenner.toem(); antenner.fil = ""; antSalt.Store(nil) })
	na := int64(600000)
	x := &Innsikt{Trykk: "fra en gammel nøkkel", Sw: []Programvare{{Sw: "1"}}}
	antenner.sett("a", na)
	if !x.riktigAntenne("a", "1", na) || x.Trykk != "a" || len(x.Sw) != 1 {
		t.Fatalf("det gamle avtrykket stoppet innsikten: %+v", x)
	}
	antenner.sett("b", na+100)
	antenner.sett("b", na+110)
	if x.riktigAntenne("b", "2", na+200) || x.gjelderHer() {
		t.Error("en ny antenne uten svar skal ikke blandes inn")
	}
	if !x.riktigAntenne("b", "2", na+2*antSvarFrist) || x.Trykk != "b" || x.Sw[0].Sw != "2" || !x.gjelderHer() {
		t.Errorf("uten svar etter et døgn skal den nye gjelde: %+v", x)
	}
}

// Et merke satt hjemme regnes med målingene hjemmefra, også når uka er over mens brukeren er på hytta.
func TestMerketFoelgerStedet(t *testing.T) {
	antenner.last(t.TempDir())
	t.Cleanup(func() { antenner.toem(); antenner.fil = ""; antSalt.Store(nil) })
	na := time.Now().Unix() / 60 * 60
	l := nyttLager(t.TempDir())
	for i := int64(400); i > 0; i-- {
		l.leggTilMinutt(Minutt{T: na - i*60, A: 30, N: 12})
	}
	antenner.Naa, antenner.Sted = "b", 2
	antenner.Steder = []AntSted{{ID: 1, Navn: "Hjemme"}, {ID: 2, Navn: "Hytta"}}
	antenner.Antenner = []antKjent{{"a", 1}, {"b", 2}}
	antenner.Perioder = []antPeriode{{0, "a"}, {na - 100*60, "b"}}
	antenner.regnUt()
	k := &merkeBok{l: []Merke{{T: na - 200*60, Tekst: "Flyttet antennen"}}}
	m := k.alle(l, na)[0]
	if m.For == nil || m.Etter == nil || m.For.Min != 200 || m.Etter.Min != 100 {
		t.Errorf("merket ble %+v %+v", m.For, m.Etter)
	}
	if mm, _, annen := l.linjeNaa(na-86400, 300); annen || len(mm) != 100 {
		t.Errorf("minutter fra et annet sted ble regnet som en annen linje: %v %d", annen, len(mm))
	}
}

// Statistikken følger stedet: minutter, brudd og fartstester fra det andre stedet er ikke med.
func TestLageretFoelgerStedet(t *testing.T) {
	b, _ := nyBok(t)
	na := time.Now().Unix() / 60 * 60
	l := nyttLager(t.TempDir())
	for _, d := range []int64{7200, 3600} {
		l.leggTilMinutt(Minutt{T: na - d, A: 30, N: 12})
		l.leggTilFart(Fart{T: na - d, Ned: 100})
	}
	klokkeSikker.Store(true)
	defer klokkeSikker.Store(false)
	l.leggTilBrudd(Brudd{S: na - 7200, D: 30})
	b.Sted, b.Steder = 1, []AntSted{{ID: 1, Navn: "Hjemme"}, {ID: 2, Navn: "Hytta"}}
	b.Antenner = []antKjent{{"a", 1}, {"b", 2}}
	b.Perioder = []antPeriode{{0, "a"}, {na - 5000, "b"}}
	b.Sted = 2
	b.regnUt()
	if n, f, x, alle := len(l.minutter(0)), len(l.alleFart(0)), len(l.alleBrudd(0)), len(l.alleMinutter(0)); n != 1 || f != 1 || x != 0 || alle != 2 {
		t.Errorf("minutter %d, fart %d, brudd %d, alle %d", n, f, x, alle)
	}
}

// Målinger fra et nytt sted sendes ikke før vi vet hvor det er. Et ubesvart spørsmål stopper ikke sendingen for alltid.
func TestSendingenVenterPaaStedet(t *testing.T) {
	antenner.last(t.TempDir())
	t.Cleanup(func() { antenner.toem(); antenner.fil = ""; antSalt.Store(nil) })
	a := &App{cfg: Config{Postnr: "0150"}}
	na := int64(600000)
	antenner.sett("hjem", na)
	if a.manglerSted(na) != "" {
		t.Error("én antenne skal ikke stoppe noe")
	}
	antenner.sett("hytte", na+100)
	antenner.sett("hytte", na+110)
	if a.manglerSted(na+200) == "" || a.manglerSted(na+2*antSvarFrist) != "" {
		t.Error("spørsmålet skal holde sendingen igjen i et døgn")
	}
	antenner.svar("nytt", "Hytta", 0)
	a.cfg.Postnr = ""
	if a.manglerSted(na+200) == "" {
		t.Error("et sted uten postnummer skal holde sendingen igjen")
	}
}
