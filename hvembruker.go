package main

// Hvem bruker linja nå (0.9.7): når trafikken er høy, spørres Starlink-ruteren hvor mye hver enhet har lastet ned, to
// ganger med noen sekunders mellomrom. Forskjellen er farten. De tre som bruker mest, står i varselet og i kortet
// «Forbruk i huset». Det spørres høyst én gang i timen, og bare når varselet om høy trafikk skal vises.
// Ruteren teller bare enheter på Wi-Fi. Det som går på kabel, er derfor ikke med, og teksten sier det.
//
// Navnene blir på maskinen. De skrives ikke i hendelsesloggen og er aldri med i noe som sendes.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	hvemMellom = 8 * time.Second
	hvemMinst  = 1.0 // Mbit/s: enheter som bruker mindre, nevnes ikke
	hvemAntall = 3
)

// Bruker er én enhet og hvor mye den laster ned akkurat nå.
type Bruker struct {
	Navn string  `json:"navn"`
	Mbit float64 `json:"mbit"`
}

// toppBrukere regner ut farten per navn mellom to svar fra ruteren, størst først. Enheter med samme navn slås sammen.
// En enhet som har koblet seg til på nytt imellom, har en teller som begynte på null, og hoppes over.
func toppBrukere(for0, naa []Klient, sek float64) []Bruker {
	if sek <= 0 {
		return nil
	}
	sum := func(l []Klient) map[string]float64 {
		m := map[string]float64{}
		for _, k := range l {
			m[k.Navn] += k.Ned
		}
		return m
	}
	a, b := sum(for0), sum(naa)
	var ut []Bruker
	for navn, x := range b {
		gml, fantes := a[navn]
		if v := (x - gml) * 8 / 1e6 / sek; fantes && v >= hvemMinst && v < 10000 {
			ut = append(ut, Bruker{navn, v})
		}
	}
	slices.SortFunc(ut, func(x, y Bruker) int {
		if x.Mbit != y.Mbit {
			if x.Mbit > y.Mbit {
				return -1
			}
			return 1
		}
		return strings.Compare(x.Navn, y.Navn)
	})
	return ut[:min(len(ut), hvemAntall)]
}

// brukerTekst er setningen i varselet. Tom når ruteren ikke kan svare (egen ruter eller bypass).
func brukerTekst(l []Bruker) string {
	if len(l) == 0 {
		return ""
	}
	var d []string
	for _, b := range l {
		d = append(d, fmt.Sprintf("%s (%.0f Mbit/s)", b.Navn, b.Mbit))
	}
	return "Mest på Wi-Fi nå: " + strings.Join(d, ", ") + "."
}

var sisteBrukere struct {
	mu sync.Mutex
	t  int64
	l  []Bruker
}

// finnBrukere spør ruteren to ganger. Gir nil når den ikke svarer.
func finnBrukere(ctx context.Context) []Bruker {
	les := func() ([]Klient, time.Time) {
		c, avbryt := context.WithTimeout(ctx, 5*time.Second)
		defer avbryt()
		b, err := spoerRuter(c, ruterSpor)
		if err != nil {
			return nil, time.Now()
		}
		return tolkKlienter(b), time.Now()
	}
	a, ta := les()
	if len(a) == 0 {
		return nil
	}
	select {
	case <-time.After(hvemMellom):
	case <-ctx.Done():
		return nil
	}
	b, tb := les()
	l := toppBrukere(a, b, tb.Sub(ta).Seconds())
	if len(l) > 0 {
		sisteBrukere.mu.Lock()
		sisteBrukere.t, sisteBrukere.l = tb.Unix(), l
		sisteBrukere.mu.Unlock()
	}
	return l
}

// meldHoyBruk viser varselet med navnene, og fører hendelsen uten dem.
func (a *App) meldHoyBruk(ctx context.Context, v Varsel, na int64) {
	uten := v
	if t := brukerTekst(finnBrukere(ctx)); t != "" {
		v.Tekst += " " + t
	}
	if a.meld(v) {
		a.loggMedTall(Hendelse{T: na, Gruppe: "antenne", Tittel: uten.Tittel, Tekst: uten.Tekst, Slag: uten.Type})
	}
}

// hvemStatus er de siste navnene til kortet «Forbruk i huset». nil når det aldri er spurt.
func hvemStatus() map[string]any {
	sisteBrukere.mu.Lock()
	defer sisteBrukere.mu.Unlock()
	if sisteBrukere.t == 0 {
		return nil
	}
	return map[string]any{"t": sisteBrukere.t, "liste": slices.Clone(sisteBrukere.l)}
}
