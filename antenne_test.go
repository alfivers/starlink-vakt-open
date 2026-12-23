package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func pbTall(nr int, v uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, uint64(nr)<<3), v)
}
func pbBlokk(nr int, d ...[]byte) []byte {
	inn := bytes.Join(d, nil)
	return append(binary.AppendUvarint(binary.AppendUvarint(nil, uint64(nr)<<3|2), uint64(len(inn))), inn...)
}
func pbDes(nr int, f float32) []byte {
	return binary.LittleEndian.AppendUint32(binary.AppendUvarint(nil, uint64(nr)<<3|5), math.Float32bits(f))
}
func pbPakket(nr int, f ...float32) []byte {
	var d []byte
	for _, x := range f {
		d = binary.LittleEndian.AppendUint32(d, math.Float32bits(x))
	}
	return pbBlokk(nr, d)
}

// Programmet skal bare kunne stille tre spørsmål til antennen, og alle tre skal være rene lesespørsmål
// uten innhold: get_status (1004), get_history (1007) og dish_get_obstruction_map (2008).
func TestSporsmalTilAntennenErBareLesing(t *testing.T) {
	for nr, s := range map[int][]byte{1004: dishSporsmal, 1007: dishSporHist, 2008: dishSporKart} {
		vil := append([]byte{0, 0, 0, 0, 3}, pbBlokk(nr)...)
		if !bytes.Equal(s, vil) {
			t.Errorf("spørsmål %d er % x, ventet % x", nr, s, vil)
		}
	}
}

func TestTolkNyeStatusfelt(t *testing.T) {
	status := bytes.Join([][]byte{
		pbBlokk(1, pbBlokk(1, []byte("ut-hemmelig-serienummer")), pbBlokk(2, []byte("rev4")), pbBlokk(1001, pbTall(2, 4))),
		pbBlokk(1004, pbDes(1, 0.004), pbDes(4, 90000), pbDes(6, 4.2), pbDes(7, 1260), pbTall(8, 1)),
		pbTall(1016, 100), pbTall(1018, 1), pbDes(1057, 0.82), pbTall(1044, 5),
		pbBlokk(1026, pbTall(1, 6), pbDes(2, 0.5)),
		pbBlokk(1027, pbDes(3, 26), pbDes(4, -12.4), pbDes(5, 64), pbDes(8, 40), pbDes(9, 62)),
		pbBlokk(1015, pbTall(1, 1), pbTall(2, 14)),
		pbBlokk(2000, pbTall(1, 2), pbTall(6, 1)),
		pbBlokk(1059, pbBlokk(2, pbTall(1, 55), pbTall(4, 1), pbTall(7, 120))),
		pbTall(1016+5000, 7), // ukjent felt skal ikke velte noe
	}, nil)
	s, ok := tolkDishSvar(pbBlokk(2004, status))
	if !ok {
		t.Fatal("status ble ikke godtatt")
	}
	if s.Hw != "rev4" || s.Oppstart != "programvareoppdatering" {
		t.Errorf("maskinvare %q, oppstart %q", s.Hw, s.Oppstart)
	}
	if s.Signal != 82 || !s.SignalOk || s.SignalLavt || s.Kabel != 100 {
		t.Errorf("signal %v ok %v lavt %v kabel %d", s.Signal, s.SignalOk, s.SignalLavt, s.Kabel)
	}
	if s.StrupNed == "" || s.StrupOpp != "" || s.Oppd != "venter på omstart" || s.OppdPst != 50 {
		t.Errorf("strup %q/%q oppd %q %v", s.StrupNed, s.StrupOpp, s.Oppd, s.OppdPst)
	}
	if s.HindrSek != 4.2 || s.HindrMellom != 1260 || s.HindrMaalt != 90000 || s.Hindring != 0.4 {
		t.Errorf("hindring %v %v %v %v", s.HindrSek, s.HindrMellom, s.HindrMaalt, s.Hindring)
	}
	if !s.Retning || s.Asimut != -12.4 || s.Hoyde != 64 || s.OnsketAsimut != 40 || s.OnsketHoyde != 62 || s.Helning != 26 {
		t.Errorf("retning %+v", s)
	}
	if !s.GpsOk || s.GpsSat != 14 || s.Smelting != "av" || !s.Stromspar {
		t.Errorf("gps %v %d smelting %q strømspar %v", s.GpsOk, s.GpsSat, s.Smelting, s.Stromspar)
	}
	if s.Batteri == nil || s.Batteri.Pst != 55 || s.Batteri.Lader || s.Batteri.Min != 120 {
		t.Errorf("batteri %+v", s.Batteri)
	}
	// En gammel antenne uten de nye feltene skal gi tomme verdier, ikke oppdiktede.
	g, ok := tolkDishSvar(pbBlokk(2004, pbBlokk(1, pbBlokk(2, []byte("rev2")))))
	if !ok || g.Signal != 0 || g.Kabel != 0 || g.Smelting != "" || g.Retning || g.Batteri != nil || g.Oppstart != "" {
		t.Errorf("gammel antenne ga %+v", g)
	}
}

