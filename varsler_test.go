package main

import (
	"net"
	"strings"
	"testing"
)

func TestKvalitetsVarsel(t *testing.T) {
	for _, c := range []struct {
		tap, ping, jit, nPing, nJit float64
		vil                         string
	}{
		{0.5, 35, 6, 30, 5, ""},      // helt normalt
		{2.5, 35, 6, 30, 5, ""},      // litt pakketap er vanlig
		{3.5, 35, 6, 30, 5, "tap"},   // pakketap går foran alt annet
		{4.0, 200, 80, 30, 5, "tap"}, // bare ett varsel om gangen
		{0.2, 99, 6, 30, 5, ""},      // ping må over 100 ms uansett
		{0.2, 101, 6, 30, 5, "ping"},
		{0.2, 240, 6, 100, 5, ""}, // treg linje: to og en halv gang så høyt kreves
		{0.2, 251, 6, 100, 5, "ping"},
		{0.2, 35, 45, 30, 11, ""}, // jitter må over 50 ms uansett
		{0.2, 35, 51, 30, 11, "jitter"},
		{0.2, 35, 55, 30, 20, ""}, // urolig linje til vanlig: tre ganger normalen kreves
		{0.2, 140, 45, 0, 0, ""},  // vet ikke hva som er normalt ennå: faste grenser
		{0.2, 150, 45, 0, 0, "ping"},
		{0.2, 40, 60, 0, 0, "jitter"},
	} {
		v := kvalitetsVarsel(c.tap, c.ping, c.jit, c.nPing, c.nJit)
		fikk := ""
		if v != nil {
			fikk = v.Type
		}
		if fikk != c.vil {
			t.Errorf("tap %v ping %v jitter %v (normalt %v/%v): fikk %q, ventet %q", c.tap, c.ping, c.jit, c.nPing, c.nJit, fikk, c.vil)
		}
	}
}

func TestTiMinutterOgNormalt(t *testing.T) {
	na := int64(1_800_000_030)
	m0 := na - na%60
	var mm []Minutt
	for i := int64(1); i <= 10; i++ {
		mm = append(mm, Minutt{T: m0 - 60*i, A: 40, J: 8, L: float32(i%2) * 6, N: 24})
	}
	mm = append(mm, Minutt{T: m0, A: 500, L: 90, N: 3}) // minuttet som pågår, telles ikke
	tap, ping, jit, ok := tiMinutter(mm, na)
	if !ok || tap != 3 || ping != 40 || jit != 8 {
		t.Errorf("ok %v tap %v ping %v jitter %v", ok, tap, ping, jit)
	}
	mm[2].O = 12 // korte brudd varsles ikke for seg, så de må telle med her
	if _, _, _, ok := tiMinutter(mm, na); !ok {
		t.Error("ti minutter med et kort brudd ble ikke vurdert")
	}
	mm[2].O = 45 // et brudd som er langt nok til at det varsles for seg
	if _, _, _, ok := tiMinutter(mm, na); ok {
		t.Error("ti minutter med brudd ble vurdert")
	}
	if _, _, _, ok := tiMinutter(mm[:2], na); ok {
		t.Error("to minutter er for lite å dømme på")
	}
	var uke []Minutt
	for i := 0; i < 400; i++ {
		uke = append(uke, Minutt{T: int64(i * 60), A: float32(30 + i%3), J: 5, N: 24})
	}
	if p, j := normalt(uke); p != 31 || j != 5 {
		t.Errorf("normalt %v / %v", p, j)
	}
	if p, _ := normalt(uke[:100]); p != 0 {
		t.Error("under seks timer skal ikke gi noe normaltall")
	}
}

