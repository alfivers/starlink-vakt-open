package main

// Korte brudd i hendelsesloggen (0.9.7). Loggen ser etter hvert femte sekund, så et brudd på noen få sekunder kunne
// begynne og slutte imellom. Her hentes de fra lista over brudd. Kommer de tett, samles de på én linje, så en urolig
// linje ikke fyller hele loggen.

import (
	"fmt"
	"time"
)

const (
	kortVent   = 60      // sekunder: så lenge ventes det på flere før linja skrives
	kortSamle  = 15 * 60 // og så lenge når det nettopp har vært korte brudd
	kortNylig  = 30 * 60
	kortGrense = 30 // sekunder: lengre enn dette heter det ikke et kort brudd
)

type korteBrudd struct {
	sist  int64   // starten på det siste bruddet som er sett
	vent  []Brudd // brudd som ikke er skrevet ennå
	fra   int64   // når det første av dem ble sett
	meldt int64   // når det sist ble skrevet en linje
}

// steg tar imot bruddene etter k.sist. loggfoert er starten på det siste bruddet loggen alt har med. stille er sann
// rett etter dvale og nettbytte, der små utfall ikke sier noe om linja.
func (k *korteBrudd) steg(bb []Brudd, loggfoert, na int64, stille bool) *Hendelse {
	if k.sist > na { // klokka er stilt tilbake
		k.sist = na
	}
	for _, b := range bb {
		if b.S <= k.sist {
			continue
		}
		k.sist = b.S
		if stille || b.S == loggfoert {
			continue
		}
		if len(k.vent) == 0 {
			k.fra = na
		}
		k.vent = append(k.vent, b)
	}
	vent := int64(kortVent)
	if k.meldt != 0 && na-k.meldt < kortNylig {
		vent = kortSamle
	}
	if len(k.vent) == 0 || na >= k.fra && na-k.fra < vent {
		return nil
	}
	h := kortHendelse(k.vent)
	k.vent, k.meldt = nil, na
	return &h
}

func kortHendelse(bb []Brudd) Hendelse {
	sum, lengst, aarsak := 0, 0, kortAarsak(bb[0])
	for _, b := range bb {
		sum, lengst = sum+b.D, max(lengst, b.D)
		if kortAarsak(b) != aarsak {
			aarsak = ""
		}
	}
	h := Hendelse{T: bb[0].S, Gruppe: "brudd"}
	if len(bb) == 1 {
		h.Tittel = "Kort brudd"
		if lengst >= kortGrense {
			h.Tittel = "Brudd på linja"
		}
		h.Tekst = "Borte i " + varselVarighet(sum) + " fra kl. " + time.Unix(bb[0].S, 0).Format("15:04:05") + "."
	} else {
		siste := bb[len(bb)-1]
		h.Tittel = fmt.Sprintf("%d korte brudd", len(bb))
		if lengst >= kortGrense {
			h.Tittel = fmt.Sprintf("%d brudd på linja", len(bb))
		}
		h.Tekst = "Fra kl. " + kl(bb[0].S) + " til " + kl(siste.S+int64(siste.D)) + ", til sammen " + varselVarighet(sum) + ". Det lengste varte " + varselVarighet(lengst) + "."
	}
	if aarsak != "" {
		h.Tekst += " Årsak: " + aarsak + "."
	}
	return h
}

func kortAarsak(b Brudd) string {
	switch {
	case b.Plan:
		return "antennen oppdaterte seg"
	case b.Str == "hus":
		return "strømbrudd i huset"
	case b.Str != "":
		return "antennen mistet strømmen"
	}
	return varselAarsak[b.K]
}
