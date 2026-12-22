package main

// Undersøkelsen, 0.9.1: det programmet har lært å måle siden 0.8.5. Alt vises i rapporten før den sendes, og går
// gjennom den samme rensingen (rensUndersok). Hendelsene tas bare med når teksten er en av programmets egne faste
// overskrifter, så enhetsnavn og brukerens egne ord aldri følger med.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	undersokHendMaks = 40 // hendelser i rapporten
	undersokWifiMin  = 30 // minutter som må til på hver side før svakt og godt Wi-Fi sammenlignes
)

// undersokMer legger på Wi-Fi gjennom døgnet, hakk, vanlig ping, Starlink-ruteren, hendelsene og jorda rundt.
func undersokMer(s *undersokSkriver, mm, mm28 []Minutt, r *Srut, hh []Hendelse, t int64, starlink bool) {
	undersokHakk(s, mm, mm28)
	undersokWifiDogn(s, mm)
	if starlink {
		s.hode("STARLINK-RUTEREN")
		if r == nil || t-r.Tid > 3600 {
			s.l("Starlink-ruteren: ikke lest.")
			s.mangl("tall fra Starlink-ruteren (brukeren har kanskje egen ruter)")
		} else {
			undersokRuter(s, r)
		}
	}
	undersokHendelser(s, hh, t)
	siste, n, steder := jordaLogg.tall()
	s.hode("PING JORDA RUNDT")
	if siste == nil {
		s.l("Ikke målt.")
		return
	}
	via := "samme linje som ellers"
	if siste.AL {
		via = "en annen vei enn Starlink"
	}
	s.l("Sist målt %s, over %s. Målt %d ganger.", uTid(siste.T), via, n)
	for _, reg := range regioner {
		if x, ok := steder[reg.ID]; ok {
			s.l("  %s: sist %s ms, vanligvis %s ms, best %s ms", reg.Navn, uN(x.Sist, 0), uN(x.Midt, 0), uN(x.Best, 0))
		}
	}
}

func undersokHakk(s *undersokSkriver, mm, mm28 []Minutt) {
	s.hode("HAKK, TOPPER OG HVA SOM ER VANLIG")
	if len(mm) == 0 {
		s.l("Ingen målinger det siste døgnet.")
		return
	}
	var hakk, bytte, sene int
	var la, lb float64
	var topp Minutt
	var dns, tls []float64
	for _, m := range mm {
		hakk, bytte, sene = hakk+m.K, bytte+m.KS, sene+m.S
		la, lb = la+float64(m.LA), lb+float64(m.LB)
		if m.Mx > topp.Mx {
			topp = m
		}
		if m.D > 0 {
			dns = append(dns, float64(m.D))
		}
		if m.TL > 0 {
			tls = append(tls, float64(m.TL))
		}
	}
	n := float64(len(mm))
	s.l("Korte hakk siste døgn: %d, av dem %d da Starlink bytter satellitt. Svar som kom for sent: %d.", hakk, bytte, sene)
	s.l("Pakketap mot hvert mål: Cloudflare %s %%, Google %s %%. Er bare det ene høyt, ligger feilen trolig ikke på linja.", uN(la/n, 2), uN(lb/n, 2))
	if topp.Mx > 0 {
		s.l("Tregeste enkeltping: %s ms, %s.", uN(float64(topp.Mx), 0), uTid(topp.T))
	}
	if len(dns) > 0 && len(tls) > 0 {
		s.l("Gjennom døgnet (median): navneoppslag %s ms, kryptert tilkobling til vg.no %s ms.", uN(median(dns), 0), uN(median(tls), 0))
	}
	var alle, kveld, natt []float64
	for _, m := range mm28 {
		if m.A <= 0 || m.F || m.AL {
			continue
		}
		alle = append(alle, float64(m.A))
		switch h := time.Unix(m.T, 0).Hour(); {
		case h >= 18 && h < 23:
			kveld = append(kveld, float64(m.A))
		case h < 6:
			natt = append(natt, float64(m.A))
		}
	}
	if len(alle) > 0 {
		s.l("Vanlig ping siste 28 dager: %s ms (%d minutter).", uN(median(alle), 0), len(alle))
	}
	if len(kveld) >= 60 && len(natt) >= 60 {
		s.l("Kveld (kl. 18–23): %s ms. Natt (kl. 0–6): %s ms.", uN(median(kveld), 0), uN(median(natt), 0))
	}
}

