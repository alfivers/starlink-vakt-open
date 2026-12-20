package main

import "testing"

func TestByggSaker(t *testing.T) {
	const na = 1797700000
	brudd := func(tid int64) []Hendelse {
		return []Hendelse{
			{T: tid, Gruppe: "brudd", Tittel: "Linja falt ut", Tekst: "Ingen svar fra nettet siden kl. 12:00:00. Ser ut til å være hindring foran antennen.", Alvor: true},
			{T: tid + 60, Gruppe: "brudd", Tittel: "Linja er tilbake"},
		}
	}
	var l []Hendelse
	l = append(l, brudd(na-3*86400)...)
	l = append(l, brudd(na-3*86400+600)...) // ti minutter senere: samme sak
	l = append(l, brudd(na-2*86400)...)
	l = append(l, Hendelse{T: na - 100, Gruppe: "nett", Tittel: "Maskinen mistet nettet", Alvor: true})

	s := byggSaker(l, na)
	if len(s) != 3 {
		t.Fatalf("ventet 3 saker, fikk %d: %+v", len(s), s)
	}
	if s[0].Slag != "nett" || s[0].Status != "aapen" {
		t.Errorf("nyeste sak skal være åpen nettsak: %+v", s[0])
	}
	if s[2].Antall != 2 || s[2].Status != "lost" || s[2].Aarsak != "hindring foran antennen" || !s[2].GaarIgjen {
		t.Errorf("eldste sak: %+v", s[2])
	}
}
