package main

// 0.9.11: helsesjekk av selve målingene. Slutter ruteren, antennen eller navnetjeneren å gi tall, ser det ellers ut som
// om alt er i orden. En måling regnes som stoppet bare når den har virket jevnt det siste døgnet og nå har vært borte i et
// kvarter der linja ellers svarte. Det som aldri har virket hos deg, mases det ikke om.

import (
	"context"
	"time"
)

const (
	helseNaa  = 15 // minutter uten tall før vi sier fra
	helseFor  = 60 // minutter som må være målt før det
	helseAndl = 80 // prosent av dem som må ha hatt tallet
)

type maalerHelse struct {
	Navn string `json:"navn"`
	Raad string `json:"raad"`
}

var helseKilder = []struct {
	navn, raad string
	har        func(Minutt) bool
}{
	{"Ruteren", "Ruteren svarer ikke lenger på ping. Er den byttet, eller har maskinen fått en annen vei ut? Se adressen under Innstillinger.", func(m Minutt) bool { return m.RN && m.R > 0 }},
	{"Antennen", "Antennen svarer ikke lenger på hjemmenettet, men linja virker. Er ruteren byttet, eller går maskinen på et annet nett?", func(m Minutt) bool { return m.DN }},
	{"Navneoppslag", "Navnetjeneren svarer ikke. Da åpner nettsider tregt eller ikke i det hele tatt. Prøv å starte ruteren på nytt.", func(m Minutt) bool { return m.D > 0 }},
}

// helseSjekk gir målingene som har stoppet. mm er minuttene det siste døgnet, eldste først.
func helseSjekk(mm []Minutt) []maalerHelse {
	var ok []Minutt // bare minutter der linja virket: under et brudd er det ikke målingen det er noe galt med
	for _, m := range mm {
		if m.N > 0 && m.O == 0 && !m.AL && (m.A > 0 || m.B > 0) {
			ok = append(ok, m)
		}
	}
	if len(ok) < helseNaa+helseFor {
		return nil
	}
	naa, for_ := ok[len(ok)-helseNaa:], ok[:len(ok)-helseNaa]
	if naa[len(naa)-1].T-naa[0].T > 2*helseNaa*60 {
		return nil // maskinen har vært av imellom: vent til det er målt et helt kvarter
	}
	var ut []maalerHelse
	for _, k := range helseKilder {
		n := 0
		for _, m := range for_ {
			if k.har(m) {
				n++
			}
		}
		borte := n*100 >= len(for_)*helseAndl
		for _, m := range naa {
			borte = borte && !k.har(m)
		}
		if borte {
			ut = append(ut, maalerHelse{k.navn, k.raad})
		}
	}
	return ut
}

func (a *App) helseLokke(ctx context.Context) {
	meldt := map[string]bool{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
		na := time.Now().Unix()
		a.mu.Lock()
		lokalAv := a.cfg.LokalAv
		a.mu.Unlock()
		var nye []maalerHelse
		if mm := a.lager.minutter(na - 86400); !maalPause.Load() && len(mm) > 0 && na-mm[len(mm)-1].T < 300 {
			for _, h := range helseSjekk(mm) {
				if !lokalAv || h.Navn == "Navneoppslag" {
					nye = append(nye, h)
				}
			}
		}
		er := map[string]bool{}
		for _, h := range nye {
			er[h.Navn] = true
			if !meldt[h.Navn] {
				hendelser.legg(Hendelse{T: na, Gruppe: "program", Tittel: h.Navn + " gir ikke tall lenger", Tekst: h.Raad})
			}
		}
		meldt = er
		a.mu.Lock()
		a.status.Helse = nye
		a.mu.Unlock()
	}
}

// Dekning er hvor mye av den siste uka som faktisk er målt. En PC som er på om kvelden, sier ikke noe om natta.
type Dekning struct {
	Timer int `json:"timer"` // målt
	Av    int `json:"av"`    // siden programmet kom på maskinen, høyst en uke
}

func dekningFor(mm []Minutt, t int64) *Dekning {
	n, forste := 0, int64(0)
	for _, m := range mm {
		if m.T < t-7*86400 || m.N == 0 {
			continue
		}
		if forste == 0 {
			forste = m.T
		}
		n++
	}
	if n == 0 {
		return nil
	}
	av := int((t - forste + 1800) / 3600)
	return &Dekning{Timer: min((n+30)/60, max(av, 1)), Av: max(av, 1)}
}

// siFraLukket: skal vi si at programmet kjører videre når vinduet er lukket?
func siFraLukket(varselAv bool, antall int, sist, na int64) bool {
	return !varselAv && antall < 3 && (sist == 0 || sist > na || na-sist >= 86400)
}
