package main

// Merknader til brudd: årsaken antennen har loggført i ettertid, og det brukeren selv har skrevet.
// De ligger i data/merknader.jsonl ved siden av bruddene. Brukerens egne ord sendes aldri.

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"
)

// Merknad hører til bruddet som startet S. Siste linje i fila for et brudd gjelder.
type Merknad struct {
	S    int64  `json:"s"`
	KD   string `json:"kd,omitempty"`   // årsakskode fra antennens bruddlogg
	Egen string `json:"egen,omitempty"` // brukerens valg
	Merk string `json:"merk,omitempty"` // brukerens egne ord
	// svaret på «Var det bare meg?»
	Andre *Andre `json:"andre,omitempty"`
}

// Valgene i oversikten må være de samme (web/app.js).
var egneValg = map[string]bool{"": true, "trakk": true, "omstart": true, "strom": true, "flyttet": true, "annet": true}

const merknadMaks = 200 // tegn

func (l *Lager) merknadFil() string { return filepath.Join(l.dir, "merknader.jsonl") }

func (l *Lager) lesMerknader() {
	l.merk = map[int64]Merknad{}
	lesLinjer(l.merknadFil(), func(b []byte) {
		var m Merknad
		if json.Unmarshal(b, &m) == nil && m.S > 0 {
			l.merk[m.S] = m
		}
	})
}

// medMerknad legger merknaden oppå bruddet. Antennens logg fyller bare ut når programmet ikke alt
// vet årsakskoden, og aldri når feilen lå i hjemmenettet. Kalles med låsen holdt.
func (l *Lager) medMerknad(b Brudd) Brudd {
	m, ok := l.merk[b.S]
	if !ok {
		return b
	}
	if g := aarsakGruppe(m.KD); g != "" && b.KD == "" && b.K != "lokal" {
		b.K, b.KD, b.Logg = g, m.KD, true
	}
	b.Egen, b.Merk = m.Egen, m.Merk
	if m.Andre != nil {
		b.Andre = m.Andre
	}
	return b
}

// merkFraAntennen kobler antennens bruddlogg til programmets brudd som overlapper i tid.
// Er det flere, vinner det lengste.
func (l *Lager) merkFraAntennen(ant []DishBrudd) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, b := range l.brudd {
		beste, lengde := "", float32(0)
		for _, a := range ant {
			if aarsakGruppe(a.KD) != "" && a.D > lengde && b.S <= a.S+int64(a.D)+bruddSlingre && a.S <= b.S+int64(b.D)+bruddSlingre {
				beste, lengde = a.KD, a.D
			}
		}
		m := l.merk[b.S]
		if beste == "" || m.KD == beste {
			continue
		}
		m.S, m.KD = b.S, beste
		l.merk[b.S] = m
		leggTilLinje(l.merknadFil(), m)
	}
}

// settEgen lagrer brukerens merknad. Gir false når bruddet ikke finnes eller valget er ukjent.
func (l *Lager) settEgen(s int64, egen, merk string) bool {
	if !egneValg[egen] {
		return false
	}
	merk = rensMerknad(merk)
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, b := range l.brudd {
		if b.S != s {
			continue
		}
		m := l.merk[s]
		m.S, m.Egen, m.Merk = s, egen, merk
		l.merk[s] = m
		leggTilLinje(l.merknadFil(), m)
		return true
	}
	return false
}

// rensMerknad gjør teksten til én linje og kutter den. Linjene i fila må få plass i leseren (4096 byte).
func rensMerknad(t string) string {
	t = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, t))
	if r := []rune(t); len(r) > merknadMaks {
		t = string(r[:merknadMaks])
	}
	return t
}

func (a *App) apiMerknad(w http.ResponseWriter, _ *http.Request, body []byte) {
	var in struct {
		S    int64  `json:"s"`
		Egen string `json:"egen"`
		Merk string `json:"merk"`
	}
	if json.Unmarshal(body, &in) != nil || !a.lager.settEgen(in.S, in.Egen, in.Merk) {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	glemHistorikk()
	svarJSON(w, map[string]any{"ok": true})
}
