package main

import (
	"strings"
	"testing"
)

func TestLesAdresser(t *testing.T) {
	svar := `{"adresser":[
		{"adressetekst":"Storgata 1","postnummer":"3181","poststed":"HORTEN","representasjonspunkt":{"lat":59.417123,"lon":10.483456}},
		{"adressetekst":"Utenfor","postnummer":"3181","poststed":"X","representasjonspunkt":{"lat":40,"lon":2}}]}`
	ut := lesAdresser(strings.NewReader(svar))
	if len(ut) != 1 {
		t.Fatalf("ventet ett treff, fikk %d", len(ut))
	}
	if ut[0].Navn != "Storgata 1, 3181 HORTEN" || ut[0].Postnr != "3181" {
		t.Errorf("feil treff: %+v", ut[0])
	}
	if ut[0].Lat == 59.417123 || ut[0].Lon == 10.483456 {
		t.Errorf("stedet skal avrundes, fikk %v %v", ut[0].Lat, ut[0].Lon)
	}
	if len(lesAdresser(strings.NewReader("ikke json"))) != 0 {
		t.Error("ugyldig svar skal gi tom liste")
	}
}