// undersokWifiDogn viser signalet over tid, og om linja er dårligere de minuttene Wi-Fi er svakt.
func undersokWifiDogn(s *undersokSkriver, mm []Minutt) {
	s.hode("WI-FI GJENNOM DØGNET")
	type sum struct {
		n       int
		tap     float64
		ping, r []float64
	}
	var signal, fart []float64
	var svak, god sum
	var treg int
	perTime := map[int64][]float64{}
	for _, m := range mm {
		if m.WS <= 0 {
			continue
		}
		signal = append(signal, float64(m.WS))
		perTime[m.T-m.T%3600] = append(perTime[m.T-m.T%3600], float64(m.WS))
		if m.WF > 0 {
			fart = append(fart, float64(m.WF))
			if m.WF < 100 {
				treg++
			}
		}
		x := &god
		if m.WS < 50 {
			x = &svak
		} else if m.WS < 70 {
			continue
		}
		x.n++
		x.tap += float64(m.L)
		if m.A > 0 && !m.F {
			x.ping = append(x.ping, float64(m.A))
		}
		if m.R > 0 {
			x.r = append(x.r, float64(m.R))
		}
	}
	if len(signal) == 0 {
		s.l("Ikke målt. Maskinen går på kabel, eller signalet kan ikke leses.")
		return
	}
	sort.Float64s(signal)
	s.l("Målt i %d minutter. Signal: %s %% (median), lavest %s %%, høyest %s %%. Under 50 %% i %d minutter.", len(signal), uN(median(signal), 0), uN(signal[0], 0), uN(signal[len(signal)-1], 0), svak.n)
	if len(fart) > 0 {
		s.l("Koblingen til ruteren: %s Mbit/s (median). Under 100 Mbit/s i %d minutter.", uN(median(fart), 0), treg)
	}
	timene := make([]int64, 0, len(perTime))
	for k := range perTime {
		timene = append(timene, k)
	}
	sort.Slice(timene, func(i, j int) bool { return timene[i] < timene[j] })
	var deler []string
	for _, k := range timene {
		deler = append(deler, fmt.Sprintf("kl. %02d %s %%", time.Unix(k, 0).Hour(), uN(median(perTime[k]), 0)))
	}
	s.l("Time for time: %s.", strings.Join(deler, ", "))
	if svak.n >= undersokWifiMin && god.n >= undersokWifiMin {
		for _, x := range []struct {
			navn string
			v    *sum
		}{{"svakt (under 50 %)", &svak}, {"godt (70 % eller mer)", &god}} {
			linje := fmt.Sprintf("  Når signalet er %s: pakketap %s %%", x.navn, uN(x.v.tap/float64(x.v.n), 2))
			if len(x.v.ping) > 0 {
				linje += ", ping " + uN(median(x.v.ping), 0) + " ms"
			}
			if len(x.v.r) > 0 {
				linje += ", ruteren " + uN(median(x.v.r), 1) + " ms"
			}
			s.l("%s", linje)
		}
	}
}

func undersokRuter(s *undersokSkriver, r *Srut) {
	s.l("Lest %s.", uTid(r.Tid))
	for _, x := range []struct {
		navn string
		h    *Hopp
	}{{"antennen", r.Antenne}, {"Starlink-punktet", r.Punkt}, {"Starlink-punktet (IPv6)", r.Punkt6}, {"internett", r.Nett}} {
		if x.h != nil {
			s.l("  Fra ruteren til %s: %s ms, tap %s %% nå og %s %% siste fem minutter", x.navn, uN(float64(x.h.Ms), 1), uN(float64(x.h.Tap), 1), uN(float64(x.h.Tap5), 1))
		}
	}
	for _, x := range []struct {
		navn string
		b    *Baand
	}{{"2,4 GHz", r.B24}, {"5 GHz", r.B5}} {
		if x.b != nil {
			s.l("  Wi-Fi-kanalen på %s: opptatt %s %% av tiden, av det naboer %s %% og ruteren selv %s %%", x.navn, uN(float64(x.b.Opptatt), 0), uN(float64(x.b.Naboer), 0), uN(float64(x.b.Eget), 0))
		}
	}
	for _, x := range r.Tap {
		s.l("  Tap siste time mot %s: %s %% i snitt, %s %% det verste minuttet", x.Navn, uN(float64(x.Snitt), 1), uN(float64(x.Verst), 1))
	}
	if r.UtenNet {
		s.l("Ruteren melder at den er uten nett.")
	}
	if r.IPSek > 0 {
		s.l("Den offentlige adressen har vært den samme i %s.", uLenge(int64(r.IPSek)))
	}
	if len(r.Varsler) == 0 {
		s.l("Varsler fra ruteren: ingen.")
	}
	for _, v := range r.Varsler {
		s.l("Varsel fra ruteren: %s", v)
	}
}

// undersokHendelser tar bare med hendelser fra antennen og ruteren, med overskriften programmet selv har laget.
func undersokHendelser(s *undersokSkriver, hh []Hendelse, t int64) {
	s.hode("HENDELSER FRA ANTENNEN OG RUTEREN, SISTE 7 DAGER")
	var med []Hendelse
	for _, h := range hh {
		if h.T >= t-7*86400 && h.Slag != "" && h.Gruppe == "antenne" && kjentSlag(h.Slag) {
			med = append(med, h)
		}
	}
	if len(med) == 0 {
		s.l("Ingen.")
		return
	}
	sort.SliceStable(med, func(i, j int) bool { return med[i].T > med[j].T })
	for i, h := range med {
		if i == undersokHendMaks {
			s.l("  … og %d eldre", len(med)-i)
			break
		}
		s.l("  %s: %s", uTid(h.T), uRen(h.Tittel, 120))
	}
}

func kjentSlag(slag string) bool {
	if nr, ok := strings.CutPrefix(slag, "sl_"); ok {
		n, err := strconv.Atoi(nr)
		_, kjent := uxTekst[n]
		return err == nil && kjent
	}
	_, ok := hendelseRaad[slag]
	return ok
}
