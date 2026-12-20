package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func TestGpsOverTid(t *testing.T) {
	x := &Innsikt{}
	na := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	x.gpsMaalt(0, false, na.Unix())
	if len(x.Gps) != 0 {
		t.Fatal("en antenne som ikke oppgir antallet, skal ikke gi null satellitter")
	}
	x.gpsMaalt(30, true, na.Unix()-7200)
	x.gpsMaalt(20, true, na.Unix()-7140)
	x.gpsMaalt(0, false, na.Unix())
	s := gpsSvar(x.Gps, na)["dogn"].(GpsSnitt)
	if len(x.Gps) != 2 || s.Min != 0 || s.Maks != 30 || s.Snitt != 16.7 {
		t.Errorf("feil tall: %+v %+v", x.Gps, s)
	}
}

func TestRetning(t *testing.T) {
	// Tall fra en ekte Mini 20.12.2026: 13° feil på kompasset er rundt 4° på himmelen.
	if v := vinkel(Pek{-12.2, 71}, Pek{-25, 72}); math.Abs(v-4.2) > 0.2 {
		t.Errorf("vinkel %v", v)
	}
	x := &Innsikt{}
	d := &DishStatus{Retning: true, Asimut: 350, Hoyde: 60, OnsketAsimut: 0, OnsketHoyde: 60}
	x.Gps = []GpsTime{{T: 0, Sum: 300, N: 10}}
	x.pekMaalt(d, 1000)
	if x.Gps[0].Avvik == nil {
		t.Error("avviket ble ikke lagret i timen")
	}
	d.Asimut = 351 // slingring
	x.pekMaalt(d, 1060)
	d.Asimut = 0
	x.pekMaalt(d, 1120)
	x.pekMaalt(d, 1300)
	if len(x.Retn) != 1 {
		t.Fatal("en retning som nettopp er endret, skal ikke telle ennå")
	}
	x.pekMaalt(d, 1120+pekRolig*60)
	if len(x.Retn) != 2 || x.Retn[1].Fra != 1120 || x.Retn[1].Sw != "0° fra ideelt" {
		t.Errorf("justeringen ble ikke merket: %+v", x.Retn)
	}
}

// maaltHver lager ett minutt med måling for hvert minutt i så mange dager, i timene som er med.
func maaltHver(start time.Time, dager int, med func(h int) bool) (mm []Minutt) {
	for i := range dager * 1440 {
		if t := start.Add(time.Duration(i) * time.Minute); med(t.Hour()) {
			mm = append(mm, Minutt{T: t.Unix(), A: 30, N: 12})
		}
	}
	return mm
}

func harMonster(s MonsterSvar, tekst string) bool {
	for _, m := range s.Liste {
		if strings.Contains(m.Tittel, tekst) {
			return true
		}
	}
	return false
}

func TestMonstre(t *testing.T) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	alltid := func(int) bool { return true }
	mm := maaltHver(start, 28, alltid)
	var fast, spredt []Brudd
	for i := range 8 {
		fast = append(fast, Brudd{S: start.AddDate(0, 0, i*3).Add(18*time.Hour + time.Duration(i*10)*time.Minute).Unix(), D: 60})
		spredt = append(spredt, Brudd{S: start.AddDate(0, 0, i*3).Add(time.Duration(i*3) * time.Hour).Unix(), D: 60})
	}
	if s := finnMonstre(mm, fast, nil, nil, time.UTC); !harMonster(s, "Bruddene kommer oftest mellom kl. 1") || s.Brudd != 8 || s.Dager != 28 {
		t.Errorf("fant ikke det faste tidspunktet: %+v", s)
	}
	if s := finnMonstre(mm, spredt, nil, nil, time.UTC); len(s.Liste) != 0 {
		t.Errorf("spredte brudd er ikke et mønster: %+v", s.Liste)
	}
	// Maskinen er bare på om kvelden: da er det ikke rart at bruddene kommer da.
	if s := finnMonstre(maaltHver(start, 28, func(h int) bool { return h >= 18 && h < 21 }), fast, nil, nil, time.UTC); harMonster(s, "mellom kl.") {
		t.Errorf("mønsteret er bare når maskinen er på: %+v", s.Liste)
	}
	// Ti brudd på samme kveld er én hendelse.
	var tett []Brudd
	for i := range 10 {
		tett = append(tett, Brudd{S: start.Add(18*time.Hour + time.Duration(i)*5*time.Minute).Unix(), D: 30})
	}
	if s := finnMonstre(mm, tett, nil, nil, time.UTC); s.Brudd != 1 || len(s.Liste) != 0 {
		t.Errorf("tette brudd skal telles som ett: %+v", s)
	}
}

func TestMonstreVaerOgKveld(t *testing.T) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	mm := maaltHver(start, 20, func(int) bool { return true })
	for i := range mm {
		if time.Unix(mm[i].T, 0).UTC().Hour() >= 19 {
			mm[i].A = 42
		}
	}
	var vaer []Vaer
	var bb []Brudd
	for h := range 20 * 24 {
		temp, nedbor, vind := -2.0, 0.0, 3.0
		if h%40 < 4 { // ti prosent av tiden, spredt over døgnet
			nedbor = 1
			bb = append(bb, Brudd{S: start.Add(time.Duration(h) * time.Hour).Unix(), D: 20, K: "hindring"})
		}
		vaer = append(vaer, Vaer{T: start.Add(time.Duration(h) * time.Hour).Unix(), Temp: &temp, Nedbor: &nedbor, Vind: &vind})
	}
	var ff []Fart
	for d := range 8 {
		dag := start.AddDate(0, 0, d)
		ff = append(ff, Fart{T: dag.Add(4 * time.Hour).Unix(), Ned: 200}, Fart{T: dag.Add(20 * time.Hour).Unix(), Ned: 100})
	}
	s := finnMonstre(mm, bb, ff, vaer, time.UTC)
	for _, vent := range []string{"når det snør", "høyere om kvelden", "50 % lavere om kvelden", "noe står i veien"} {
		if !harMonster(s, vent) {
			t.Errorf("mangler «%s»: %+v", vent, s.Liste)
		}
	}
}

// GPS-antall, avvik og snøsmelting sendes bare når brukeren har sagt ja, og aldri sammen med retningen.
func TestAntenneTall(t *testing.T) {
	var mm []Minutt
	for i := int64(0); i < 60; i++ {
		mm = append(mm, Minutt{T: 7200 + i*60, N: 12, A: 30, DN: true, VS: i < 15})
	}
	tt := timer(mm)
	if len(tt) != 1 {
		t.Fatalf("fikk %d timer", len(tt))
	}
	b, _ := json.Marshal(tt[0])
	for _, f := range []string{`"g":`, `"gv":`, `"vm":`, "varme"} {
		if strings.Contains(string(b), f) {
			t.Errorf("%s følger med uten at brukeren har sagt ja: %s", f, b)
		}
	}
	avvik := 4.26
	x := &Innsikt{Gps: []GpsTime{{T: 3600, Sum: 90, N: 9}, {T: 7200, Sum: 630, N: 20, Avvik: &avvik}}}
	x.antenneTall(&tt[0])
	if u := tt[0]; u.G == nil || *u.G != 31.5 || u.GV == nil || *u.GV != 4.3 || u.VM == nil || *u.VM != 25 {
		b, _ := json.Marshal(u)
		t.Errorf("feil tall: %s", b)
	}
	kort := Time{T: 3600}
	if x.antenneTall(&kort); kort.G != nil || kort.GV != nil {
		t.Error("ni minutter er for lite til å sende")
	}
}
