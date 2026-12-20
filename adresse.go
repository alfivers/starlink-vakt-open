package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Adressesøk i Kartverkets åpne register, det samme som nettsiden bruker. Søket går rett fra maskinen til
// Kartverket. Adressen lagres ikke og sendes ikke til oss: bare ruta på noen km rundt den blir med videre.
const adresseSok = "https://ws.geonorge.no/adresser/v1/sok?treffPerSide=5&fuzzy=true&sok="

type adresseTreff struct {
	Navn   string  `json:"navn"`
	Postnr string  `json:"postnr"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
}

// lesAdresser gjør svaret fra Kartverket om til treff med avrundet sted. Treff utenfor Norge hoppes over.
func lesAdresser(r io.Reader) []adresseTreff {
	var v struct {
		Adresser []struct {
			Tekst    string `json:"adressetekst"`
			Postnr   string `json:"postnummer"`
			Poststed string `json:"poststed"`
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
		ut = append(ut, adresseTreff{Navn: x.Tekst + ", " + x.Postnr + " " + x.Poststed, Postnr: x.Postnr, Lat: lat, Lon: lon})
	}
	return ut
}

func (a *App) apiAdresse(w http.ResponseWriter, r *http.Request, b []byte) {
	var v struct {
		Sok string `json:"sok"`
	}
	json.Unmarshal(b, &v)
	q := strings.TrimSpace(v.Sok)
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
