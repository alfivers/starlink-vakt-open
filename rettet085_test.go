package main

// Tester for rettelsene i 0.8.5: korte brudd, brudd når maskinen mister nettet, brudd over reservelinja,
// lengste strekk uten brudd, minuttskiftet og eksporten.

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Et utfall på tre til fem sekunder: det gode svaret etterpå kommer inn før det siste tapet er meldt.
// Før ble det nedetid i minuttet, men ikke noe brudd.
func TestKortBruddBlirBrudd(t *testing.T) {
	t0 := time.Now().Add(-2 * time.Minute).Truncate(time.Minute)
	paa := func(sek int, ms float32) pingSvar {
		return pingSvar{maal: sek % 2, ms: ms, tid: t0.Add(time.Duration(sek) * time.Second)}
	}
	// Slik kommer meldingene inn: pingene sendt i sekund 2, 4 og 5 tapes (meldt 1,5 s etter), den i sekund 6 svarer straks.
	type steg struct {
		send bool
		s    pingSvar
	}
	forlop := []steg{{true, paa(0, 30)}, {false, paa(0, 30)}, {true, paa(2, 0)}, {false, paa(2, 0)}, {true, paa(4, 0)}, {true, paa(5, 0)},
		{false, paa(4, 0)}, {true, paa(6, 30)}, {false, paa(6, 30)}, {false, paa(5, 0)}, {true, paa(7, 30)}, {false, paa(7, 30)}}

	// Uten rekkefølgen (slik det var): ikke noe brudd.
	gl := nyttLager(t.TempDir())
	gm := nyMaaler(gl)
	gm.lokal = &Lokal{}
	for _, x := range forlop {
		if !x.send {
			s := x.s
			gm.registrer(&s)
		}
	}
	if len(gl.hvertBrudd(0)) != 0 {
		t.Fatal("testen beskriver ikke feilen lenger: rekkefølgen svarene kom i, ga et brudd")
	}

	l := nyttLager(t.TempDir())
	m := nyMaaler(l)
	m.lokal = &Lokal{}
	var r pingRekke
	var buf []pingSvar
	for _, x := range forlop {
		if x.send {
			r.sendt(x.s.tid)
			continue
		}
		for _, s := range r.inn(x.s) {
			m.registrer(&s)
			buf = append(buf, s)
		}
	}
	for i := 1; i < len(buf); i++ {
		if buf[i].tid.Before(buf[i-1].tid) {
			t.Fatalf("svarene ble ikke behandlet i den rekkefølgen pingene ble sendt: %v før %v", buf[i-1].tid, buf[i].tid)
		}
	}
	bb := l.hvertBrudd(0)
	if len(bb) != 1 || bb[0].S != t0.Unix()+2 || bb[0].D != 4 {
		t.Fatalf("ventet ett brudd på 4 sekunder fra sekund 2, fikk %+v", bb)
	}
	// Nedetiden i minuttet skal være like lang som bruddet (før: 3, ett per tapt ping).
	if mn, _ := sammendrag(buf, 0, nil); mn.O != bb[0].D {
		t.Errorf("minuttet har %d sekunder nede, bruddet varte %d", mn.O, bb[0].D)
	}
	// En ping som aldri blir meldt, skal ikke holde de andre igjen for alltid.
	var h pingRekke
	h.sendt(t0)
	h.sendt(t0.Add(time.Second))
	if len(h.inn(paa(1, 30))) != 0 {
		t.Fatal("svaret skulle vente på den eldre pingen")
	}
	if ut := h.foreldet(t0.Add(10 * time.Second)); len(ut) != 1 || ut[0].ms != 30 {
		t.Errorf("etter ventetiden skal svaret slippes: %+v", ut)
	}
}

