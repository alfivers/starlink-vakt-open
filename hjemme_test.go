package main

import (
	"bytes"
	"testing"
)

func TestForbrukTellerBareNyeSekunder(t *testing.T) {
	f := &Forbruk{}
	ned, opp := []float32{8000, 8000, 8000, 8000}, []float32{800, 800, 800, 800}
	na := int64(1_800_000_000)
	f.leggTil(na, 100, ned, opp)   // første gang: hele bufferen, 4 sekunder
	f.leggTil(na+2, 102, ned, opp) // to nye
	var n, o float64
	for _, d := range f.Dager {
		n, o = n+d.Ned, o+d.Opp
	}
	if n != 6000 || o != 600 {
		t.Fatalf("ned %v opp %v", n, o)
	}
	f.leggTil(na+3, 1, ned, opp) // antennen har startet på nytt: ett sekund
	n = 0
	for _, d := range f.Dager {
		n += d.Ned
	}
	if n != 7000 {
		t.Fatalf("etter omstart %v", n)
	}
}

func TestTolkTrafikk(t *testing.T) {
	h := bytes.Join([][]byte{pbTall(1, 42), pbPakket(1003, 10, 20), pbPakket(1004, 1, 2)}, nil)
	teller, ned, opp := tolkDishTrafikk(pbBlokk(2006, h))
	if teller != 42 || len(ned) != 2 || ned[1] != 20 || opp[0] != 1 {
		t.Fatal(teller, ned, opp)
	}
}

func TestRuterSporErBareLesing(t *testing.T) {
	if vil := append([]byte{0, 0, 0, 0, 4}, pbBlokk(3002)...); !bytes.Equal(ruterSpor, vil) {
		t.Fatalf("% x, ventet % x", ruterSpor, vil)
	}
	k := tolkKlienter(pbBlokk(3002, pbBlokk(1, pbBlokk(1, []byte("tv")), pbBlokk(2, []byte("aa:bb")), pbBlokk(6, pbTall(1, 900))), pbBlokk(1, pbBlokk(5, pbTall(1, 1000)))))
	if len(k) != 2 || k[0].Navn != "Uten navn" || k[0].Opp != 1000 || k[1].Navn != "tv" || k[1].Ned != 900 {
		t.Fatalf("%+v", k)
	}
}

func TestTolkArp(t *testing.T) {
	e := tolkArp("  192.168.1.1          aa-bb-cc-dd-ee-ff     dynamic\n" +
		"  192.168.1.255        ff-ff-ff-ff-ff-ff     static\n" +
		"? (192.168.1.20) at a:b:c:d:e:f on en0\n" +
		"192.168.1.30     0x1         0x2         10:20:30:40:50:60     *        wlan0\n" +
		"  8.8.8.8              aa-bb-cc-dd-ee-01     dynamic\n")
	if len(e) != 3 || e[1].Mac != "0a:0b:0c:0d:0e:0f" || e[2].IP != "192.168.1.30" {
		t.Fatalf("%+v", e)
	}
	kjent, nye := merkEnheter(e[:1], nil, 100)
	if nye != 0 || e[0].Ny {
		t.Fatal("første gjennomgang skal ikke gi nye")
	}
	if _, nye = merkEnheter(e, kjent, 200); nye != 2 || e[0].Ny || !e[1].Ny {
		t.Fatalf("nye %d %+v", nye, e)
	}
}

func TestTolkKanaler(t *testing.T) {
	k := tolkKanaler("SSID 1 : x\n    BSSID 1 : aa\n         Signal             : 80%\n         Kanal              : 6\n    BSSID 2 : bb\n         Signal             : 20%\n         Channel            : 6\n")
	if len(k) != 1 || k[0].Antall != 2 || k[0].Sterke != 1 {
		t.Fatalf("%+v", k)
	}
	if k = tolkKanaler("1:90\n11:30\n"); len(k) != 2 || k[0].Sterke != 1 {
		t.Fatalf("%+v", k)
	}
}

func TestUpnpOgStun(t *testing.T) {
	sti, typ := finnKontroll([]byte(`<root><service><serviceType>urn:x:service:Layer3:1</serviceType><controlURL>/a</controlURL></service><service><serviceType>urn:x:service:WANCommonInterfaceConfig:1</serviceType><controlURL>/ctl</controlURL></service></root>`))
	if sti != "/ctl" || typ != "urn:x:service:WANCommonInterfaceConfig:1" {
		t.Fatal(sti, typ)
	}
	fra := []byte{192, 168, 1, 1}
	if privatURL("http://192.168.1.1:5000/x", fra) == nil || privatURL("http://8.8.8.8/x", fra) != nil || privatURL("http://192.168.1.2/x", fra) != nil || privatURL("file:///etc", fra) != nil {
		t.Fatal("feil adresser godtas eller avvises")
	}
	id := []byte("123456789012")
	svar := append([]byte{1, 1, 0, 12, 0x21, 0x12, 0xA4, 0x42}, id...)
	svar = append(svar, 0, 0x20, 0, 8, 0, 1, 0x1F^0x21, 0x90^0x12, 0, 0, 0, 0)
	if stunSvar(svar, id) != 8080 {
		t.Fatal(stunSvar(svar, id))
	}
}
