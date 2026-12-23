package main

// Småting fra 0.7.6: navnet på nettleseren til diagnosen og beskjeder fra redaktøren om priser og kampanjer.

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// nettleserNavn gjør Windows sin interne kode om til et navn. Ukjente koder vises som «annen».
func nettleserNavn(progID string) string {
	p := strings.ToLower(progID)
	for _, x := range [][2]string{{"msedge", "Edge"}, {"chrome", "Chrome"}, {"firefox", "Firefox"}, {"brave", "Brave"}, {"opera", "Opera"}, {"vivaldi", "Vivaldi"}, {"duckduckgo", "DuckDuckGo"}} {
		if strings.Contains(p, x[0]) {
			return x[1]
		}
	}
	if p == "" {
		return "ukjent"
	}
	return "annen"
}

var versjonForm = regexp.MustCompile(`^\d{1,3}\.\d{1,3}\.\d{1,3}$`)

// epostForm: en adresse det går an å svare til. Serveren sjekker den grundigere.
var epostForm = regexp.MustCompile(`^[^\s@]{1,64}@[^\s@]+\.[^\s@]{2,}$`)

// PrisNytt er en kort beskjed redaktøren har lagt ut om endrede priser eller kampanjer hos Starlink.
type PrisNytt struct {
	Dato  string `json:"dato"` // 2026-12-20
	Tekst string `json:"tekst"`
	Til   string `json:"til,omitempty"` // siste dag beskjeden vises. Tom = ingen frist
}

// tolkPrisNytt godtar bare en gyldig dato og en kort tekst. Lenken i oversikten er fast og kommer ikke herfra.
func tolkPrisNytt(b []byte) (PrisNytt, bool) {
	var p PrisNytt
	if json.Unmarshal(b, &p) != nil {
		return PrisNytt{}, false
	}
	p.Tekst = strings.TrimSpace(p.Tekst)
	if _, err := time.Parse("2006-01-02", p.Dato); err != nil || p.Tekst == "" || len(p.Tekst) > 400 {
		return PrisNytt{}, false
	}
	return p, true
}

// prisLokke henter beskjeden høyst én gang i døgnet. Ingenting sendes om brukeren.
func (a *App) prisLokke(ctx context.Context) {
	vent := 2 * time.Minute
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(vent):
		}
		vent = 24 * time.Hour
		if !a.godtatt() {
			vent = time.Hour
			continue
		}
		c, avbryt := context.WithTimeout(ctx, 20*time.Second)
		b, err := hent(c, nettsted+"/priser.json", 4<<10)
		avbryt()
		if err != nil {
			continue
		}
		if p, ok := tolkPrisNytt(b); ok {
			a.mu.Lock()
			a.prisNytt = &p
			a.mu.Unlock()
		}
	}
}
