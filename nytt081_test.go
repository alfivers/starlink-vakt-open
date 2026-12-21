package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Mottaket skal kunne skille «av» fra eldre versjoner som ikke sier noe: ao er derfor alltid med, of bare ved feil.
func TestRapportSierOmOppdatering(t *testing.T) {
	b, err := json.Marshal(rapport{})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); !strings.Contains(s, `"ao":false`) || strings.Contains(s, `"of"`) {
		t.Fatalf("uventet innhold når automatisk oppdatering er av: %s", s)
	}
	b, _ = json.Marshal(rapport{AutoOppd: true, OppdFeil: true})
	if s := string(b); !strings.Contains(s, `"ao":true`) || !strings.Contains(s, `"of":true`) {
		t.Fatalf("uventet innhold når oppdateringen feilet: %s", s)
	}
}

func minuttKl(t time.Time, ping float32) Minutt { return Minutt{T: t.Unix(), A: ping, X: ping, N: 12} }

func TestReservelinje(t *testing.T) {
	for _, p := range []struct {
		navn                 []string
		mangler, sett, antNe bool
		vil                  string
	}{
		{[]string{"customer.osloxxx1.pop.starlinkisp.net."}, false, false, false, "sl"},
		{[]string{"host.telenor.no."}, false, true, false, "annen"},
		{[]string{"host.telenor.no."}, false, false, false, ""}, // aldri sett Starlink her: si ingenting
		{nil, true, true, false, ""},                            // uten navn holder ikke alene
		{nil, true, true, true, "annen"},
		{nil, false, true, true, ""}, // navnetjeneren svarte ikke
	} {
		if f := klassifiserLinje(p.navn, p.mangler, p.sett, p.antNe); f != p.vil {
			t.Errorf("%v %v %v %v ble %q, ikke %q", p.navn, p.mangler, p.sett, p.antNe, f, p.vil)
		}
	}
	var r reserveVakt
	if e, _ := r.sett("annen", 1000); !e {
		t.Fatal("overgangen til reserve ble ikke sett")
	}
	if e, _ := r.sett("", 1100); e {
		t.Fatal("«vet ikke» skal ikke endre noe")
	}
	if e, varte := r.sett("sl", 1600); !e || varte != 600 {
		t.Fatalf("tilbake på Starlink: %v %d", e, varte)
	}
	r.sett("annen", 2000)
	r.sett("annen", 2000+reserveMaks+1)
	if paa, _ := r.naa(); paa {
		t.Fatal("etter en uke er det den vanlige linja")
	}
	if e, _ := r.sett("annen", 2000+reserveMaks+60); e {
		t.Fatal("skal ikke starte på nytt før Starlink er sett igjen")
	}
}

func TestReservelinjeKreverFlereAvlesninger(t *testing.T) {
	l := &Lokal{dp: []dishProeve{{t: 960, aarsak: "NO_SATS"}, {t: 975, aarsak: "NO_SATS"}}}
	if l.utenNettSiden(1000) {
		t.Fatal("to avlesninger er for lite")
	}
	l.dp = append(l.dp, dishProeve{t: 990, aarsak: "NO_SATS"})
	if !l.utenNettSiden(1000) {
		t.Fatal("tre på rad skal holde")
	}
	l.dp = append(l.dp, dishProeve{t: 995})
	if l.utenNettSiden(1000) {
		t.Fatal("antennen er på nett igjen")
	}
}

func TestReserveHoldesUtenforTallene(t *testing.T) {
	l := nyttLager(t.TempDir())
	na := time.Now().Truncate(time.Minute)
	l.leggTilMinutt(minuttKl(na.Add(-2*time.Minute), 30))
	r := minuttKl(na.Add(-time.Minute), 90)
	r.AL = true
	l.leggTilMinutt(r)
	if n, alle := len(l.minutter(0)), len(l.alleMinutter(0)); n != 1 || alle != 2 {
		t.Fatalf("%d i tallene og %d i alt, skulle vært 1 og 2", n, alle)
	}
}

func TestNormalomraade(t *testing.T) {
	d := time.Date(2026, 12, 10, 14, 0, 0, 0, time.Local)
	var mm []Minutt
	for i := range 60 {
		mm = append(mm, minuttKl(d.Add(time.Duration(i)*time.Minute), float32(30+i%10)))
	}
	mm = append(mm, minuttKl(d.Add(-3*time.Hour), 500)) // én måling i en time er for lite
	n := normalomraade(mm)
	if n.Fra[14] < 30 || n.Til[14] > 39 || n.Fra[14] >= n.Til[14] || n.Til[11] != 0 || n.Dager != 1 {
		t.Fatalf("uventet: %v–%v, kl. 11: %v, dager %d", n.Fra[14], n.Til[14], n.Til[11], n.Dager)
	}
}