// Rundt minuttskiftet: tapet hører til minuttet pingen ble sendt i, og et svar som kommer for sent, skal merkes der.
func TestTapOgSeneSvarVedMinuttskiftet(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0) // helt minutt
	x := minuttSamler{start: t0}
	var r pingRekke
	inn := func(s pingSvar) (ut []ferdigMinutt) {
		for _, k := range r.inn(s) {
			ut = append(ut, x.legg(k)...)
		}
		return ut
	}
	for i := 0; i < 59; i++ {
		s := pingSvar{maal: i % 2, ms: 30, tid: t0.Add(time.Duration(i) * time.Second)}
		r.sendt(s.tid)
		inn(s)
	}
	tapt := pingSvar{maal: 1, tid: t0.Add(59 * time.Second)}
	god := pingSvar{maal: 0, ms: 30, tid: t0.Add(60 * time.Second)}
	r.sendt(tapt.tid)
	r.sendt(god.tid)
	if ut := inn(god); len(ut) != 0 || len(x.buf) != 59 { // svarte etter 30 ms, mens pingen fra :59 ennå ikke er meldt
		t.Fatalf("det gode svaret skal vente: %d ferdige, %d i minuttet", len(ut), len(x.buf))
	}
	if ut := inn(tapt); len(ut) != 0 { // meldt som uteblitt kl. :00,5
		t.Fatalf("minuttet ble lagret før sene svar rakk fram: %+v", ut)
	}
	sen := tapt
	sen.sent = true
	x.merkSen(sen) // svaret kom likevel, kl. :01
	if ut := x.moden(t0.Add(62 * time.Second)); ut != nil {
		t.Fatal("minuttet skal holdes igjen i tre sekunder")
	}
	ut := x.moden(t0.Add(63 * time.Second))
	if len(ut) != 1 || !ut[0].start.Equal(t0) || len(ut[0].buf) != 60 {
		t.Fatalf("minuttet som er over: %+v", ut)
	}
	mn, _ := sammendrag(ut[0].buf, 0, nil)
	if mn.N != 60 || mn.S != 1 || mn.L != 0 || mn.LB != 0 {
		t.Errorf("det sene svaret skal stå som sent i sitt eget minutt, ikke som pakketap: %+v", mn)
	}
	if len(x.buf) != 1 || !x.buf[0].tid.Equal(god.tid) {
		t.Errorf("det nye minuttet skal bare ha sin egen ping: %+v", x.buf)
	}
	if alt := x.alt(); len(alt) != 1 || !alt[0].start.Equal(t0.Add(time.Minute)) || len(x.buf) != 0 {
		t.Errorf("ved stopp skal resten ut: %+v", alt)
	}
}

// Maskinen mister selv nettet midt i et brudd som alt er bekreftet: bruddet skal tas vare på, og saken lukkes.
func TestBruddNaarMaskinenMisterNettet(t *testing.T) {
	l := nyttLager(t.TempDir())
	m := nyMaaler(l)
	m.lokal = &Lokal{}
	t0 := time.Now().Add(-5 * time.Minute).Truncate(time.Second)
	ping := func(sek int, ms float32) {
		m.registrer(&pingSvar{tid: t0.Add(time.Duration(sek) * time.Second), ms: ms})
	}
	ping(0, 30)
	for i := 1; i <= 21; i++ {
		ping(i, 0)
	}
	m.avbrytUtenNett()
	bb := l.hvertBrudd(0)
	if len(bb) != 1 || bb[0].S != t0.Unix()+1 || bb[0].D != 20 || m.naa().Brudd {
		t.Fatalf("et brudd på 20 sekunder forsvant da maskinen mistet nettet: %+v", bb)
	}
	// De første sekundene uten Wi-Fi ser ut som et brudd, men er det ikke.
	for i := 40; i <= 45; i++ {
		ping(i, 0)
	}
	m.avbrytUtenNett()
	if len(l.hvertBrudd(0)) != 1 || m.naa().Brudd {
		t.Fatalf("noen sekunder uten nett på maskinen ble til et brudd: %+v", l.hvertBrudd(0))
	}

	// Loggen: bruddet avsluttes uten «Linja er tilbake», og saken står ikke åpen.
	for _, slutt := range []tilstand{{Nettet: "nei", Uro: "-"}, {Nettet: "ja", Uro: "-", Pause: true}} {
		var s overvaker
		var logg []Hendelse
		logg = append(logg, s.steg(tilstand{Nettet: "ja", Uro: "-"}, 1000)...)
		logg = append(logg, s.steg(tilstand{Nettet: "ja", Uro: "-", Brudd: true, BruddFra: 1000}, 1005)...)
		logg = append(logg, s.steg(slutt, 1010)...)
		logg = append(logg, s.steg(slutt, 1015)...)
		har := map[string]int{}
		for _, h := range logg {
			har[h.Tittel]++
		}
		if har[bruddUferdig] != 1 || har["Linja er tilbake"] != 0 {
			t.Errorf("pause %v: %v", slutt.Pause, har)
		}
		for _, sak := range byggSaker(logg, nil, 2000) {
			if sak.Slag == "brudd" && sak.Status == "aapen" {
				t.Errorf("pause %v: saken står åpen: %+v", slutt.Pause, sak)
			}
		}
	}

	// «Du er på nett igjen» sies først når en ping har svart og maskinen har nett.
	if linjaSvarer(Naa{Tid: 100}, 105, false) || linjaSvarer(Naa{A: 30, Tid: 100}, 105, true) || linjaSvarer(Naa{A: 30, Tid: 100}, 200, false) || linjaSvarer(Naa{A: 30, Tid: 100, Brudd: true}, 105, false) {
		t.Error("linja regnes som oppe uten at en ping har svart nå")
	}
	if !linjaSvarer(Naa{B: 30, Tid: 100}, 105, false) {
		t.Error("en ping svarte: linja er oppe")
	}
	if v := tilbakeVarsel(bb); v != nil {
		t.Errorf("et brudd under ett minutt får ikke eget varsel: %+v", v)
	}
	if v := tilbakeVarsel([]Brudd{{S: 1, D: 30}, {S: 100, D: 125, K: "nett"}}); v == nil || !strings.Contains(v.Tekst, "2 min 5 sek") || !strings.Contains(v.Tekst, varselAarsak["nett"]) {
		t.Errorf("fikk %+v", v)
	}
}

