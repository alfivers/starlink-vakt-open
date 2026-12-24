package main

// 0.7.7: tre fartstester i døgnet, og varsler om storm, snø og solstorm.
//
// Stormvarselet er Meteorologisk institutts egne farevarsler for stedet (adressen hvis den er lagt inn,
// ellers ruta fra kartet eller kommunepunktet). Snø regnes ut fra værmeldingen programmet alt har, og
// solstorm fra Kp-tallet som følger med været fra serveren. Alt går gjennom de vanlige varselreglene.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ---------- Fartstest tre ganger i døgnet ----------

const fartTre = 8 // verdien i fart_hver: kl. 04:00, 08:15 og 20:30

var fartTider = [3][2]int{{4, 0}, {8, 15}, {20, 30}}

// nesteTreGanger gir neste klokkeslett etter na. Spredningen (under ti minutter) er fast for hver enhet.
func nesteTreGanger(na time.Time, spredning time.Duration) time.Time {
	spredning %= 10 * time.Minute
	for dag := 0; ; dag++ {
		for _, k := range fartTider {
			t := time.Date(na.Year(), na.Month(), na.Day()+dag, k[0], k[1], 0, 0, na.Location()).Add(spredning)
			if t.After(na) {
				return t
			}
		}
	}
}

// ---------- Farevarsler ----------

const fareAdresse = "https://api.met.no/weatherapi/metalerts/2.0/current.json"

// Fare er ett farevarsel fra Meteorologisk institutt.
type Fare struct {
	Hendelse string
	Navn     string // «Kuling», «Snø» osv.
	Uvaer    string // navnet på ekstremværet, når det har fått et
	Tekst    string
	Niva     int // 2 gult, 3 oransje, 4 rødt
	Start    int64
	Slutt    int64
}

// Bare det som kan merkes på antennen eller strømmen.
var fareTyper = map[string]bool{"gale": true, "wind": true, "blowingSnow": true, "snow": true, "ice": true, "lightning": true, "polarLow": true}

// tolkFare leser svaret. Varsler for havområder, øvelser og varsler som er over, tas ikke med.
// Et svar som ikke lar seg lese, gir false: da gjelder de forrige varslene.
func tolkFare(r io.Reader, na int64) ([]Fare, bool) {
	var v struct {
		Features []struct {
			P struct {
				Event  string `json:"event"`
				Navn   string `json:"eventAwarenessName"`
				Tekst  string `json:"description"`
				Uvaer  string `json:"incidentName"`
				Niva   string `json:"awareness_level"`
				Omrade string `json:"geographicDomain"`
				Status string `json:"status"`
			} `json:"properties"`
			Naar struct {
				Interval []time.Time `json:"interval"`
			} `json:"when"`
		} `json:"features"`
	}
	if json.NewDecoder(io.LimitReader(r, 2<<20)).Decode(&v) != nil {
		return nil, false
	}
	var ut []Fare
	for _, f := range v.Features {
		p, i := f.P, f.Naar.Interval
		if p.Omrade == "marine" || (p.Status != "" && p.Status != "Actual") || !fareTyper[p.Event] || len(i) != 2 || i[1].Unix() <= na {
			continue
		}
		niva, _ := strconv.Atoi(strings.TrimSpace(strings.Split(p.Niva, ";")[0]))
		if niva < 2 || len(ut) >= 10 {
			continue
		}
		navn := rensMerknad(p.Navn)
		if navn == "" {
			navn = "Farevarsel"
		}
		ut = append(ut, Fare{Hendelse: p.Event, Navn: navn, Uvaer: rensMerknad(p.Uvaer), Tekst: rensMerknad(p.Tekst), Niva: niva, Start: i[0].Unix(), Slutt: i[1].Unix()})
	}
	return ut, true
}

var ukedager = [...]string{"søndag", "mandag", "tirsdag", "onsdag", "torsdag", "fredag", "lørdag"}

// fareVarsel lager varselet: «på vei» når det er mer enn en time til, ellers «nå». Nøkkelen holder seg lik
// når instituttet sender samme varsel på nytt, så det bare plinger én gang for hver.
func fareVarsel(f Fare, sted string, na int64) Varsel {
	nokkel := f.Hendelse + "|" + strconv.Itoa(f.Niva) + "|" + time.Unix(f.Start, 0).Format("2006-01-02")
	sn := ""
	if sted != "" {
		sn = " · " + sted
	}
	if f.Start-na > 3600 {
		t := time.Unix(f.Start, 0)
		if f.Hendelse == "wind" || f.Hendelse == "gale" || f.Hendelse == "polarLow" {
			f.Tekst = "Sjekk at antennen står godt fast. " + f.Tekst
		}
		return Varsel{Type: "storm", Nokkel: nokkel, Tittel: f.Navn + " på vei" + sn, Kort: "statkort",
			Tekst: "Fra " + ukedager[t.Weekday()] + " kl. " + t.Format("15") + ". " + f.Tekst}
	}
	return Varsel{Type: "storm_naa", Nokkel: "naa|" + nokkel, Tittel: f.Navn + " nå" + sn, Alvor: f.Niva >= 3, Kort: "statkort",
		Tekst: "Hakker linja, kan det være været. Programmet følger med. " + f.Tekst}
}