func TestTolkHistorikk(t *testing.T) {
	na := int64(1_800_000_000)
	gps := func(unix int64) uint64 { return uint64(unix-gpsTilUnix+18) * 1e9 }
	hist := bytes.Join([][]byte{
		pbTall(1, 5000),
		pbPakket(1012, 60, 0, 80, 70), // 0 er en tom plass i antennens buffer
		pbBlokk(1009, pbTall(1, 6), pbTall(2, gps(na-600)), pbTall(3, 12_500_000_000)),
		pbBlokk(1009, pbTall(1, 8), pbTall(2, gps(na-300)), pbTall(3, 400_000_000)),
		pbBlokk(1009, pbTall(1, 8), pbTall(2, gps(na-90*86400)), pbTall(3, 9_000_000_000)), // for gammelt: forkastes
	}, nil)
	watt, maks, brudd, ok := tolkDishHist(pbBlokk(2006, hist), na)
	if !ok || watt != 70 || maks != 80 {
		t.Fatalf("ok %v watt %v maks %v", ok, watt, maks)
	}
	if len(brudd) != 2 || brudd[0].S != na-600 || brudd[0].D != 12.5 || brudd[0].KD != "OBSTRUCTED" || brudd[1].D != 0.4 {
		t.Fatalf("brudd %+v", brudd)
	}
	if _, _, _, ok := tolkDishHist(pbBlokk(2004, hist), na); ok {
		t.Error("et statussvar ble godtatt som historikk")
	}
	if dishTid(int64(na-50)*1e9, na) != na-50 { // vanlig klokkeslett godtas også
		t.Error("vanlig tidsstempel ble ikke godtatt")
	}
}

func TestSammenlignBrudd(t *testing.T) {
	fra := int64(1000)
	ant := []DishBrudd{{S: 500, D: 20}, {S: 2000, D: 10}, {S: 3000, D: 0.4}, {S: 4000, D: 8}}
	egne := []Brudd{{S: 900, D: 5}, {S: 2003, D: 6}, {S: 5000, D: 30}}
	s := sammenlignBrudd(egne, ant, fra)
	if s.Antenne != 2 || s.Egne != 2 || s.Felles != 1 || s.BareAnt != 1 || s.BareEgne != 1 || s.Korte != 1 {
		t.Errorf("%+v", s)
	}
}

func TestTolkHimmel(t *testing.T) {
	f := make([]float32, 64)
	for i := range f {
		f[i] = -1
	}
	f[0], f[1], f[2] = 1, 0, 0.25
	h := tolkHimmel(pbBlokk(2008, pbTall(1, 8), pbTall(2, 8), pbPakket(3, f...)))
	if h == nil || h.R != 8 || h.C != 8 || h.D[0] != 101 || h.D[1] != 1 || h.D[2] != 26 || h.D[3] != 0 {
		t.Fatalf("%+v", h)
	}
	if tolkHimmel(pbBlokk(2008, pbTall(1, 8), pbTall(2, 9), pbPakket(3, f...))) != nil {
		t.Error("kart med feil størrelse ble godtatt")
	}
	if tolkHimmel(pbBlokk(2008, pbTall(1, 5000), pbTall(2, 5000))) != nil {
		t.Error("urimelig stort kart ble godtatt")
	}
}

// Himmelretningene tegnes bare når antennen sier at kartet står etter jorda (ramme 1), ikke etter antennen (2).
func TestHimmelNordBareMedJordramme(t *testing.T) {
	f := make([]float32, 64)
	for _, c := range []struct {
		ramme uint64
		nord  bool
	}{{1, true}, {2, false}, {0, false}} {
		h := tolkHimmel(pbBlokk(2008, pbTall(1, 8), pbTall(2, 8), pbPakket(3, f...), pbTall(6, c.ramme)))
		if h == nil || h.Nord != c.nord {
			t.Fatalf("ramme %d: ventet nord=%v, fikk %+v", c.ramme, c.nord, h)
		}
	}
	if h := tolkHimmel(pbBlokk(2008, pbTall(1, 8), pbTall(2, 8), pbPakket(3, f...))); h == nil || h.Nord {
		t.Fatal("uten ramme skal nord ikke være satt")
	}
}
