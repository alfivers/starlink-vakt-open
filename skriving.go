package main

// Skånsom skriving (0.9.7). Et minnekort i en Raspberry Pi tåler et begrenset antall skrivinger. Ligger dataene på et
// minnekort, samles målingene opp og skrives i bolker, og de store filene skrives sjeldnere. Går strømmen, mangler de
// siste minuttene. Avsluttes programmet på vanlig måte, skrives alt først.

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"sync/atomic"
	"time"
)

const (
	kortMinutter = 10      // så mange minutter samles før de skrives
	kortVentMaks = 1440    // og så mange beholdes når disken er full eller skrivebeskyttet
	kortFilHver  = 30 * 60 // sekunder mellom hver gang en stor fil skrives på nytt
)

var paaKort atomic.Bool // dataene ligger på et minnekort

// skrivesNaa sier om en fil som ble skrevet ved sist, skal skrives nå.
func skrivesNaa(sist, na int64) bool {
	return !paaKort.Load() || sist == 0 || na < sist || na-sist >= kortFilHver
}

// skrivMinutt legger minuttet i dagfila, eller i bolken som venter.
func (l *Lager) skrivMinutt(m Minutt) {
	if !paaKort.Load() {
		leggTilLinje(l.dagFil(time.Unix(m.T, 0)), m)
		return
	}
	l.ventMu.Lock()
	l.vent = append(l.vent, m)
	full := len(l.vent) >= kortMinutter
	l.ventMu.Unlock()
	if full {
		l.skrivVentende()
	}
}

// skrivVentende skriver minuttene som venter. Kalles også før dagfilene leses.
func (l *Lager) skrivVentende() {
	l.ventMu.Lock()
	defer l.ventMu.Unlock()
	for len(l.vent) > 0 {
		p := l.dagFil(time.Unix(l.vent[0].T, 0))
		var b bytes.Buffer
		n := 0
		for n < len(l.vent) && l.dagFil(time.Unix(l.vent[n].T, 0)) == p {
			if x, err := json.Marshal(l.vent[n]); err == nil {
				b.Write(append(x, '\n'))
			}
			n++
		}
		if !leggTilBytes(p, b.Bytes()) { // behold minuttene og prøv igjen ved neste minutt
			l.vent = l.vent[max(0, len(l.vent)-kortVentMaks):]
			return
		}
		l.vent = l.vent[n:]
	}
	l.vent = nil
}

// skrivAlt skriver det som venter, når programmet eller maskinen slås av.
func (a *App) skrivAlt() {
	skrivLinjeKo()
	a.lager.skrivVentende()
	forbruket.skriv()
	stromen.skriv()
	innsikt.skriv()
}

func (f *Forbruk) skriv() {
	f.mu.Lock()
	b := f.tilFil(0)
	f.mu.Unlock()
	if b != nil {
		skrivTrygt(f.fil, b)
	}
}

// tilFil gir innholdet når det er på tide å skrive fila, ellers nil. Kalles med låsen holdt. na = 0: skriv uansett.
func (f *Forbruk) tilFil(na int64) []byte {
	if f.fil == "" || len(f.Dager) == 0 || na != 0 && !skrivesNaa(f.lagret, na) {
		return nil
	}
	b, err := json.Marshal(f)
	if err != nil {
		return nil
	}
	f.lagret = na
	return b
}

func (s *Strom) skriv() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.Dager) > 0 {
		s.lagre()
	}
}

func (x *Innsikt) skriv() {
	x.mu.Lock()
	defer x.mu.Unlock()
	if len(x.Gps) > 0 {
		x.lagre()
	}
}

// ---------- Hendelsesloggen ----------

const (
	hendelseNyFil = "hendelser-nye.jsonl" // hendelsene siden hele loggen sist ble skrevet, én per linje
	hendelseNye   = 200                   // så mange linjer samles der før hele loggen skrives på nytt
)

func (g *Logg) nyFil() string { return filepath.Join(filepath.Dir(g.fil), hendelseNyFil) }
