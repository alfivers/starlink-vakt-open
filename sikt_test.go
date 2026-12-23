package main

import (
	"strings"
	"testing"
)

func TestSiktMotVaer(t *testing.T) {
	var mm []Minutt
	var vv []Vaer
	null, en, pluss, minus := 0.0, 1.0, 4.0, -2.0
	for time := int64(0); time < 40; time++ {
		vaat := time%4 == 0 // ti timer med nedbør, tretti uten
		for m := int64(0); m < 60; m++ {
			h := float32(0.2)
			if vaat {
				h = 1.4
			}
			mm = append(mm, Minutt{T: time*3600 + m*60, DN: true, H: h})
		}
		v := Vaer{T: time * 3600, Nedbor: &null, Temp: &pluss}
		if vaat {
			v.Nedbor, v.Temp = &en, &minus
		}
		vv = append(vv, v)
	}
	tt := siktTimer(mm, vv)
	if len(tt) != 40 || !tt[0].Sno || tt[1].Sno || tt[0].H < 1.39 || tt[1].H > 0.21 {
		t.Fatalf("timene ble feil: %d timer, første %+v, andre %+v", len(tt), tt[0], tt[1])
	}
	if tekst, nivaa := siktDom(tt); nivaa != "middels" || !strings.Contains(tekst, "1,4 %") || !strings.Contains(tekst, "0,2 %") {
		t.Errorf("ventet dårligere sikt i nedbør: %q (%s)", tekst, nivaa)
	}
	if _, nivaa := siktDom(tt[:8]); nivaa != "" {
		t.Error("åtte timer er for lite til å si noe")
	}
	if tt := siktTimer(mm[:5], vv); len(tt) != 0 {
		t.Error("en time med fem avlesninger skal ikke være med")
	}
}
