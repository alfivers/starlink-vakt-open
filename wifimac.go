package main

import (
	"encoding/json"
	"strconv"
	"strings"
)

// tolkWifiMacJSON leser det macOS skriver om WiFi-kortet (system_profiler SPAirPortDataType -json).
// Nøklene her er like uansett hvilket språk Mac-en er satt til. Den vanlige tekstutgaven blir oversatt,
// og ga «Kabel» på en norsk Mac selv om maskinen var på WiFi.
// Svar: w er satt når maskinen er på WiFi. ok er false når svaret ikke lot seg lese.
// Nettnavn og adresser brukes ikke og lagres ikke.
func tolkWifiMacJSON(b []byte) (w *Wifi, ok bool) {
	var rot struct {
		Liste []struct {
			Kort []map[string]json.RawMessage `json:"spairport_airport_interfaces"`
		} `json:"SPAirPortDataType"`
	}
	if json.Unmarshal(b, &rot) != nil || len(rot.Liste) == 0 {
		return nil, false
	}
	for _, l := range rot.Liste {
		for _, kort := range l.Kort {
			raa, finnes := kort["spairport_current_network_information"]
			if !finnes {
				continue
			}
			var n map[string]any
			if json.Unmarshal(raa, &n) != nil {
				continue
			}
			ny := &Wifi{}
			kanal := tekstAv(n["spairport_network_channel"])
			if f := strings.Fields(kanal); len(f) > 0 {
				ny.Kanal, _ = strconv.Atoi(strings.Trim(f[0], ","))
			}
			ny.Baand = wifiBaand(kanal, ny.Kanal)
			switch tekstAv(n["spairport_network_phymode"]) {
			case "802.11n":
				ny.Gen = 4
			case "802.11ac":
				ny.Gen = 5
			case "802.11ax":
				ny.Gen = 6
			case "802.11be":
				ny.Gen = 7
			}
			if f := strings.Fields(tekstAv(n["spairport_signal_noise"])); len(f) > 0 {
				if dbm, err := strconv.Atoi(f[0]); err == nil && dbm < 0 {
					ny.Signal = dbmTilProsent(dbm)
				}
			}
			if f := strings.Fields(tekstAv(n["spairport_network_rate"])); len(f) > 0 {
				ny.Fart, _ = strconv.Atoi(f[0])
			}
			if ny.Signal == 0 {
				ny.Ukjent = true // på WiFi, men macOS oppga ikke signalet
			}
			return ny, true
		}
	}
	return nil, true // ingen WiFi-tilkobling: kabel, eller WiFi er slått av
}

func tekstAv(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.Itoa(int(t))
	}
	return ""
}

func wifiBaand(tekst string, kanal int) string {
	switch {
	case strings.Contains(tekst, "6GHz"):
		return "6 GHz"
	case strings.Contains(tekst, "5GHz"):
		return "5 GHz"
	case strings.Contains(tekst, "2GHz"), strings.Contains(tekst, "2.4GHz"):
		return "2,4 GHz"
	case kanal >= 1 && kanal <= 14:
		return "2,4 GHz"
	case kanal >= 32:
		return "5 GHz"
	}
	return ""
}

// dbmTilProsent bruker samme omregning som Windows.
func dbmTilProsent(dbm int) int {
	p := 2 * (dbm + 100)
	if p > 100 {
		p = 100
	}
	if p < 1 {
		p = 1
	}
	return p
}
