package main

// Kvoteteller (0.9.7): hvor mye som er igjen av datakvoten, og når den er brukt opp i samme takt. For Roaming, Lite og
// andre med en grense. Brukeren skriver inn grensen selv og hvilken dag perioden begynner. Tallene kommer fra antennen,
// så det som gikk mens programmet ikke kjørte, er ikke med.

import (
	"fmt"
	"math"
	"time"
)

const (
	kvoteTidlig = 0.8 // så stor del av kvoten er brukt når det sies fra første gang
	kvoteDager  = 7   // takten regnes ut fra så mange dager
)

// Kvote er stillingen i perioden som går nå. Mengdene er i byte.
type Kvote struct {
	Grense float64 `json:"grense"`
	Brukt  float64 `json:"brukt"`
	Fra    int64   `json:"fra"`
	Til    int64   `json:"til"`              // da begynner en ny periode
	PrDag  float64 `json:"pr_dag,omitempty"` // snittet for de siste dagene. 0 = målt for lite
	Tomt   int64   `json:"tomt,omitempty"`   // da er kvoten brukt opp i samme takt. 0 = den holder perioden ut
}

// kvotePeriode gir perioden na ligger i. dag er dagen i måneden den begynner (1 til 28).
func kvotePeriode(na time.Time, dag int) (fra, til time.Time) {
	if dag < 1 || dag > 28 {
		dag = 1
	}
	fra = time.Date(na.Year(), na.Month(), dag, 0, 0, 0, 0, na.Location())
	if na.Before(fra) {
		fra = fra.AddDate(0, -1, 0)
	}
	return fra, fra.AddDate(0, 1, 0)
}

// kvoteNokkel er navnet på perioden, så det varsles én gang i hver. Følger den måneden, er det samme navn som før 0.9.7.
func kvoteNokkel(fra time.Time) string {
	if fra.Day() == 1 {
		return fra.Format("2006-01")
	}
	return fra.Format("2006-01-02")
}

func regnKvote(dager []ForbrukTid, na time.Time, gb, dag int) Kvote {
	fra, til := kvotePeriode(na, dag)
	k := Kvote{Grense: float64(gb) * 1e9, Fra: fra.Unix(), Til: til.Unix()}
	fraDag := fra.Format("2006-01-02")
	taktFra := na.AddDate(0, 0, 1-kvoteDager).Format("2006-01-02")
	var sum float64
	forste := ""
	for _, d := range dager {
		if d.D >= fraDag {
			k.Brukt += d.Ned + d.Opp
		}
		if d.D >= taktFra {
			if forste == "" {
				forste = d.D
			}
			sum += d.Ned + d.Opp
		}
	}
	start, err := time.ParseInLocation("2006-01-02", forste, na.Location())
	if err != nil {
		return k
	}
	dogn := na.Sub(start).Hours() / 24
	if dogn < 1 || sum <= 0 { // under ett døgn: for lite å spå på
		return k
	}
	k.PrDag = sum / dogn
	if igjen := k.Grense - k.Brukt; igjen > 0 {
		if t := na.Add(time.Duration(math.Min(igjen/k.PrDag, 400) * 24 * float64(time.Hour))); t.Before(til) {
			k.Tomt = t.Unix()
		}
	}
	return k
}

// kvoteVarsel gir varselet for stillingen nå: når 80 % er brukt, og når alt er brukt.
func kvoteVarsel(k Kvote) *Varsel {
	if k.Grense <= 0 {
		return nil
	}
	ny := "Ny periode begynner " + dagMnd(time.Unix(k.Til, 0)) + "."
	switch {
	case k.Brukt >= k.Grense:
		return &Varsel{Type: "forbruk", Tittel: "Datagrensen er passert", Kort: "forbrukkort",
			Tekst: fmt.Sprintf("Husstanden har brukt over %.0f GB i denne perioden. %s", k.Grense/1e9, ny)}
	case k.Brukt >= kvoteTidlig*k.Grense:
		t := fmt.Sprintf("%.0f av %.0f GB er brukt. ", k.Brukt/1e9, k.Grense/1e9)
		if k.Tomt > 0 {
			t += "I samme takt er resten brukt opp " + dagMnd(time.Unix(k.Tomt, 0)) + ". "
		}
		return &Varsel{Type: "kvote", Tittel: "Det er lite igjen av datakvoten", Kort: "forbrukkort", Tekst: t + ny}
	}
	return nil
}
