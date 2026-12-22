package main

import (
	"strings"
	"testing"
)

func TestByggSaker(t *testing.T) {
	const na = 1797700000
	brudd := func(tid int64) []Hendelse {
		return []Hendelse{
			{T: tid, Gruppe: "brudd", Tittel: "Linja falt ut", Tekst: "Ingen svar fra nettet siden kl. 12:00:00. Ser ut til å være " + varselAarsak["hindring"] + ".", Alvor: true},
			{T: tid + 60, Gruppe: "brudd", Tittel: "Linja er tilbake"},
		}
	}
	var l []Hendelse
	l = append(l, brudd(na-3*86400)...)
	l = append(l, brudd(na-3*86400+600)...) // ti minutter senere: samme sak
	l = append(l, brudd(na-2*86400)...)
	l = append(l, Hendelse{T: na - 100, Gruppe: "nett", Tittel: "Maskinen mistet nettet", Alvor: true})

	s := byggSaker(l, nil, na)
	if len(s) != 3 {
		t.Fatalf("ventet 3 saker, fikk %d: %+v", len(s), s)
	}
	if s[0].Slag != "nett" || s[0].Status != "aapen" {
		t.Errorf("nyeste sak skal være åpen nettsak: %+v", s[0])
	}
	if s[2].Antall != 2 || s[2].Status != "lost" || s[2].Aarsak != varselAarsak["hindring"] || !strings.Contains(s[2].Tiltak, "Himmelen sett fra antennen") || !s[2].GaarIgjen {
		t.Errorf("eldste sak: %+v", s[2])
	}
}

// Årsaken er ofte ikke kjent når bruddet oppdages. Da kommer den med «Linja er tilbake», og saken skal få den.
// Et brudd som ikke ble målt ferdig (maskinen sov), skal også lukke saken.
func TestSakAarsakFraTilbake(t *testing.T) {
	const na = 1797700000
	for gruppe, vil := range map[string]string{"hindring": "Himmelen sett fra antennen", "lokal": "ruteren", "antenne": "kabelen til antennen"} {
		s := byggSaker([]Hendelse{
			{T: na - 500, Gruppe: "brudd", Tittel: "Linja falt ut", Tekst: "Ingen svar fra nettet siden kl. 12:00:00.", Alvor: true},
			{T: na - 400, Gruppe: "brudd", Tittel: "Linja er tilbake", Tekst: "Borte i 1 min 40 sek. Årsak: " + varselAarsak[gruppe] + "."},
		}, nil, na)
		if len(s) != 1 || s[0].Aarsak != varselAarsak[gruppe] || !strings.Contains(s[0].Tiltak, vil) || s[0].Status != "folges" {
			t.Errorf("%s: %+v", gruppe, s)
		}
	}
	s := byggSaker([]Hendelse{
		{T: na - 90000, Gruppe: "brudd", Tittel: "Linja falt ut", Alvor: true},
		{T: na - 60000, Gruppe: "brudd", Tittel: bruddUferdig},
	}, nil, na)
	if len(s) != 1 || s[0].Til != na-60000 || s[0].Status == "aapen" {
		t.Errorf("et brudd som ikke ble målt ferdig, skal ikke stå åpent: %+v", s)
	}
}
