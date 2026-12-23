package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestTolkMet(t *testing.T) {
	na := time.Date(2026, 12, 20, 12, 30, 0, 0, time.UTC)
	svar := `{"properties":{"timeseries":[
	 {"time":"2026-12-20T11:00:00Z","data":{"instant":{"details":{"air_temperature":1}}}},
	 {"time":"2026-12-20T12:00:00Z","data":{"instant":{"details":{"air_temperature":2.4,"wind_speed":4,"wind_speed_of_gust":9,"wind_from_direction":200,"relative_humidity":88}},"next_1_hours":{"summary":{"symbol_code":"rain"},"details":{"precipitation_amount":1.2}}}}
	]}}`
	ut := tolkMet(strings.NewReader(svar), na)
	if len(ut) != 1 || *ut[0].Temp != 2.4 || ut[0].Sym != "rain" || *ut[0].Kast != 9 || *ut[0].Nedbor != 1.2 {
		t.Fatalf("feil tolkning: %+v", ut)
	}
}

func TestAdresse(t *testing.T) {
	a := MinAdresse{Navn: "Kongens gate 1, 4610 Kristiansand", Gate: "Kongens gate 1", Kommune: "Kristiansand", Lat: 58.146123456, Lon: 7.995612345}
	if !gyldigAdresse(&a) || a.Lat != 58.1461 || a.Lon != 7.9956 {
		t.Fatalf("gyldig adresse ble avvist eller ikke avrundet: %+v", a)
	}
	if gyldigAdresse(&MinAdresse{Navn: "Paris", Lat: 48.8, Lon: 2.3}) || gyldigAdresse(&MinAdresse{Navn: "<b>", Lat: 60, Lon: 10}) {
		t.Fatal("skulle vært avvist")
	}
}

// Andre på hjemmenettet får værtallene, men aldri adressen eller posisjonen.
func TestVaerTallUtenAdresse(t *testing.T) {
	na := time.Date(2026, 12, 23, 12, 30, 0, 0, time.UTC)
	m := &minVaer{}
	if m.tall(na) != nil {
		t.Fatal("uten adresse skal det ikke komme noe")
	}
	temp := 2.4
	m.adr = &MinAdresse{Navn: "Kongens gate 1, 4610 Kristiansand", Gate: "Kongens gate 1", Kommune: "Kristiansand", Lat: 58.1461, Lon: 7.9956}
	m.timer = []VaerTime{{T: na.Truncate(time.Hour).Unix(), Sym: "rain", Temp: &temp}}
	v := m.tall(na)
	if v == nil || len(v["timer"].([]VaerTime)) != 1 {
		t.Fatalf("værtallene mangler: %+v", v)
	}
	b, _ := json.Marshal(v)
	for _, s := range []string{"adresse", "Kongens", "Kristiansand", "58.1", "7.99"} {
		if strings.Contains(string(b), s) {
			t.Errorf("svaret til hjemmenettet inneholder %q: %s", s, b)
		}
	}
}
