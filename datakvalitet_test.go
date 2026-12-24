package main

import (
	"testing"
	"time"
)

func TestSperretMaalGirFortsattPing(t *testing.T) {
	var buf []pingSvar
	t0 := time.Unix(1_800_000_000, 0)
	for i := 0; i < 24; i++ {
		s := pingSvar{maal: i % 2, tid: t0.Add(time.Duration(i) * 2 * time.Second)}
		if s.maal == 1 {
			s.ms = 31
		}
		buf = append(buf, s)
	}
	m, _ := sammendrag(buf, 0, nil)
	if m.A != 31 || m.B != 31 || m.LA != 100 || m.L != 0 {
		t.Errorf("A %v B %v LA %v L %v", m.A, m.B, m.LA, m.L)
	}
}

func TestEldreDagerKommerFraFilene(t *testing.T) {
	glemHistorikk()
	l := nyttLager(t.TempDir())
	na := time.Date(2026, 12, 24, 12, 0, 0, 0, time.Local)
	gammel := na.AddDate(0, 0, -60)
	for i := int64(0); i < 3; i++ {
		leggTilLinje(l.dagFil(gammel), Minutt{T: gammel.Unix() + i*60, N: 24, O: 5, L: 1})
	}
	l.dagerBak(na, 90) // starter lesingen
	for i := 0; i < 200; i++ {
		if d := l.dagerBak(na, 90); len(d) == 1 {
			if d[0].D != gammel.Format("2006-01-02") || d[0].Min != 3 || d[0].Brudd != 15 {
				t.Errorf("%+v", d[0])
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("dagen kom aldri")
}

func TestStromprisNullOgUnder(t *testing.T) {
	na := time.Date(2026, 12, 24, 14, 0, 0, 0, time.Local)
	tt := make([]float64, 24)
	tt[14] = -0.2
	s := &Strom{sone: "NO1", sist: na.Unix() - 1200, Pris: stromPris{Dato: "2026-12-24", Omr: map[string][]float64{"NO1": tt}}}
	s.leggTil(na.Unix(), 60, false)
	d := s.Dager[0]
	if d.WhP != 20 || d.Spot > -0.0039 || d.Spot < -0.0041 {
		t.Errorf("%+v", d)
	}
	s.Dager[0].D = time.Now().Format("2006-01-02")
	s.settSone("NO1")
	if s.Dager[0].WhP == 0 {
		t.Error("samme område skal ikke nullstille")
	}
	s.settSone("NO4")
	if s.Dager[0].WhP != 0 || s.Dager[0].Wh != 20 {
		t.Errorf("etter bytte: %+v", s.Dager[0])
	}
	if _, ok := prisNaa(tt[:10], na); ok {
		t.Error("timen finnes ikke")
	}
}

func TestFeiledeTesterTellerMotTaket(t *testing.T) {
	var x feiledeTester
	x.legg(100, 300)
	x.legg(100, 200)
	if x.mbI(100) != 500 || x.mbI(200) != 0 {
		t.Error("feil sum")
	}
	x.legg(200, 50)
	if x.mbI(200) != 50 {
		t.Error("ny måned skal begynne på nytt")
	}
}

func TestAntennensBruddUnderDvale(t *testing.T) {
	l := nyttLager(t.TempDir())
	l.min = []Minutt{{T: 6000}, {T: 6060}, {T: 60000}}
	for s, vil := range map[int64]bool{6030: true, 6100: true, 30000: false, 60010: true} {
		if l.maalteVed(s) != vil {
			t.Errorf("%d: ventet %v", s, vil)
		}
	}
}

func TestCsvTekst(t *testing.T) {
	for inn, vil := range map[string]string{"a;b\nc": "a,b c", "=1+1": "'=1+1", "Kort brudd": "Kort brudd", "": ""} {
		if f := csvTekst(inn); f != vil {
			t.Errorf("%q ble %q", inn, f)
		}
	}
}
