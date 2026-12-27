package main

// 0.7.0: oppetid per dag, om antennen varmer, hindring som øker, og ny IP-adresse eller nytt Starlink-punkt.
// Alt regnes ut og lagres på maskinen. Ingenting av dette sendes til starlink.iversenonline.no.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Dag er ett døgn i oppetidsstripa.
type Dag struct {
	D     string  `json:"d"`     // 2026-12-19
	Min   int     `json:"min"`   // minutter med måling
	Brudd int     `json:"brudd"` // sekunder uten nett
	Tap   float32 `json:"tap"`   // pakketap i prosent
}

// dager summerer minuttene per dag. Sekundene uten nett tas fra minuttene, som i Historikk, så et brudd over midnatt
// deles riktig på de to dagene.
func dager(mm []Minutt) []Dag {
	var ut []Dag
	plass := map[string]int{}
	finn := func(t int64) *Dag {
		d := time.Unix(t, 0).Format("2006-01-02")
		i, ok := plass[d]
		if !ok {
			i = len(ut)
			plass[d] = i
			ut = append(ut, Dag{D: d})
		}
		return &ut[i]
	}
	for _, m := range mm {
		d := finn(m.T)
		d.Min++
		d.Brudd += m.O
		d.Tap += (m.L - d.Tap) / float32(d.Min) // løpende snitt
	}
	return ut
}

// varmer sier om antennen melder at den smelter snø akkurat nå.
func (l *Lokal) varmer() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.dish == nil {
		return false
	}
	for _, v := range l.dish.Varsler {
		if v == "is_heating" {
			return true
		}
	}
	return false
}

// hindringOker sammenligner sikten det siste døgnet med uka før. H er andelen av tiden sikten er hindret.
// Gir en tom tekst når det ikke er noe å melde.
func hindringOker(mm []Minutt, na int64) string {
	var ny, gml []float64
	for _, m := range mm {
		if !m.DN {
			continue
		}
		switch {
		case m.T >= na-86400:
			ny = append(ny, float64(m.H))
		case m.T >= na-8*86400:
			gml = append(gml, float64(m.H))
		}
	}
	if len(ny) < 360 || len(gml) < 1440 { // seks timer nå og ett døgn før: ellers vet vi ikke nok
		return ""
	}
	n, g := median(ny), median(gml)
	if n < 1 || n < g*2 || n-g < 0.5 {
		return ""
	}
	return strings.Replace(fmt.Sprintf("Sikten er hindret %.1f %% av tiden det siste døgnet, mot %.1f %% uka før. Sjekk om snø, is eller greiner har kommet i veien.", n, g), ".", ",", 2)
}

// nettID er det vi husker for å kunne si fra når noe er byttet. IP-adressen lagres bare som kontrollsum.
type nettID struct {
	IP   string `json:"ip,omitempty"`
	Pop  string `json:"pop,omitempty"`
	SL   bool   `json:"sl,omitempty"`   // linja har gått ut via Starlink fra denne maskinen
	Nett string `json:"nett,omitempty"` // maskinens adresse på nettet der linja sist var bekreftet som Starlink. Blir på maskinen
}

func ipSum(ip string) string {
	s := sha256.Sum256([]byte("vakt-ip|" + ip))
	return hex.EncodeToString(s[:12])
}

// tolkTrace henter «ip=» ut av svaret fra Cloudflare.
func tolkTrace(b []byte) string {
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "ip="); ok && net.ParseIP(v) != nil {
			return v
		}
	}
	return ""
}

// byttet oppdaterer det som er husket, og gir varslene som følger av det nye. Tom verdi = vet ikke.
func byttet(f *nettID, ip, pop, popNavn string) []Varsel {
	var ut []Varsel
	if ip != "" {
		if s := ipSum(ip); f.IP != s {
			if f.IP != "" {
				ut = append(ut, Varsel{Type: "ny_ip", Tittel: "Ny offentlig IP-adresse", Tekst: "Linja har fått en ny adresse ut mot internett. Det er vanlig, men kan forklare at fjerntilgang eller innlogginger oppfører seg annerledes.", Kort: "k-ping"})
			}
			f.IP = s
		}
	}
	if pop != "" && f.Pop != pop {
		if f.Pop != "" {
			navn := popNavn
			if navn == "" {
				navn = pop
			}
			ut = append(ut, Varsel{Type: "ny_punkt", Tittel: "Nytt Starlink-punkt", Tekst: "Linja går nå ut på nettet via " + navn + ". Det kan gi en annen ping enn før.", Kort: "k-ping"})
		}
		f.Pop = pop
	}
	return ut
}

