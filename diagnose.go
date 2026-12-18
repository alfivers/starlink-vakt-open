package main

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Diagnosen: en kort tekst brukeren selv kan kopiere og lime inn til Starlink-support, i et forum eller i en
// melding. Ingenting sendes noe sted herfra. Teksten har verken enhets-ID, ruteradresse eller andre personlige ting.

// hjemmeVurdering ser på den siste timen og sier fra hvis hjemmenettet (WiFi eller ruter) ser ut til å være det
// svakeste leddet: ruteren svarer tregt eller taper pinger mens internett ellers er friskt.
func (a *App) hjemmeVurdering(t int64) (tittel, tekst string) {
	mm := a.lager.minutter(t - 3600)
	var rm []float64
	var rtap, itap float64
	var rn, in int
	for _, m := range mm {
		if m.RN {
			if m.R > 0 {
				rm = append(rm, float64(m.R))
			}
			rtap += float64(m.RL)
			rn++
		}
		itap += float64(m.L)
		in++
	}
	if rn < 10 || in < 10 {
		return "", "" // for lite å gå på
	}
	med, rt, it := median(rm), rtap/float64(rn), itap/float64(in)
	lok := a.lokal.status()
	svakt := lok.Wifi != nil && lok.Wifi.Signal > 0 && lok.Wifi.Signal < 40
	switch {
	case rt >= 2 && it < 1:
		return "Hjemmenettet ser ut til å være det svake leddet",
			fmt.Sprintf("Ruteren tapte %.1f %% av pingene den siste timen, mens internett tapte %.1f %%. Det peker på WiFi, kabel eller ruter hjemme, ikke på antennen eller Starlink.", rt, it)
	case med > 20 && it < 1:
		return "Hjemmenettet svarer tregt",
			fmt.Sprintf("Ruteren svarer i snitt på %.0f ms den siste timen (vanlig er under 5 ms på kabel og under 15 ms på WiFi). Prøv kabel, eller flytt deg nærmere ruteren.", med)
	case svakt:
		return "Svakt WiFi-signal", fmt.Sprintf("WiFi-signalet er %d %%. Under 40 %% gir ofte hakking, selv når Starlink er i orden.", lok.Wifi.Signal)
	}
	return "", ""
}

// vurdering gir en setning om hvor feilen sannsynligvis ligger, ut fra den siste timen. Det er en pekepinn, ikke en fasit.
func (a *App) vurdering(t int64) string {
	mm := a.lager.minutter(t - 3600)
	var brudd, n int
	var rl, pd, ind, hind float64
	var rn, dn int
	for _, m := range mm {
		n++
		brudd += m.O
		ind += float64(m.L)
		if m.RN {
			rl += float64(m.RL)
			rn++
		}
		if m.DN {
			pd += float64(m.PD)
			hind += float64(m.H)
			dn++
		}
	}
	if n < 10 {
		return "For lite data ennå til å si noe (trenger minst ti minutter)."
	}
	if brudd == 0 && ind/float64(n) < 1 {
		return "Ingen brudd og lite pakketap den siste timen. Linja ser frisk ut."
	}
	if rn > 0 && rl/float64(rn) >= 2 {
		return "Mest sannsynlig hjemme: ruteren taper pinger (WiFi, kabel eller ruter)."
	}
	if dn > 0 && hind/float64(dn) >= 3 {
		return "Mest sannsynlig hindring i sikten: antennen melder at noe skygger for himmelen."
	}
	if dn > 0 && pd/float64(dn) >= 2 {
		return "Mest sannsynlig hos Starlink: antennens egen ping til Starlink-punktet taper."
	}
	if brudd > 0 || ind/float64(n) >= 1 {
		return "Hjemmenettet og antennen ser friske ut, men internett taper pinger: sannsynligvis ute på nettet eller hos Starlink."
	}
	return "Uavklart."
}

func (a *App) diagnoseTekst() string {
	t := time.Now().Unix()
	a.mu.Lock()
	nett := a.cfg.Nett
	a.mu.Unlock()
	naa := a.maal.naa()
	lok := a.lokal.status()
	mm := a.lager.minutter(t - 86400)
	bb := a.lager.alleBrudd(t - 86400)
	var l strings.Builder
	fmt.Fprintf(&l, "Starlink-vakt %s (%s), %s\n", versjon, osNavn(), time.Now().Format("2006-01-02 15:04"))
	fmt.Fprintf(&l, "Nett: %s\n", nett)
	l.WriteString("Vurdering siste time: " + a.vurdering(t) + "\n")
	if tt, tx := a.hjemmeVurdering(t); tt != "" {
		l.WriteString(tt + ": " + tx + "\n")
	}
	var tot, sek int
	var a1, b1, jit, tap []float64
	for _, m := range mm {
		sek += m.O
		if m.A > 0 {
			a1 = append(a1, float64(m.A))
		}
		if m.B > 0 {
			b1 = append(b1, float64(m.B))
		}
		jit = append(jit, float64(m.J))
		tap = append(tap, float64(m.L))
		tot++
	}
	fmt.Fprintf(&l, "\nSiste 24 timer (%d målte minutter):\n", tot)
	fmt.Fprintf(&l, "- Ping 1.1.1.1: median %.0f ms, 8.8.8.8: median %.0f ms\n", median(a1), median(b1))
	fmt.Fprintf(&l, "- Jitter: median %.1f ms. Pakketap: snitt %.2f %%\n", median(jit), snitt(tap))
	fmt.Fprintf(&l, "- Brudd: %d stk, til sammen %d sekunder\n", len(bb), sek)
	sort.Slice(bb, func(i, j int) bool { return bb[i].D > bb[j].D })
	for i, b := range bb {
		if i >= 5 {
			break
		}
		fmt.Fprintf(&l, "  • %s, %d sekunder, årsak: %s\n", time.Unix(b.S, 0).Format("02.01. 15:04"), b.D, aarsakNorsk(b.K))
	}
	if lok.Paa {
		fmt.Fprintf(&l, "\nNå: ruter %.0f ms", lok.RuterMs)
		if lok.Wifi != nil {
			fmt.Fprintf(&l, ", WiFi-signal %d %% (%s)", lok.Wifi.Signal, lok.Wifi.Baand)
		}
		l.WriteString("\n")
		if d := lok.Dish; d != nil {
			fmt.Fprintf(&l, "Antennen melder: hindring %.1f %%, ping til Starlink-punktet %.0f ms, tap %.1f %%, programvare %s\n", d.Hindring, d.PopPing, d.PopTap, d.Sw)
			if len(d.Varsler) > 0 {
				l.WriteString("Varsler fra antennen: " + strings.Join(d.Varsler, ", ") + "\n")
			}
		}
	}
	if naa.Brudd {
		l.WriteString("Brudd pågår akkurat nå.\n")
	}
	l.WriteString("\nMålt med Starlink-vakt (åpen kildekode). Tallene er fra min egen maskin.\n")
	return l.String()
}

func snitt(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var s float64
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func aarsakNorsk(k string) string {
	switch k {
	case "hindring":
		return "hindring i sikten"
	case "nett":
		return "antennen fant ikke nett eller satellitt"
	case "antenne":
		return "antennen selv (omstart eller oppdatering)"
	case "lokal":
		return "hjemmenettet (før ruteren)"
	case "ute":
		return "utenfor ruteren"
	}
	return "ukjent"
}

func (a *App) apiDiagnose(w http.ResponseWriter, r *http.Request) {
	svarJSON(w, map[string]any{"ok": true, "tekst": a.diagnoseTekst()})
}
