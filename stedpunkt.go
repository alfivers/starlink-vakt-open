package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Et punkt i stedet for en gateadresse (0.9.12): fra kartet, eller en GPS-posisjon skrevet i adressefeltet.
// Kommunen og nærmeste postnummer slås opp hos Kartverket. Punktet blir på maskinen, akkurat som adressen.
var ( // variabler, så testene kan svare selv
	kommuneOppslag = "https://ws.geonorge.no/kommuneinfo/v1/punkt?koordsys=4258&nord=%.3f&ost=%.3f"
	postnrOppslag  = "https://ws.geonorge.no/adresser/v1/punktsok?radius=10000&treffPerSide=1&lat=%.3f&lon=%.3f"
)

var (
	// 59.4172, 10.4834 – også med desimalkomma, gradtegn og N/Ø (E).
	reDesimal = regexp.MustCompile(`^N?\s*(\d{1,2}[.,]\d{2,})\s*°?\s*N?[\s,;]+[EØ]?\s*(\d{1,2}[.,]\d{2,})\s*°?\s*[EØ]?$`)
	// 59°25'02.0"N 10°29'00.2"E, eller 59°25.033'N 10°29.003'E
	reGrader = regexp.MustCompile(`^(\d{1,2})°\s*(\d{1,2}(?:[.,]\d+)?)['′’]\s*(?:(\d{1,2}(?:[.,]\d+)?)\s*(?:["″”]|''))?\s*N[\s,;]*(\d{1,2})°\s*(\d{1,2}(?:[.,]\d+)?)['′’]\s*(?:(\d{1,2}(?:[.,]\d+)?)\s*(?:["″”]|''))?\s*[EØ]$`)
)

// lesKoordinater tolker en GPS-posisjon. ok er usann når teksten ikke er det, og da er den en adresse å søke etter.
func lesKoordinater(s string) (lat, lon float64, ok bool) {
	s = strings.ToUpper(strings.TrimSpace(s))
	tall := func(t string) float64 {
		f, _ := strconv.ParseFloat(strings.Replace(t, ",", ".", 1), 64)
		return f
	}
	if m := reDesimal.FindStringSubmatch(s); m != nil {
		lat, lon = tall(m[1]), tall(m[2])
		if a, _ := rundSted(lat, lon); a == 0 { // skrevet i motsatt rekkefølge?
			if b, _ := rundSted(lon, lat); b != 0 {
				lat, lon = lon, lat
			}
		}
		return lat, lon, true
	}
	if m := reGrader.FindStringSubmatch(s); m != nil {
		return tall(m[1]) + tall(m[2])/60 + tall(m[3])/3600, tall(m[4]) + tall(m[5])/60 + tall(m[6])/3600, true
	}
	return 0, 0, false
}

func hentKartverket(ctx context.Context, adr string, ut any) (int, error) {
	rq, err := http.NewRequestWithContext(ctx, "GET", adr, nil)
	if err != nil {
		return 0, err
	}
	svar, err := http.DefaultClient.Do(rq)
	if err != nil {
		return 0, err
	}
	defer svar.Body.Close()
	if svar.StatusCode != http.StatusOK {
		return svar.StatusCode, nil
	}
	return svar.StatusCode, json.NewDecoder(io.LimitReader(svar.Body, 100_000)).Decode(ut)
}

// punktTreff gjør et punkt om til et treff som kan lagres som en adresse. Svarer ikke Kartverket, brukes punktet
// uten kommune og postnummer. Oppslagene får punktet rundet av til omtrent 100 meter.
func punktTreff(ctx context.Context, lat, lon float64) (adresseTreff, string) {
	const utenfor = "Stedet må ligge i Norge. Skriv breddegrad først, for eksempel 61.6363, 8.3125."
	rlat, rlon := rundSted(lat, lon)
	if rlat == 0 {
		return adresseTreff{}, utenfor
	}
	ctx, avbryt := context.WithTimeout(ctx, 8*time.Second)
	defer avbryt()
	var p struct {
		Adresser []struct {
			Postnr string `json:"postnummer"`
		} `json:"adresser"`
	}
	ferdig := make(chan struct{})
	go func() {
		defer close(ferdig)
		hentKartverket(ctx, fmt.Sprintf(postnrOppslag, lat, lon), &p)
	}()
	var k struct {
		Navn string `json:"kommunenavn"`
	}
	kode, _ := hentKartverket(ctx, fmt.Sprintf(kommuneOppslag, lat, lon), &k)
	<-ferdig
	if kode == http.StatusNotFound && lat < 74 { // Svalbard har ingen kommune
		return adresseTreff{}, utenfor
	}
	t := adresseTreff{Navn: strings.ReplaceAll(fmt.Sprintf("%.4f° N %.4f° Ø", lat, lon), ".", ","), Lat: rlat, Lon: rlon, NLat: lat, NLon: lon, Kommune: k.Navn}
	if k.Navn != "" {
		t.Navn += " i " + k.Navn
	}
	if len(p.Adresser) > 0 && rePostnr.MatchString(p.Adresser[0].Postnr) {
		t.Postnr = p.Adresser[0].Postnr
	}
	return t, ""
}
