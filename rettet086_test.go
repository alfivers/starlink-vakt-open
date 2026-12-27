package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func samleSkift(s *overvaker, d *DishStatus, ganger int) (slag []string) {
	for range ganger {
		var t tilstand
		dishTilstand(&t, d)
		s.antenneSkift(t, func(sl, tittel, tekst string, alvor bool) { slag = append(slag, sl) })
	}
	return slag
}

func TestAntenneSkift(t *testing.T) {
	s := &overvaker{}
	vanlig := DishStatus{Kabel: 1000, GpsOk: true, Smelting: "auto"}
	if h := samleSkift(s, &vanlig, 100); len(h) != 0 {
		t.Fatalf("første lesing skal ikke gi hendelser: %v", h)
	}
	endret := DishStatus{Kabel: 100, GpsOk: true, Smelting: "av", Stromspar: true, SignalLavt: true, Oppd: "venter på omstart", StrupNed: "begrenset av abonnementet", Sperre: "NO_ACTIVE_ACCOUNT"}
	h := strings.Join(samleSkift(s, &endret, 10), " ")
	for _, vil := range []string{"kabel_ned", "smelting", "stromspar", "signal", "oppd_klar", "strup", "sperre"} {
		if strings.Count(" "+h+" ", " "+vil+" ") != 1 {
			t.Errorf("ventet nøyaktig én %q, fikk %q", vil, h)
		}
	}
	h = strings.Join(samleSkift(s, &vanlig, 10), " ")
	for _, vil := range []string{"kabel_opp", "signal_ok", "strup_ok", "sperre_ok"} {
		if !strings.Contains(h, vil) {
			t.Errorf("ventet %q, fikk %q", vil, h)
		}
	}
	utenGps := vanlig
	utenGps.GpsOk = false
	if h := samleSkift(s, &utenGps, 30); len(h) != 0 {
		t.Errorf("kort tid uten GPS skal ikke meldes: %v", h)
	}
}

func TestAntVarsler(t *testing.T) {
	ant := func(slag string) Hendelse {
		return Hendelse{T: 1797900000, Gruppe: "antenne", Slag: slag, Tittel: "T-" + slag}
	}
	if v := antVarsler([]Hendelse{ant("grunn"), ant("oppd"), ant("is_power_save_idle"), {T: 1, Gruppe: "brudd", Slag: "omstart"}}, false); len(v) != 0 {
		t.Errorf("disse skal bare i loggen: %+v", v)
	}
	if v := antVarsler([]Hendelse{ant("kontakt")}, true); len(v) != 0 {
		t.Errorf("under brudd meldes ikke tapt kontakt i tillegg: %+v", v)
	}
	v := antVarsler([]Hendelse{ant("omstart")}, false)
	if len(v) != 1 || v[0].Type != "ant_h_omstart" || v[0].Kort != "hendelse-1797900000" || v[0].Tekst == "" {
		t.Errorf("ett varsel med lenke til hendelsen: %+v", v)
	}
	v = antVarsler([]Hendelse{ant("sw"), ant("omstart"), ant("kabel_ned"), ant("slow_ethernet_speeds")}, false)
	if len(v) != 2 {
		t.Fatalf("to samtidige slås sammen, og kabelen meldes én gang: %+v", v)
	}
	if v[0].Type != "kabel" || v[1].Tittel != "2 hendelser fra antennen" {
		t.Errorf("%+v", v)
	}
}

// Den offentlige adressen skal aldri i loggen: personvernteksten lover det.
func TestIngenAdresseIHendelsene(t *testing.T) {
	for _, x := range dishTall(&DishStatus{PopPing: 27, Kabel: 1000, Sw: "2026.11.23", Oppe: 90061}, &DishHist{Watt: 40}) {
		if strings.Contains(strings.ToLower(x[0]), "ip") && !strings.Contains(x[0], "ping") {
			t.Errorf("%v", x)
		}
	}
	if !strings.Contains(hendelseRaad["ny_ip"], "skrives ikke i loggen") {
		t.Error("forklaringen for ny IP skal si at adressen ikke lagres")
	}
}

func TestSelvsjekk(t *testing.T) {
	status := bytes.Join([][]byte{
		pbBlokk(1, pbBlokk(1, []byte("ut-hemmelig-serienummer")), pbBlokk(2, []byte("rev4")), pbBlokk(4, []byte("NO")), pbTall(8, 214)),
		pbBlokk(1019, pbTall(2, 1), pbTall(4, 1), pbTall(6, 1)), // aap mangler: ikke klar
		pbBlokk(1028, pbTall(5, 71), pbTall(6, 34), pbTall(7, 58), pbTall(9, 21), pbTall(10, 96)),
	}, nil)
	s, ok := tolkDishSvar(append(pbTall(3, 45), pbBlokk(2004, status)...))
	if !ok || s.Api != 45 || s.Land != "NO" || s.Starter != 214 {
		t.Fatalf("%v %+v", ok, s)
	}
	if s.Klar == nil || *s.Klar != (DishKlar{Rf: true, Scp: true, Xphy: true}) {
		t.Errorf("klar %+v", s.Klar)
	}
	if s.Start == nil || *s.Start != (DishStart{Rf: 21, Gps: 34, Nett: 58, Svar: 71, Stabil: 96}) {
		t.Errorf("start %+v", s.Start)
	}
	if b, _ := json.Marshal(s); strings.Contains(string(b), "serienummer") {
		t.Error("serienummeret skal ikke leses")
	}
	if g, ok := tolkDishSvar(pbBlokk(2004, pbTall(1016, 1000))); !ok || g.Klar != nil || g.Start != nil {
		t.Errorf("gammel antenne uten feltene skal gi tomt, ikke «ikke klar»: %+v", g)
	}
}

// Det som er vanlig på Starlink, skal ikke få gult eller rødt.
func TestVanligStarlinkErBra(t *testing.T) {
	v := undersokTall{Starlink: true, Minutter: 1400, Ping: 44, Jitter: 24, Tap: 0.4, RuterMin: 60, RuterMs: 6, Plan: "100", FartNed: 98, FartOpp: 25, FartN: 9, DnsMs: 45}
	d := undersokDommen(v)
	if len(d.Greit)+len(d.IkkeBra) != 0 {
		t.Errorf("vanlige tall skal være bra: greit %v, ikke bra %v", d.Greit, d.IkkeBra)
	}
	v.Jitter, v.FartNed = 60, 60
	if d = undersokDommen(v); len(d.IkkeBra) != 1 || len(d.Greit) != 1 {
		t.Errorf("greit %v, ikke bra %v", d.Greit, d.IkkeBra)
	}
}

func TestGrenseneLesesFraSkjermbildet(t *testing.T) {
	if g := grenserFor(""); g.Ping != (grensePar{60, 100}) || g.Jitter != (grensePar{30, 50}) {
		t.Errorf("Starlink: %+v", g)
	}
	if g := grenserFor("annet"); g.Ping[0] >= grenserFor("sl").Ping[0] {
		t.Error("«annet nett» skal ha strengere grenser enn Starlink")
	}
	if grenseTall.Nok != 5 || grenseTall.Klar.Samtale.Opp != (grensePar{3, 1.5}) || grenseTall.Klar.Film.Ned[0] != 25 {
		t.Errorf("resten av tallene: %+v", grenseTall)
	}
}