func TestToVeier(t *testing.T) {
	lag := func(n int, v4, v6 float32, bomHver int) (mm []Minutt) {
		for i := range n {
			m := Minutt{T: int64(i * 60), IN: true, I4: v4, I6: v6}
			if bomHver > 0 && i%bomHver == 0 {
				m.I6 = 0
			}
			mm = append(mm, m)
		}
		return
	}
	if toVeier([]Minutt{{A: 30}}) != nil {
		t.Fatal("uten IPv6 skal det ikke være noe kort")
	}
	for _, p := range []struct {
		mm  []Minutt
		vil string
	}{
		{lag(10, 30, 31, 0), "under en halv time"},
		{lag(100, 30, 31, 0), "omtrent like gode"},
		{lag(100, 30, 60, 0), "IPv6 er tregere, med 30 ms"},
		{lag(100, 60, 30, 0), "IPv4 er tregere"},
		{lag(100, 30, 31, 10), "IPv6 faller oftere ut"},
		{lag(100, 30, 0, 0), "får ikke kontakt"},
	} {
		if d := toVeier(p.mm).Dom; !strings.Contains(d, p.vil) {
			t.Errorf("%q mangler %q", d, p.vil)
		}
	}
	brudd := lag(40, 0, 0, 0)
	for i := range brudd {
		brudd[i].O = 60
	}
	if v := toVeier(append(lag(100, 30, 31, 0), brudd...)); v.N != 100 || v.Tap6 != 0 {
		t.Errorf("brudd på hele linja skal ikke telle: %+v", v)
	}
}

func TestFartstestVenter(t *testing.T) {
	for _, p := range []struct {
		ned, opp float64
		n        int
		vent     bool
	}{{100, 10, 2, false}, {2, 0.2, 10, false}, {3, 2.5, 10, true}, {40, 0.5, 10, true}} {
		if g := travelGrunn(p.ned, p.opp, p.n); (g != "") != p.vent {
			t.Errorf("%v ga %q", p, g)
		}
	}
	l := &Lokal{dp: []dishProeve{{t: 700, ned: 900}, {t: 900, ned: 10, opp: 1}, {t: 950, ned: 20, opp: 3}}}
	if ned, opp, n := l.trafikk(1000, 180); ned != 15 || opp != 2 || n != 2 {
		t.Errorf("snittet ble %v %v %d", ned, opp, n)
	}
}

