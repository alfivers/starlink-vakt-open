package main

import (
	"strings"
	"testing"
	"time"
)

func TestTreFartstester(t *testing.T) {
	sone := time.FixedZone("n", 3600)
	kl := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, sone) }
	for _, p := range [][2]time.Time{
		{kl(20, 0, 0), kl(20, 4, 3)},
		{kl(20, 4, 3), kl(20, 8, 18)},
		{kl(20, 12, 0), kl(20, 20, 33)},
		{kl(20, 23, 0), kl(21, 4, 3)},
	} {
		if g := nesteTreGanger(p[0], 13*time.Minute); !g.Equal(p[1]) {
			t.Errorf("etter %v: fikk %v, ventet %v", p[0], g, p[1])
		}
	}
}

func TestFarevarsel(t *testing.T) {
	na := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC).Unix()
	svar := `{"features":[
	{"properties":{"event":"wind","eventAwarenessName":"Kraftige vindkast","description":"Ventet 30 m/s.","awareness_level":"3; orange; Severe","geographicDomain":"land","status":"Actual"},"when":{"interval":["2026-12-21T10:00:00+00:00","2026-12-21T19:00:00+00:00"]}},
	{"properties":{"event":"gale","eventAwarenessName":"Kuling","awareness_level":"2; yellow; Moderate","geographicDomain":"marine"},"when":{"interval":["2026-12-20T10:00:00+00:00","2026-12-20T19:00:00+00:00"]}},
	{"properties":{"event":"snow","eventAwarenessName":"Snø","awareness_level":"2; yellow; Moderate","geographicDomain":"land"},"when":{"interval":["2026-12-19T10:00:00+00:00","2026-12-19T19:00:00+00:00"]}}]}`
	if _, ok := tolkFare(strings.NewReader("<html>"), na); ok {
		t.Error("et ødelagt svar skal ikke slette varslene")
	}
	f, ok := tolkFare(strings.NewReader(svar), na)
	if !ok || len(f) != 1 || f[0].Niva != 3 {
		t.Fatalf("bare vindvarselet på land som ikke er over: %+v", f)
	}
	if v := fareVarsel(f[0], "Smøla", na); v.Type != "storm" || !strings.Contains(v.Tittel, "på vei · Smøla") || !strings.Contains(v.Tekst, "mandag") {
		t.Fatalf("på forhånd: %+v", v)
	}
	if v := fareVarsel(f[0], "", f[0].Start+60); v.Type != "storm_naa" || !v.Alvor || !strings.Contains(v.Tekst, "Programmet følger med") {
		t.Fatalf("når den er her: %+v", v)
	}
}

func TestSnoOgSol(t *testing.T) {
	na := int64(1_800_000_000)
	x := func(v float64) *float64 { return &v }
	timer := []Vaer{{T: na + 3600, Temp: x(-2), Nedbor: x(3)}, {T: na + 7200, Temp: x(-1), Nedbor: x(3)}, {T: na + 9000, Temp: x(3), Nedbor: x(9)}}
	if v := snoVarsel(timer, "", na); v == nil || !strings.Contains(v.Tekst, "6 cm") {
		t.Fatalf("snø: %+v", v)
	}
	if v := snoVarsel(timer[:1], "", na); v != nil {
		t.Fatal("lite snø skal ikke varsles")
	}
	if solVarsel([]Vaer{{T: na - 3600, Kp: x(8)}, {T: na - 600, Kp: x(3)}}, na) != nil {
		t.Fatal("siste måling gjelder")
	}
	if solVarsel([]Vaer{{T: na - 600, Kp: x(7.3)}}, na) == nil {
		t.Fatal("Kp 7 skal varsles")
	}
}

func TestVarselTak(t *testing.T) {
	v := &Varsler{ko: make(chan Varsel, 64), sist: map[string]int64{}}
	na := int64(1_800_000_000)
	vist := 0
	for i := 0; i < 30; i++ { // en melding i timen, av en type uten egen ro
		if v.leggTil(Varsel{Type: "tilbake"}, true, na+int64(i)*700) {
			vist++
		}
	}
	if vist != varselMaksDogn {
		t.Fatalf("viktige varsler: høyst %d i døgnet, fikk %d", varselMaksDogn, vist)
	}
	v = &Varsler{ko: make(chan Varsel, 64), sist: map[string]int64{}}
	vist = 0
	for i := 0; i < 30; i++ {
		if v.leggTil(Varsel{Type: "ny_punkt"}, true, na+int64(i)*3700) && int64(i)*3700 < 86400 {
			vist++
		}
	}
	if vist != varselMaksDogn-varselSpart {
		t.Fatalf("mindre viktige stopper før taket, fikk %d", vist)
	}
	if !v.leggTil(Varsel{Type: "storm", Nokkel: "a"}, true, na+200000) || v.leggTil(Varsel{Type: "storm", Nokkel: "a"}, true, na+205000) {
		t.Fatal("samme farevarsel skal bare komme én gang")
	}
}