// Et brudd mens linja går over reservelinja, hører ikke til Starlink-tallene. Gamle brudd uten merket leses som før.
func TestBruddOverReservelinja(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "brudd.jsonl"), []byte(`{"s":1700000000,"d":40,"k":"nett","kd":"NO_SATS"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l := nyttLager(dir)
	if bb := l.alleBrudd(0); len(bb) != 1 || bb[0].AL || bb[0].D != 40 {
		t.Fatalf("et brudd lagret av en eldre versjon ble ikke lest riktig: %+v", bb)
	}
	m := nyMaaler(l)
	m.lokal = &Lokal{}
	reserve := true
	m.reserve = func() bool { return reserve }
	t0 := time.Now().Add(-10 * time.Minute).Truncate(time.Minute)
	minutt := func(start time.Time) { // et helt minutt uten tap, lagret slik løkka gjør det
		var buf []pingSvar
		for i := 0; i < 60; i += 5 {
			buf = append(buf, pingSvar{maal: i / 5 % 2, ms: 30, tid: start.Add(time.Duration(i) * time.Second)})
		}
		m.lagreMinutt(start, buf, nil)
	}
	ping := func(sek int, ms float32) {
		m.registrer(&pingSvar{tid: t0.Add(time.Duration(sek) * time.Second), ms: ms})
	}
	minutt(t0) // linja går over reserven
	for i := 60; i < 70; i++ {
		ping(i, 0)
	}
	ping(70, 30)
	reserve = false
	minutt(t0.Add(time.Minute)) // tilbake på Starlink
	for i := 120; i < 130; i++ {
		ping(i, 0)
	}
	ping(130, 30)

	alle := l.hvertBrudd(t0.Unix())
	if len(alle) != 2 || !alle[0].AL || alle[1].AL {
		t.Fatalf("bare bruddet over reservelinja skal merkes: %+v", alle)
	}
	sl := l.alleBrudd(t0.Unix())
	if len(sl) != 1 || sl[0].S != t0.Unix()+120 {
		t.Fatalf("Starlink-tallene skal bare ha bruddet på Starlink: %+v", sl)
	}
	// Det som sendes, fordeler bruddsekundene på årsak: et brudd over reservelinja med kjent årsak skal ikke med.
	r := Brudd{S: t0.Unix() + 200, D: 30, K: "nett", AL: true}
	l.leggTilBrudd(r)
	if _, on, _, _, _ := aarsakSekunder(l.hvertBrudd(0), r.S-r.S%3600); on == 0 {
		t.Fatal("testen måler ikke noe: bruddet ligger ikke i timen")
	}
	if _, on, _, _, _ := aarsakSekunder(l.alleBrudd(0), r.S-r.S%3600); on != 0 {
		t.Errorf("bruddet over reservelinja kom med i det som sendes: %d sekunder", on)
	}
	glemHistorikk()
	h := l.historikk("1t", 0, time.Now())
	if h.Sum.Brudd != 1 || h.Sum.Lengste != 10 {
		t.Errorf("historikken teller bruddet over reservelinja: %+v", h.Sum)
	}
	// Merket overlever en omstart.
	if ny := nyttLager(dir); len(ny.hvertBrudd(t0.Unix())) != 3 || len(ny.alleBrudd(t0.Unix())) != 1 {
		t.Errorf("etter omstart: %+v", ny.hvertBrudd(0))
	}
}

// «Lengste strekk uten brudd» skal ikke telle tid programmet ikke målte.
func TestLengsteRoligTellerBareMaaltTid(t *testing.T) {
	mm := maalt{}
	mm.legg(0, 60, roligGlippe)
	mm.legg(60, 120, roligGlippe)
	mm.legg(400, 1000, roligGlippe) // fire og et halvt minutt uten målinger: samme strekk
	mm.legg(5000, 6000, roligGlippe)
	if len(mm) != 2 || mm[0] != [2]int64{0, 1000} {
		t.Fatalf("målte tidsrom: %v", mm)
	}
	if r := lengsteRolig(mm, nil, 0, 10000); r != 1000 {
		t.Errorf("uten brudd: %d", r)
	}
	if r := lengsteRolig(mm, []Brudd{{S: 5200, D: 100}, {S: 400, D: 100}}, 0, 10000); r != 700 {
		t.Errorf("med brudd: %d, ventet 700 (fra 5300 til 6000)", r)
	}
	if r := lengsteRolig(mm, nil, 5500, 5800); r != 300 {
		t.Errorf("avgrenset til perioden: %d", r)
	}

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "maal"), 0o700); err != nil {
		t.Fatal(err)
	}
	glemHistorikk()
	naa := time.Date(2026, 12, 20, 12, 0, 30, 0, time.Local)
	l := &Lager{dir: dir, vaer: map[int64]Vaer{}, merk: map[int64]Merknad{}}
	for _, timerSiden := range []int64{8, 0} { // ti minutter for åtte timer siden, og ti minutter nå: maskinen var av imellom
		for i := int64(10); i >= 1; i-- {
			l.min = append(l.min, Minutt{T: naa.Unix() - 30 - timerSiden*3600 - i*60, A: 30, B: 34, N: 12})
		}
	}
	l.brudd = []Brudd{{S: naa.Unix() - 30 - 8*3600 - 600 + 120, D: 30}}
	h := l.historikk("24t", 0, naa)
	if h.Sum.Min != 20 || h.Sum.Brudd != 1 {
		t.Fatalf("døgnet: %+v", h.Sum)
	}
	if h.Sum.Rolig != 600 {
		t.Errorf("lengste strekk uten brudd er %d sekunder, ventet 600 (de ti minuttene nå, ikke de åtte timene maskinen var av)", h.Sum.Rolig)
	}
}

// Eksporten skal gi alt som er lagret, ikke bare måneden som ligger i minnet.
func TestEksportGirAltSomErLagret(t *testing.T) {
	dir := t.TempDir()
	l := nyttLager(dir)
	na := time.Now().Truncate(time.Minute)
	for _, d := range []int{-200, -100, -40} { // eldre enn minnet (31 dager)
		x := na.AddDate(0, 0, d)
		leggTilLinje(l.dagFil(x), Minutt{T: x.Unix(), A: 40, B: 41, N: 12})
	}
	l.leggTilMinutt(Minutt{T: na.Unix() - 120, A: 30, B: 31, N: 12, AL: true})
	l.leggTilMinutt(Minutt{T: na.Unix() - 60, A: 30, B: 31, N: 12})
	if len(l.alleMinutter(0)) != 2 {
		t.Fatalf("minnet: %d", len(l.alleMinutter(0)))
	}
	var tt []int64
	l.hverLagret(func(m Minutt) { tt = append(tt, m.T) })
	if len(tt) != 5 {
		t.Fatalf("ventet 5 lagrede minutter, fikk %d", len(tt))
	}
	for i := 1; i < len(tt); i++ {
		if tt[i] <= tt[i-1] {
			t.Errorf("ikke i tidsrekkefølge: %v", tt)
		}
	}
	a := &App{lager: l}
	w := httptest.NewRecorder()
	a.apiEksport(w, httptest.NewRequest("GET", "/api/eksport.csv", nil))
	linjer := strings.Split(strings.TrimSpace(w.Body.String()), "\n")
	if len(linjer) != 6 { // overskrift og fem minutter
		t.Fatalf("eksporten har %d linjer, ventet 6", len(linjer))
	}
	if !strings.HasPrefix(linjer[1], na.AddDate(0, 0, -200).Format("2006-01-02 15:04")+";40,0;41,0;") || !strings.HasSuffix(strings.TrimSpace(linjer[4]), ";true;0;0") {
		t.Errorf("første og nest siste linje: %q / %q", linjer[1], linjer[4])
	}
	if o, r := strings.Count(linjer[0], ";"), strings.Count(linjer[1], ";"); o != r {
		t.Errorf("overskriften har %d skilletegn, radene %d", o, r)
	}
}
