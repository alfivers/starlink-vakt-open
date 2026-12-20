package main

import (
	"strings"
	"testing"
)

func TestMerknader(t *testing.T) {
	l := nyttLager(t.TempDir())
	l.leggTilBrudd(Brudd{S: 1000, D: 30, K: "ute"})
	l.leggTilBrudd(Brudd{S: 2000, D: 10, K: "lokal"})
	l.leggTilBrudd(Brudd{S: 3000, D: 10, K: "ute"})

	l.merkFraAntennen([]DishBrudd{{S: 1002, D: 5, KD: "NO_PINGS"}, {S: 1008, D: 20, KD: "OBSTRUCTED"}, {S: 2001, D: 5, KD: "NO_SATS"}})
	bb := l.alleBrudd(0)
	if bb[0].K != "hindring" || bb[0].KD != "OBSTRUCTED" || !bb[0].Logg {
		t.Fatalf("antennens logg skal gi årsaken: %+v", bb[0])
	}
	if bb[1].K != "lokal" || bb[1].KD != "" {
		t.Fatalf("feil i hjemmenettet skal stå: %+v", bb[1])
	}
	if bb[2].K != "ute" || bb[2].Logg {
		t.Fatalf("uten overlapp skal ingenting endres: %+v", bb[2])
	}

	if !l.settEgen(3000, "trakk", " dro ut\nstøpselet "+strings.Repeat("æ", 300)) {
		t.Fatal("merknaden ble ikke lagret")
	}
	if l.settEgen(9999, "trakk", "") || l.settEgen(3000, "tull", "") {
		t.Fatal("ukjent brudd eller valg skal avvises")
	}

	igjen := nyttLager(l.dir).alleBrudd(0)
	if igjen[0].KD != "OBSTRUCTED" || igjen[2].Egen != "trakk" || !strings.HasPrefix(igjen[2].Merk, "dro ut støpselet") || len([]rune(igjen[2].Merk)) != merknadMaks {
		t.Fatalf("merknadene skal overleve omstart: %+v", igjen)
	}

	l.slettAlt()
	l.leggTilBrudd(Brudd{S: 3000, D: 10})
	if b := nyttLager(l.dir).alleBrudd(0); len(b) != 1 || b[0].Egen != "" {
		t.Fatalf("sletting skal ta merknadene: %+v", b)
	}
}
