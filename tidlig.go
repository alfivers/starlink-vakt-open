package main

// 0.9.0: det programmet kan si etter tre timer. De store mønstrene (ukedag, vær, kveld mot natt) trenger mange dager,
// men takten i hakkene, satellittbyttene og forskjellen fra time til time kan regnes ut samme dag.

import (
	"fmt"
	"math"
	"slices"
	"time"
)

const (
	tidligMinst = 180 // minutter målt før vi sier noe
	tidligTakt  = 5   // så mange urolige stunder må det være før vi leter etter en fast takt
)

// Tidlig er svaret de første dagene. Tekst er det vanlige svaret, og Liste det som skiller seg ut.
type Tidlig struct {
	Min   int       `json:"min"`   // minutter målt
	Annen bool      `json:"annen"` // bygger på en annen linje enn Starlink
	Tekst string    `json:"tekst"`
	Liste []Monster `json:"liste"`
}

func tidligeMonstre(mm []Minutt, bb []Brudd, sone *time.Location) *Tidlig {
	ut := &Tidlig{Min: len(mm), Liste: []Monster{}}
	if len(mm) < tidligMinst {
		return ut
	}
	var ping []float64
	var urolig []int64
	hakk, bytter := 0, 0
	timer := map[int64][]float64{}
	for _, m := range mm {
		if m.A > 0 && !m.F {
			ping = append(ping, float64(m.A))
			timer[m.T/3600] = append(timer[m.T/3600], float64(m.A))
		}
		hakk, bytter = hakk+m.K, bytter+m.KS
		if (m.K > 0 || m.L >= 1 || m.O > 0) && !m.F {
			if n := len(urolig); n == 0 || m.T-urolig[n-1] > 180 {
				urolig = append(urolig, m.T)
			}
		}
	}
	if len(ping) == 0 {
		ut.Tekst = fmt.Sprintf("Programmet har målt i %s, men fikk ikke svar på pingen.", varselVarighet(len(mm)*60))
		return ut
	}
	if snitt := fastTakt(urolig); snitt > 0 {
		ut.Liste = append(ut.Liste, Monster{Tittel: fmt.Sprintf("Linja hakker omtrent hvert %d. minutt", snitt), Kort: "tidslinjekort",
			Tekst: fmt.Sprintf("Det skjedde %d ganger med nesten like lang tid mellom.", len(urolig)),
			Raad:  "En så fast takt kommer oftest av noe som går på klokke, for eksempel en sikkerhetskopi, et kamera eller en smartenhet."})
	}
	// Et bytte og sekundene rundt dekker tre av femten sekunder, så én av fem hakk havner der av seg selv.
	if hakk >= tidligTakt && binomHale(hakk, bytter, 0.2) < monsterSikre {
		ut.Liste = append(ut.Liste, Monster{Tittel: "Hakkene kommer når Starlink bytter satellitt", Kort: "satkort",
			Tekst: fmt.Sprintf("%d av %d korte hakk kom akkurat da.", bytter, hakk), Raad: "Det er normalt, og ikke noe du kan gjøre noe med."})
	}
	hindret, kjent := 0, 0
	for _, b := range bb {
		if b.S >= mm[0].T && b.K != "" && b.K != "lokal" {
			kjent++
			if b.K == "hindring" {
				hindret++
			}
		}
	}
	if hindret >= 3 && hindret*10 >= kjent*6 {
		ut.Liste = append(ut.Liste, Monster{Tittel: "Noe står i veien for antennen", Kort: "lokalkort",
			Tekst: fmt.Sprintf("%d av %d brudd med kjent årsak er hindring.", hindret, kjent), Raad: "Se på hindringskartet hvor det er sperret."})
	}
	var lav, hoy float64
	var lavT, hoyT int64
	for t, v := range timer {
		if len(v) < 45 {
			continue
		}
		p := median(v)
		if lav == 0 || p < lav || p == lav && t < lavT {
			lav, lavT = p, t
		}
		if p > hoy || p == hoy && t < hoyT {
			hoy, hoyT = p, t
		}
	}
	if lav > 0 && hoy >= lav*1.2 && hoy-lav >= 5 {
		kl := func(t int64) int { return time.Unix(t*3600, 0).In(sone).Hour() }
		ut.Liste = append(ut.Liste, Monster{Tittel: fmt.Sprintf("Pingen var høyest mellom kl. %02d og %02d", kl(hoyT), (kl(hoyT)+1)%24), Kort: "k-ping",
			Tekst: fmt.Sprintf("Midtverdien var %.0f ms da, mot %.0f ms i den beste timen.", hoy, lav)})
	}
	slices.Sort(ping)
	ut.Tekst = fmt.Sprintf("Pingen har stort sett ligget mellom %.0f og %.0f ms, og linja har hatt %s.",
		persentil(ping, 10), persentil(ping, 90), antallTekst(hakk, "kort hakk", "korte hakk"))
	return ut
}

func antallTekst(n int, en, flere string) string {
	switch n {
	case 0:
		return "ingen " + flere
	case 1:
		return "ett " + en
	}
	return fmt.Sprintf("%d %s", n, flere)
}

// fastTakt gir minuttene mellom hendelsene når de kommer med nesten lik avstand, ellers 0.
func fastTakt(tt []int64) int {
	if len(tt) < tidligTakt {
		return 0
	}
	var avstand []float64
	for i := 1; i < len(tt); i++ {
		avstand = append(avstand, float64(tt[i]-tt[i-1])/60)
	}
	midt := median(slices.Clone(avstand))
	if midt < 8 { // tettere enn dette er det bare en urolig linje
		return 0
	}
	like := 0
	for _, x := range avstand {
		if math.Abs(x-midt) <= max(1.5, midt*0.1) {
			like++
		}
	}
	if like < 4 || like*5 < len(avstand)*4 {
		return 0
	}
	return int(math.Round(midt))
}

// linjeNaa velger minuttene og bruddene som skal vises. Går trafikken en annen vei enn Starlink (VPN, mobildeling
// eller reserve) og Starlink nesten ikke er målt, vises linja som faktisk er i bruk. annen sier fra om det.
// Tallene for Starlink, og det som deles, røres ikke av dette.
func (l *Lager) linjeNaa(fra int64, minst int) (mm []Minutt, bb []Brudd, annen bool) {
	mm, bb = l.minutter(fra), l.alleBrudd(fra)
	if len(mm) >= minst {
		return mm, bb, false
	}
	if alle := l.alleMinutter(fra); len(alle) > 2*len(mm) {
		return alle, l.hvertBrudd(fra), true
	}
	return mm, bb, false
}
