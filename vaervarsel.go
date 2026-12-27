package main

// Værvarslene (0.9.12): hva som kommer, når det kommer, og hvor. «Yr melder om snø fra kl. 18 ved Storgata 1.»
// Gateadressen står bare i boksen på skjermen. Loggen, diagnosen og et eventuelt nettvarsel får kommunen.
// Snø, vind og regn under farenivå føres også i stormloggen, så brukeren ser om linja merket det.

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	snoMin   = 2.0  // mm som snø på 12 timer. 1 mm er omtrent 1 cm snø
	snoMye   = 5.0  // «mye snø»
	vindMin  = 17.2 // m/s i middel: sterk kuling
	kastMin  = 24.0 // m/s i kastene
	regnMin  = 5.0  // mm på én time
	vaerFram = 12 * 3600
)

// stedOrd gir stedet slik det skal stå i teksten: kommunen til loggen, og gata til skjermen.
func stedOrd(gate, kommune string) (logg, skjerm string) {
	logg = "der du er"
	if kommune != "" {
		logg = "i " + kommune
	}
	skjerm = logg
	if gate != "" {
		skjerm = "ved " + gate
	}
	return
}

// mittStedOrd er stedet brukeren har valgt. Er bare postnummeret kjent, gjelder været midt i kommunen.
func mittStedOrd() (logg, skjerm string) {
	mittVaer.mu.Lock()
	defer mittVaer.mu.Unlock()
	if m := mittVaer.adr; m != nil {
		return stedOrd(m.Gate, m.Kommune)
	}
	return "i kommunen din", "i kommunen din"
}

// naarOrd gir «nå», «fra kl. 18», «fra i morgen kl. 06» eller «fra mandag kl. 06».
func naarOrd(t, na int64) string {
	if t-na < 1800 {
		return "nå"
	}
	a, b := time.Unix(t, 0), time.Unix(na, 0)
	kl := "kl. " + a.Format("15")
	switch dagStart(a) {
	case dagStart(b):
		return "fra " + kl
	case dagStart(b.AddDate(0, 0, 1)):
		return "fra i morgen " + kl
	}
	return "fra " + ukedager[a.Weekday()] + " " + kl
}

// vaerTekst er setningen i varselet. mer er det som er verdt å vite i tillegg, kort.
func vaerTekst(hva, naar, sted, mer string) string {
	t := "Yr melder om " + hva + " " + naar + " " + sted + "."
	if mer != "" {
		t += " " + mer
	}
	return t + " Linjevakt følger med og måler forskjellen."
}

// varselTimer er timene det varsles ut fra: været på stedet når det er valgt, ellers været for kommunen.
func varselTimer(na int64) []VaerTime {
	if egne := egneTimer(na); len(egne) > 0 {
		return egne
	}
	var ut []VaerTime
	for _, v := range hentVarsel(na) {
		ut = append(ut, VaerTime{T: v.T, Temp: v.Temp, Nedbor: v.Nedbor, Vind: v.Vind})
	}
	return ut
}

// vaerVarsler finner snø, sterk vind og kraftig regn de neste 12 timene. Dekker et farevarsel det samme, sies det
// ikke to ganger. Det andre svaret er tidsrommene til stormloggen.
func vaerVarsler(timer []VaerTime, logg, skjerm, smelting string, antenne bool, farer []Fare, na int64) (vv []Varsel, maal []Fare) {
	type treff struct {
		fra, til  int64
		sum, maks float64
	}
	var sno, vind, regn treff
	var kast float64
	med := func(x *treff, t int64, v float64) {
		if x.fra == 0 {
			x.fra = t
		}
		x.til, x.sum, x.maks = t+3600, x.sum+v, max(x.maks, v)
	}
	for _, v := range timer {
		if v.T <= na-3600 || v.T > na+vaerFram {
			continue
		}
		if v.Nedbor != nil && v.Temp != nil {
			if *v.Temp <= 0.5 && *v.Nedbor >= 0.1 {
				med(&sno, v.T, *v.Nedbor)
			} else if *v.Temp > 0.5 && *v.Nedbor >= regnMin {
				med(&regn, v.T, *v.Nedbor)
			}
		}
		k, m := 0.0, 0.0
		if v.Kast != nil {
			k = *v.Kast
		}
		if v.Vind != nil {
			m = *v.Vind
		}
		if k >= kastMin || m >= vindMin {
			med(&vind, v.T, m)
			kast = max(kast, k)
		}
	}
	dekket := func(slag ...string) bool {
		for _, f := range farer {
			for _, s := range slag {
				if f.Hendelse == s && f.Start <= na+vaerFram {
					return true
				}
			}
		}
		return false
	}
	legg := func(typ, tittel, hva, mer string, x treff) {
		naar := naarOrd(x.fra, na)
		vv = append(vv, Varsel{Type: typ, Tittel: tittel + " " + naar, Kort: "stormkort",
			Tekst: vaerTekst(hva, naar, logg, mer), Skjerm: vaerTekst(hva, naar, skjerm, mer)})
		maal = append(maal, Fare{Hendelse: "melding_" + typ, Navn: tittel, Niva: 1, Start: x.fra, Slutt: x.til})
	}
	if sno.sum >= snoMin && !dekket("snow", "blowingSnow") {
		tittel, hva := "Snø", "snø"
		if sno.sum >= snoMye {
			tittel, hva = "Mye snø", "mye snø"
		}
		legg("sno", tittel, hva, fmt.Sprintf("Omtrent %.0f cm.", math.Round(sno.sum))+snoRaad(smelting), sno)
	}
	if vind.fra != 0 && !dekket("wind", "gale", "polarLow") {
		tittel, mer := "Kraftige vindkast", ""
		switch {
		case vind.maks >= 24.5:
			tittel = "Storm"
		case vind.maks >= 20.8:
			tittel = "Liten storm"
		case vind.maks >= vindMin:
			tittel = "Sterk kuling"
		}
		if kast > 0 {
			mer = fmt.Sprintf("Opptil %.0f m/s i kastene.", kast)
		} else {
			mer = fmt.Sprintf("Opptil %.0f m/s.", vind.maks)
		}
		if antenne {
			mer += " Sjekk at antennen står godt fast."
		}
		legg("vind", tittel, strings.ToLower(tittel), mer, vind)
	}
	if regn.fra != 0 {
		legg("regn", "Kraftig regn", "kraftig regn", fmt.Sprintf("Opptil %.0f mm på en time.", regn.maks), regn)
	}
	return vv, maal
}

// skjermTekst er teksten i boksen. Skjerm brukes når den har med gateadressen, som ikke skal i loggen.
func (v Varsel) skjermTekst() string {
	if v.Skjerm != "" {
		return v.Skjerm
	}
	return v.Tekst
}
