package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Adressesøk i Kartverkets åpne register, det samme som nettsiden bruker. Søket går rett fra maskinen til
// Kartverket. Adressen og den nøyaktige posisjonen blir på maskinen og sendes ikke til oss: bare ruta på noen km
// rundt den blir med videre.
const adresseSok = "https://ws.geonorge.no/adresser/v1/sok?treffPerSide=5&fuzzy=true&sok="

type adresseTreff struct {
	Navn   string  `json:"navn"`
	Postnr string  `json:"postnr"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	// Til bruk på denne maskinen: nøyaktig sted, gate og kommune.
	Gate    string  `json:"gate"`
	Kommune string  `json:"kommune"`
	NLat    float64 `json:"nlat"`
	NLon    float64 `json:"nlon"`
}

// lesAdresser gjør svaret fra Kartverket om til treff med avrundet sted. Treff utenfor Norge hoppes over.
func lesAdresser(r io.Reader) []adresseTreff {
	var v struct {
		Adresser []struct {
			Tekst    string `json:"adressetekst"`
			Postnr   string `json:"postnummer"`
			Poststed string `json:"poststed"`
			Kommune  string `json:"kommunenavn"`
			Punkt    struct {
				Lat float64 `json:"lat"`
				Lon float64 `json:"lon"`
			} `json:"representasjonspunkt"`
		} `json:"adresser"`
	}
	ut := []adresseTreff{}
	if json.NewDecoder(io.LimitReader(r, 100_000)).Decode(&v) != nil {
		return ut
	}
	for _, x := range v.Adresser {
		lat, lon := rundSted(x.Punkt.Lat, x.Punkt.Lon)
		if lat == 0 || !rePostnr.MatchString(x.Postnr) {
			continue
		}
		ut = append(ut, adresseTreff{Navn: x.Tekst + ", " + x.Postnr + " " + x.Poststed, Postnr: x.Postnr, Lat: lat, Lon: lon,
			Gate: x.Tekst, Kommune: stedsnavn(x.Kommune), NLat: x.Punkt.Lat, NLon: x.Punkt.Lon})
	}
	return ut
}

// stedsnavn: Kartverket skriver kommunenavnet med store bokstaver.
func stedsnavn(s string) string {
	ord := strings.Fields(strings.ToLower(s))
	for i, o := range ord {
		if o != "og" && o != "i" {
			deler := strings.Split(o, "-")
			for j, d := range deler {
				if r, n := utf8.DecodeRuneInString(d); n > 0 {
					deler[j] = string(unicode.ToUpper(r)) + d[n:]
				}
			}
			ord[i] = strings.Join(deler, "-")
		}
	}
	return strings.Join(ord, " ")
}

func (a *App) apiAdresse(w http.ResponseWriter, r *http.Request, b []byte) {
	var v struct {
		Sok string `json:"sok"`
	}
	json.Unmarshal(b, &v)
	q := strings.TrimSpace(v.Sok)
	if lat, lon, ok := lesKoordinater(q); ok && len(q) <= 120 {
		t, feil := punktTreff(r.Context(), lat, lon)
		if feil != "" {
			svarJSON(w, map[string]any{"ok": false, "why": feil})
			return
		}
		svarJSON(w, map[string]any{"ok": true, "treff": []adresseTreff{t}})
		return
	}
	if len(q) < 3 || len(q) > 120 {
		svarJSON(w, map[string]any{"ok": false, "why": "Skriv gate og nummer, gjerne med poststed."})
		return
	}
	svar, err := (&http.Client{Timeout: 8 * time.Second}).Get(adresseSok + url.QueryEscape(q))
	if err != nil {
		svarJSON(w, map[string]any{"ok": false, "why": "Fikk ikke kontakt med Kartverket. Prøv igjen, eller velg sted på kartet."})
		return
	}
	defer svar.Body.Close()
	if svar.StatusCode != http.StatusOK {
		svarJSON(w, map[string]any{"ok": false, "why": "Kartverket svarte ikke. Prøv igjen, eller velg sted på kartet."})
		return
	}
	svarJSON(w, map[string]any{"ok": true, "treff": lesAdresser(svar.Body)})
}
