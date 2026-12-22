package main

import (
	"bytes"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// Alt som kommer utenfra (antennen, ruteren, været, systemverktøyene) kan være ødelagt eller laget for å lure oss.
// Hver tolk får tusenvis av tilfeldige, avkuttede og endrede svar. Ingen av dem skal få programmet til å krasje eller henge.
func TestTolkeneTaalerSoppel(t *testing.T) {
	na := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	tolker := map[string]func([]byte){
		"antenne status":    func(b []byte) { tolkDishSvar(b) },
		"antenne historikk": func(b []byte) { tolkDishHist(b, na.Unix()) },
		"antenne trafikk":   func(b []byte) { tolkDishTrafikk(b) },
		"hindringskart":     func(b []byte) { tolkHimmel(b) },
		"ruterklienter":     func(b []byte) { tolkKlienter(b) },
		"ruterstatus":       func(b []byte) { tolkRuterStatus(b); tolkRuterStatus(pbBlokk(3004, b)) },
		"ruterhistorikk": func(b []byte) {
			tolkRuterHist(b, na.Unix())
			tolkRuterHist(pbBlokk(3006, pbTall(2, 1<<63), b), na.Unix())
		},
		"starlinks logg": func(b []byte) { uxNye(tolkUXLogg(b, na.Unix()), nil) },
		"områderadar":    func(b []byte) { (&Landet{}).nytt(b, na.Unix()) },
		"upnp":           func(b []byte) { finnKontroll(b) },
		"stun":           func(b []byte) { stunSvar(b, []byte("123456789012")) },
		"arp":            func(b []byte) { tolkArp(string(b)) },
		"kanaler":        func(b []byte) { tolkKanaler(string(b)) },
		"wifi mac":       func(b []byte) { tolkWifiMac(string(b)); tolkWifiMacJSON(b) },
		"traceroute":     func(b []byte) { tolkTraceroute(string(b)) },
		"trace":          func(b []byte) { tolkTrace(b) },
		"strømpris":      func(b []byte) { tolkStromPris(b); tolkPrisNytt(b) },
		"vær":            func(b []byte) { tolkMet(bytes.NewReader(b), na) },
		"farevarsel":     func(b []byte) { tolkFare(bytes.NewReader(b), na.Unix()) },
		"adresse":        func(b []byte) { lesAdresser(bytes.NewReader(b)) },
	}
	// Svar som ligner ekte, så tolkene kommer langt nok inn før det går galt.
	maler := [][]byte{
		nil, {0}, []byte("{}"), []byte("[]"), []byte("null"),
		[]byte(`{"properties":{"timeseries":[{"time":"2026-12-21T12:00:00Z","data":{"instant":{"details":{"air_temperature":1e999,"wind_speed":-5}},"next_1_hours":{"summary":{"symbol_code":"snow"},"details":{"precipitation_amount":1}}}}]}}`),
		[]byte(`{"adresser":[{"adressetekst":"Gata 1","postnummer":"0150","representasjonspunkt":{"lat":59.9,"lon":10.7}}]}`),
		[]byte(" 1  192.168.1.1  1.2 ms\n 2  * * *\n 3  100.64.0.1  30 ms\n"),
		[]byte("  192.168.1.20          aa-bb-cc-dd-ee-ff     dynamic\n? (192.168.1.3) at 0:1:2:3:4:5 on en0\n"),
		[]byte("<root><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>/ctl</controlURL></root>"),
		{0x1a, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01, 0x08, 0x01}, // påstår å være enormt langt
		append([]byte{0xa2, 0x7d, 0x84, 0x01}, bytes.Repeat([]byte{0x0a, 0x04, 0, 0, 0x80, 0x7f}, 30)...),
		append([]byte{0xc2, 0x7d, 0x40, 0x08, 0x7b, 0x10, 0x7b}, bytes.Repeat([]byte{0x1a, 0x04, 0, 0, 0xc0, 0x7f}, 20)...),
		{0x01, 0x01, 0xff, 0xff, 0x21, 0x12, 0xa4, 0x42, '1', '2', '3', '4', '5', '6', '7', '8', '9', '0', '1', '2', 0, 0x20, 0xff, 0xff},
		[]byte(strings.Repeat("[", 20000)),
	}
	r := rand.New(rand.NewSource(80)) // fast frø: en feil kan gjenskapes
	for navn, tolk := range tolker {
		prov := func(b []byte) {
			defer func() {
				if f := recover(); f != nil {
					t.Errorf("%s krasjet: %v (inndata %x)", navn, f, b[:min(len(b), 60)])
				}
			}()
			fra := time.Now()
			tolk(b)
			if d := time.Since(fra); d > 2*time.Second {
				t.Errorf("%s brukte %s på %d byte", navn, d, len(b))
			}
		}
		for _, m := range maler {
			prov(m)
			if len(m) == 0 || len(m) > 5000 {
				continue
			}
			for i := 0; i < 300; i++ {
				k := append([]byte(nil), m[:1+r.Intn(len(m))]...)
				for j := 0; j <= r.Intn(4); j++ {
					k[r.Intn(len(k))] = byte(r.Intn(256))
				}
				prov(k)
			}
		}
		for i := 0; i < 500; i++ {
			b := make([]byte, r.Intn(400))
			r.Read(b)
			prov(b)
		}
	}
}