func TestVarselGrenser(t *testing.T) {
	v := &Varsler{ko: make(chan Varsel, 64), sist: map[string]int64{}}
	na := int64(1_800_000_000)
	if !v.leggTil(Varsel{Type: "tap"}, true, na) {
		t.Fatal("første varsel ble ikke vist")
	}
	if v.leggTil(Varsel{Type: "ping"}, true, na+600) {
		t.Error("ping kom rett etter pakketap: samme gruppe skal ha ro i en time")
	}
	for i, vil := range []bool{true, true, true, false} { // høyst fire om kvalitet i døgnet
		if v.leggTil(Varsel{Type: "jitter"}, true, na+int64(i+1)*3601) != vil {
			t.Errorf("kvalitetsvarsel nr. %d i døgnet", i+2)
		}
	}
	if !v.leggTil(Varsel{Type: "brudd"}, true, na+10) || v.leggTil(Varsel{Type: "brudd"}, true, na+100) {
		t.Error("brudd: ett varsel, og så ro i et kvarter")
	}
	if !v.leggTil(Varsel{Type: "ant_oppd"}, true, na) || v.leggTil(Varsel{Type: "ant_oppd"}, true, na+80000) || !v.leggTil(Varsel{Type: "ant_oppd"}, true, na+90000) {
		t.Error("antennen: høyst én gang i døgnet")
	}
	// Slått av av brukeren, eller dempet: loggføres, men vises ikke.
	if v.leggTil(Varsel{Type: "kabel"}, false, na) {
		t.Error("varsel ble vist selv om det er slått av")
	}
	if n := len(v.logg); n == 0 || v.logg[n-1].Type != "kabel" && v.logg[0].Type == "" {
		t.Error("varselet ble ikke loggført")
	}
	// Høyst ti i timen, også om brudd.
	u := &Varsler{ko: make(chan Varsel, 64), sist: map[string]int64{}}
	vist := 0
	for i := int64(0); i < 30; i++ {
		if u.leggTil(Varsel{Type: "tilbake"}, true, na+i*60) {
			vist++
		}
	}
	if vist != varselMaksTime+varselEkstra {
		t.Errorf("%d varsler på en halvtime, ventet %d", vist, varselMaksTime+varselEkstra)
	}
	if !u.leggTil(Varsel{Type: "tilbake"}, true, na+3700) {
		t.Error("etter en time skal det slippe til igjen")
	}
	u.stilleTil = na + 9000
	if u.leggTil(Varsel{Type: "tilbake"}, true, na+8000) {
		t.Error("varsel ble vist under «ikke forstyrr»")
	}
}

func TestNattTekst(t *testing.T) {
	var natt []Minutt
	for i := 0; i < 480; i++ {
		natt = append(natt, Minutt{T: int64(i * 60), A: 30, N: 24})
	}
	if nattTekst(natt, 0) != "" {
		t.Error("en rolig natt skal ikke gi noe varsel")
	}
	natt[100].O, natt[101].O = 60, 30
	if tekst := nattTekst(natt, 1); tekst != "1 brudd, til sammen 1 min 30 sek. Pakketap 0,0 %." {
		t.Errorf("fikk %q", tekst)
	}
	if nattTekst(natt[90:120], 1) != "" {
		t.Error("en halvtime målt er for lite til en oppsummering")
	}
}

func TestDNSTolking(t *testing.T) {
	for adr, vil := range map[string]string{"162.158.221.15": "cloudflare", "2400:cb00:71:1024::a29e:dd0f": "cloudflare", "1.1.1.2": "cloudflare",
		"172.253.1.130": "google", "8.8.8.8": "google", "9.9.9.9": "quad9", "193.75.75.75": "annen"} {
		if fikk := dnsEier(net.ParseIP(adr)); fikk != vil {
			t.Errorf("%s: fikk %q, ventet %q", adr, fikk, vil)
		}
	}
	if dnsHvem([]string{"edns0-client-subnet 1.2.3.0/24", " 162.158.221.15 "}) != "cloudflare" || dnsHvem(nil) != "" || dnsHvem([]string{"tull"}) != "" {
		t.Error("svaret fra Google ble tolket feil")
	}
	if !dnsFiltrert([]string{"0.0.0.0"}) || !dnsFiltrert([]string{"::"}) || dnsFiltrert([]string{"104.18.4.35", "2606:4700::6812:423"}) || dnsFiltrert(nil) {
		t.Error("testen av skadevarefilteret ble tolket feil")
	}
}

func TestVarselTeksterKortesPent(t *testing.T) {
	if s := kortVarsel("Kort tekst.", 255); s != "Kort tekst." {
		t.Errorf("en kort tekst skal stå urørt: %q", s)
	}
	lang := strings.Repeat("Første setning er her. ", 20)
	if s := kortVarsel(lang, 100); len([]rune(s)) > 100 || !strings.HasSuffix(s, ".") {
		t.Errorf("skal kuttes ved slutten av en setning: %q", s)
	}
	if s := kortVarsel(strings.Repeat("ord ", 100), 50); len([]rune(s)) > 50 || !strings.HasSuffix(s, "…") {
		t.Errorf("uten punktum kuttes det ved et ord: %q", s)
	}
	if varselVarighet(120) != "2 min" || varselVarighet(125) != "2 min 5 sek" || varselVarighet(3600) != "1 t" || varselVarighet(3720) != "1 t 2 min" {
		t.Error("varigheten skal ikke vise «0 sek» eller «0 min»")
	}
	if snoRaad("") != "" || snoRaad("paa") != "" || !strings.Contains(snoRaad("auto"), "Automatisk") || !strings.Contains(snoRaad("av"), "slått av") {
		t.Error("rådet om snøsmelting skal bygge på det antennen sier")
	}
	if g, ro := varselRo("ant_strup"); g != "ant_strup" || ro != 7*24*3600 {
		t.Error("fartsgrensen varsles høyst én gang i uka")
	}
	if v := tilbakeVarsel([]Brudd{{S: 1, D: 35}}); v == nil {
		t.Error("et brudd det ble varslet om, skal få «Du er på nett igjen»")
	}
}