// nettLokke spør Cloudflare én gang i timen, etter brudd og når maskinen bytter nett, om hvilke adresser linja har ut mot internett.
func (a *App) nettLokke(ctx context.Context) {
	fil := filepath.Join(a.dir, "nettid.json")
	var f nettID
	if b, err := os.ReadFile(fil); err == nil && len(b) < 4096 {
		json.Unmarshal(b, &f)
	}
	var sist int64
	fant := false
	var vakt nettVakt
	forrigeNett := ""
	rask := 0 // forsøk som er igjen rett etter et nettbytte, før det blir to minutter mellom hvert
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		na := time.Now().Unix()
		merke := nettMerke()
		if vakt.steg(merke, na) {
			settMinIP(minIP{T: na, Venter: true}) // vis aldri adressen fra det forrige nettet
			sist, fant, rask = 0, false, 6
		}
		if merke != "" && merke != forrigeNett {
			wifiEndret.Store(forrigeNett != "") // ikke etter dvale på samme nett: da har maskinen nok å gjøre
			forrigeNett = merke
		}
		linjeUkjent.Store(f.SL && f.Nett != "" && merke != "" && !(merke == f.Nett || sammeNett(net.ParseIP(merke), net.ParseIP(f.Nett))) && !fant && a.paaStarlink())
		if !a.godtatt() || maalPause.Load() || !harNett() {
			continue
		}
		if rask > 0 && !fant && na-sist >= 10 {
			sist = 0
			rask--
		}
		reserve, _ := reserven.naa()
		oftere := na-sist >= 300 && reserve || na-sist >= 60 && !reserve && a.mistenkerReserve(na)
		if !oftere && !skalSpoerreIP(na, sist, fant, a.lager.alleBrudd(na-7200)) {
			continue
		}
		adr := spoerMinIP(ctx)
		vakt.sist = time.Now().Unix() // oppslaget kan ta tid, og er ikke dvale
		if nettMerke() != merke {     // nettet ble byttet mens vi spurte: svaret kan gjelde det forrige
			continue
		}
		if adr.V4 == "" && adr.V6 == "" && rask > 0 {
			adr.Venter = true
		}
		settMinIP(adr)
		ip, forr := adr.V4, f
		if a.paaStarlink() {
			hva := linjaNaa(ctx, ip, f.SL, a.antenneNede(na))
			f.SL = f.SL || hva == "sl"
			if hva == "sl" {
				f.Nett = merke
			}
			a.vurderReserve(hva, time.Now().Unix())
			if hva == "annen" {
				ip = "" // reservelinja er meldt alt: ikke si fra om ny adresse også
			}
		} else {
			reserven.sett("sl", na)
		}
		sist, fant = time.Now().Unix(), adr.V4 != "" || adr.V6 != ""
		if fant {
			linjeUkjent.Store(false) // nå vet vi hvilken linje det er
		}
		vakt.sist = sist
		var pop, navn string
		a.mu.Lock()
		if a.status.Pop != nil {
			pop, navn = a.status.Pop.Kode, a.status.Pop.Navn
		}
		a.mu.Unlock()
		for _, v := range byttet(&f, ip, pop, navn) {
			t := time.Now().Unix()
			v.Kort = hendelseKort(t)
			a.loggMedTall(Hendelse{T: t, Gruppe: "nett", Tittel: v.Tittel, Tekst: v.Tekst, Slag: v.Type})
			a.meld(v)
		}
		if f != forr {
			if b, err := json.Marshal(f); err == nil {
				skrivTrygt(fil, b)
			}
		}
	}
}

// KlokkeTime er linja på ett klokkeslett, samlet over flere uker.
type KlokkeTime struct {
	Ping float32 `json:"ping"`
	Jit  float32 `json:"jitter"`
	Tap  float32 `json:"tap"`
	N    int     `json:"n"` // minutter målt
}

// dogntimer gir median ping og snittet av jitter og tap for hvert klokkeslett.
func dogntimer(mm []Minutt) [24]KlokkeTime {
	var ut [24]KlokkeTime
	var ping [24][]float64
	var jit, tap [24]float64
	for _, m := range mm {
		h := time.Unix(m.T, 0).Hour()
		if m.A > 0 {
			ping[h] = append(ping[h], float64(m.A))
		}
		jit[h] += float64(m.J)
		tap[h] += float64(m.L)
		ut[h].N++
	}
	for h := range ut {
		if ut[h].N > 0 {
			ut[h].Ping = float32(median(ping[h]))
			ut[h].Jit, ut[h].Tap = float32(jit[h]/float64(ut[h].N)), float32(tap[h]/float64(ut[h].N))
		}
	}
	return ut
}