func TestLagringstid(t *testing.T) {
	dir, na := t.TempDir(), time.Now()
	l := nyttLager(dir)
	l.leggTilMinutt(minuttKl(na, 30))
	fil := func(d int) string {
		return filepath.Join(dir, "maal", na.AddDate(0, 0, -d).Format("2006-01-02")+".jsonl")
	}
	for _, d := range []int{20, 100, 500} {
		if err := os.WriteFile(fil(d), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []int{5, 100} {
		l.leggTilBrudd(Brudd{S: na.AddDate(0, 0, -d).Unix(), D: 10})
		l.leggTilFart(Fart{T: na.AddDate(0, 0, -d).Unix(), Ned: 100})
	}
	finnes := func(d int) bool { _, err := os.Stat(fil(d)); return err == nil }
	l.settBehold(1100)
	l.rydd()
	if !finnes(500) || !finnes(100) {
		t.Fatal("med tre år skal ingenting slettes")
	}
	l.settBehold(7) // ikke et gyldig valg: standarden gjelder
	if l.beholdNaa() != beholdDager {
		t.Fatal("ugyldig valg ble godtatt")
	}
	l.rydd()
	if finnes(500) || !finnes(100) || len(l.alleBrudd(0)) != 2 {
		t.Fatal("standarden skal bare ta filer eldre enn 400 dager")
	}
	l.settBehold(31)
	l.rydd()
	if finnes(100) || !finnes(20) || !finnes(0) || len(l.alleBrudd(0)) != 1 || len(l.alleFart(0)) != 1 {
		t.Fatal("én måned skal ta alt som er eldre, og bare det")
	}
	if igjen := nyttLager(dir); len(igjen.alleBrudd(0)) != 1 || len(igjen.alleFart(0)) != 1 {
		t.Fatal("listene på disken stemmer ikke")
	}
}

func TestMerker(t *testing.T) {
	dir := t.TempDir()
	l := nyttLager(dir)
	na := time.Now().Truncate(time.Minute)
	midt := na.Add(-3 * time.Hour)
	for i := range 360 {
		m := minuttKl(na.Add(time.Duration(i-360)*time.Minute), 60)
		if m.T >= midt.Unix() {
			m.A = 35
		}
		l.leggTilMinutt(m)
	}
	var k merkeBok
	k.last(merkeFil(dir))
	if k.leggTil(na.Unix()+3600, "Framtid", na.Unix()) == "" || k.leggTil(na.Unix(), "  ", na.Unix()) == "" || k.leggTil(na.AddDate(0, 0, -40).Unix(), "Gammelt", na.Unix()) == "" {
		t.Fatal("ugyldige merker ble godtatt")
	}
	if why := k.leggTil(midt.Unix(), "Byttet ruter", na.Unix()); why != "" {
		t.Fatal(why)
	}
	m := k.alle(l, na.Unix())
	if len(m) != 1 || m[0].For == nil || m[0].Etter == nil || m[0].Ferdig || !strings.HasPrefix(m[0].Dom, "Pingen er lavere (60 → 35 ms)") {
		t.Fatalf("uventet sammenligning: %+v", m)
	}
	var igjen merkeBok
	igjen.last(merkeFil(dir))
	if len(igjen.l) != 1 || igjen.l[0].Tekst != "Byttet ruter" {
		t.Fatal("merket ble ikke lagret")
	}
	igjen.slett(midt.Unix())
	igjen.last(merkeFil(dir))
	if len(igjen.l) != 0 {
		t.Fatal("merket ble ikke slettet")
	}
	if d := merkeDom(&MerkeTall{Ping: 30, Tap: 0.1}, &MerkeTall{Ping: 31, Tap: 0.2}); d != "Ingen merkbar forskjell." {
		t.Fatal(d)
	}
}

func TestSamleBeholderToppen(t *testing.T) {
	var mm []Minutt
	for i := range 15 {
		mm = append(mm, Minutt{T: int64(900 + i*60), A: 30, X: 40, Mx: 45, N: 12})
	}
	mm[7].Mx = 480
	if s := samle(mm, 900); len(s) != 1 || s[0].Mx != 480 {
		t.Fatalf("toppen forsvant: %+v", s)
	}
}

func TestKrasjrapportErRenset(t *testing.T) {
	raa := "Starlink-vakt 0.8.1 (test)\npanic: feil hos kari på PC-KARI 192.168.1.20\n\ngoroutine 7 [running]:\nmain.(*App).send(0xc000123456, {0x1, 0x2})\n\tC:/Users/kari/x/sender.go:12 +0x1f\nnøkkel " + strings.Repeat("ab", 32) + "\n\ngoroutine 8 [select]:\nmain.annen()\n"
	r := rensKrasj(raa, time.Now(), []string{"C:/Users/kari", "PC-KARI", "kari"})
	for _, x := range []string{"kari", "KARI", "192.168", "abab", "c000123456", "annen"} {
		if strings.Contains(r, x) {
			t.Errorf("%q er fortsatt med:\n%s", x, r)
		}
	}
	for _, x := range []string{"0.8.1", "panic: feil hos", "main.(*App).send", "sender.go:12"} {
		if !strings.Contains(r, x) {
			t.Errorf("%q mangler:\n%s", x, r)
		}
	}
	if rensKrasj("Starlink-vakt 0.8.1 (test)\n", time.Now(), nil) != "" {
		t.Error("vanlig avslutning er ikke et krasj")
	}
	if n := len([]rune(rensKrasj("x\npanic\ngoroutine 1\n"+strings.Repeat("main.f()\n", 2000), time.Now(), nil))); n > krasjMaks {
		t.Errorf("rapporten er %d tegn", n)
	}
}

func TestNokkelIkkeIKlartekst(t *testing.T) {
	dir := t.TempDir()
	a, err := nyApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	id, nokkel := a.cfg.ID, a.cfg.Nokkel
	a.lagre()
	a.cfg.NokkelK = "ukjent-lager"
	a.lagre()
	filer, _ := os.ReadDir(dir)
	for _, f := range filer {
		if b, _ := os.ReadFile(filepath.Join(dir, f.Name())); strings.Contains(string(b), nokkel) {
			t.Errorf("nøkkelen står fortsatt i %s", f.Name())
		}
	}
	if a.cfg.Nokkel != nokkel || a.cfg.ID != id {
		t.Error("nøkkelen skal fortsatt finnes i minnet")
	}
}