// snoVarsel legger sammen nedbøren som kommer som snø de neste 12 timene. 1 mm er omtrent 1 cm snø.
func snoVarsel(timer []Vaer, sted string, na int64) *Varsel {
	var mm float64
	for _, v := range timer {
		if v.T > na-3600 && v.T <= na+12*3600 && v.Temp != nil && v.Nedbor != nil && *v.Temp <= 0.5 {
			mm += *v.Nedbor
		}
	}
	if mm < 5 {
		return nil
	}
	sn := ""
	if sted != "" {
		sn = " · " + sted
	}
	return &Varsel{Type: "sno", Tittel: "Mye snø på vei" + sn, Kort: "lokalkort",
		Tekst: fmt.Sprintf("Det er ventet omtrent %.0f cm snø de neste 12 timene.", math.Round(mm))}
}

// snoRaad sier det vi vet om snøsmeltingen i antennen. Uten antenne, eller når innstillingen ikke kan leses, sies ingenting.
func snoRaad(smelting string) string {
	switch smelting {
	case "auto":
		return " Snøsmeltingen står på Automatisk, så antennen smelter den selv."
	case "av":
		return " Snøsmeltingen er slått av. Den kan slås på i Starlink-appen."
	}
	return ""
}

// solVarsel melder fra ved kraftig solstorm (Kp 7 og høyere).
func solVarsel(timer []Vaer, na int64) *Varsel {
	var kp float64
	var t int64
	for _, v := range timer {
		if v.Kp != nil && v.T > t && v.T > na-3*3600 {
			kp, t = *v.Kp, v.T
		}
	}
	if kp < 7 {
		return nil
	}
	return &Varsel{Type: "sol", Tittel: "Solstorm akkurat nå", Kort: "statkort",
		Tekst: fmt.Sprintf("Kraftig solstorm (Kp %.0f). Som regel merkes den lite på Starlink. Programmet følger med. Se gjerne etter nordlys.", kp)}
}

// mittSted gir punktet farevarslene hentes for, og navnet på stedet hvis vi har det.
func (a *App) mittSted() (lat, lon float64, navn string) {
	mittVaer.mu.Lock()
	if m := mittVaer.adr; m != nil {
		lat, lon, navn = m.Lat, m.Lon, m.Kommune
	}
	mittVaer.mu.Unlock()
	if lat != 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg.Lat != 0 {
		return a.cfg.Lat, a.cfg.Lon, ""
	}
	if a.punkt != nil {
		return a.punkt.Lat, a.punkt.Lon, ""
	}
	return 0, 0, ""
}

// ok er usann når hentingen ikke gikk. Da gjelder de forrige varslene til de går ut.
func hentFare(ctx context.Context, lat, lon float64, na int64) (l []Fare, ok bool) {
	c, avbryt := context.WithTimeout(ctx, 15*time.Second)
	defer avbryt()
	req, err := http.NewRequestWithContext(c, "GET", fmt.Sprintf("%s?lang=no&lat=%.2f&lon=%.2f", fareAdresse, lat, lon), nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon+" "+nettsted) // MET krever at programmet sier hvem det er
	res, err := sendKlient.Do(req)
	if err != nil {
		return nil, false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNonAuthoritativeInfo {
		return nil, false
	}
	return tolkFare(res.Body, na)
}

// vaerVarselLokke ser etter vær som er verdt å varsle om, hvert 20. minutt.
func (a *App) vaerVarselLokke(ctx context.Context) {
	vent := 2 * time.Minute
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(vent):
		}
		vent = 20 * time.Minute
		a.mu.Lock()
		av := a.cfg.VarselAv || a.cfg.VarselVaerAv
		a.mu.Unlock()
		if av {
			settFarer(nil)
		}
		if av || !a.godtatt() || !harNett() {
			continue
		}
		na := time.Now().Unix()
		lat, lon, sted := a.mittSted()
		if lat != 0 {
			ff, ok := hentFare(ctx, lat, lon, na)
			if ok {
				settFarer(ff)
			}
			for _, f := range ff {
				a.meld(fareVarsel(f, sted, na))
			}
			innsikt.stormMaalt(ff, na)
		}
		timer := hentVarsel(na)                   // fra serveren
		if egne := egneTimer(na); len(egne) > 0 { // adressen gir et mer presist værvarsel
			timer = nil
			for _, x := range egne {
				timer = append(timer, Vaer{T: x.T, Temp: x.Temp, Nedbor: x.Nedbor})
			}
		}
		if v := snoVarsel(timer, sted, na); v != nil {
			if d := a.lokal.status().Dish; d != nil {
				v.Tekst += snoRaad(d.Smelting)
			}
			a.meld(*v)
		}
		if v := solVarsel(a.lager.alleVaer(na-3*3600), na); v != nil {
			a.meld(*v)
		}
	}
}
