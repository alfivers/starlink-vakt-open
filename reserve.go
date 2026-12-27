package main

// Reservelinje (0.8.1): går trafikken et øyeblikk ut et annet sted enn Starlink (4G/5G-reserve i ruteren, mobildeling
// eller VPN), merkes minuttene, så de ikke blandes med tallene for Starlink. De vises i grafen, men telles ikke med i
// snitt, oppetid eller det som deles.

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const reserveMaks = 7 * 86400 // varer det lenger enn dette, er det trolig den vanlige linja, og ikke en reserve

type reserveVakt struct {
	mu  sync.Mutex
	paa bool
	fra int64
	av  bool // varte for lenge: regnes som vanlig linje til Starlink er sett igjen
}

var reserven reserveVakt

func (r *reserveVakt) naa() (paa bool, fra int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.paa, r.fra
}

// sett tar imot en ny vurdering: «sl», «annen» eller tom (vet ikke). Svaret sier om tilstanden endret seg.
func (r *reserveVakt) sett(hva string, na int64) (endret bool, varte int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case hva == "sl":
		r.av = false
		if r.paa {
			r.paa = false
			return true, na - r.fra
		}
	case hva == "annen" && !r.paa && !r.av:
		r.paa, r.fra = true, na
		return true, 0
	}
	if r.paa && na-r.fra > reserveMaks {
		r.paa, r.av = false, true
	}
	return false, 0
}

// klassifiserLinje avgjør hvem som har adressen linja går ut med. navn er det adressen heter i DNS, mangler er sann når
// den ikke har noe navn. Uten navn holder det ikke alene: da må antennen også ha sagt at den er uten nett. Har vi
// aldri sett Starlink på denne maskinen, sies ingenting.
func klassifiserLinje(navn []string, mangler, settSL, antenneNede bool) string {
	for _, n := range navn {
		if n = strings.ToLower(n); strings.Contains(n, "starlink") || strings.Contains(n, "spacex") {
			return "sl"
		}
	}
	if settSL && (len(navn) > 0 || mangler && antenneNede) {
		return "annen"
	}
	return ""
}

// linjaNaa slår opp navnet på adressen i den vanlige navnetjeneren. Adressen sendes ikke noe annet sted.
func linjaNaa(ctx context.Context, ip string, settSL, antenneNede bool) string {
	if ip == "" {
		return ""
	}
	c, stopp := context.WithTimeout(ctx, 5*time.Second)
	defer stopp()
	navn, err := net.DefaultResolver.LookupAddr(c, ip)
	var d *net.DNSError
	return klassifiserLinje(navn, errors.As(err, &d) && d.IsNotFound, settSL, antenneNede)
}

// antenneNede er sann når antennen nettopp har sagt at den er uten nett.
func (a *App) antenneNede(na int64) bool {
	d := a.lokal.status().Dish
	return d != nil && na-d.Tid < 90 && d.Aarsak != ""
}

// utenNettSiden: antennen har i minst tre avlesninger på rad, over et drøyt halvminutt, sagt at den er uten nett.
func (l *Lokal) utenNettSiden(na int64) bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, p := range l.dp {
		if p.t <= na-45 {
			continue
		}
		if p.aarsak == "" {
			return false
		}
		n++
	}
	return n >= 3
}

// paaStarlink: brukeren har Starlink som vanlig linje.
func (a *App) paaStarlink() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.Nett == "" || a.cfg.Nett == "sl"
}

// mistenkerReserve: antennen er uten nett, men pingene svarer. Da går trafikken en annen vei.
func (a *App) mistenkerReserve(na int64) bool {
	n := a.maal.naa()
	return a.paaStarlink() && !n.Brudd && (n.A > 0 || n.B > 0) && na-n.Tid < 15 && a.lokal.utenNettSiden(na)
}

// linjeUkjent: maskinen er på et annet nett enn det Starlink sist var bekreftet på, og adressen ut mot internett er ikke lest ennå.
// Det typiske er en bærbar på et hotell med innloggingsside. Svarer antennen, er vi hjemme likevel.
var linjeUkjent atomic.Bool

func (a *App) paaUkjentNett(na int64) bool {
	if !linjeUkjent.Load() {
		return false
	}
	d := a.lokal.status().Dish
	return d == nil || na-d.Tid > 90
}

// annenLinje brukes for hvert minutt og hver fartstest som lagres.
func (a *App) annenLinje() bool {
	paa, _ := reserven.naa()
	return paa || a.paaUkjentNett(time.Now().Unix()) || a.mistenkerReserve(time.Now().Unix())
}

// ikkeStarlinkNaa er sann når målingene ikke gjelder linja brukeren har: trafikken går en annen vei enn Starlink, eller
// gjennom en VPN. Fra 0.9.8 holdes VPN utenfor på alle nett, også fiber, mobil og kabel.
func (a *App) ikkeStarlinkNaa() bool { return a.annenLinje() || vpnNaa() }

// vurderReserve oppdaterer tilstanden og skriver i loggen når den endrer seg.
func (a *App) vurderReserve(hva string, na int64) {
	endret, varte := reserven.sett(hva, na)
	if !endret {
		return
	}
	v := Varsel{Type: "reserve", Tittel: "Linja går over en annen vei", Tekst: "Trafikken går ikke via Starlink nå. Det kan være reservelinja, mobildeling eller VPN. Målingene holdes utenfor så lenge.", Kort: "k-ping"}
	if hva == "sl" {
		v = Varsel{Type: "reserve", Tittel: "Tilbake på Starlink", Tekst: "Trafikken gikk en annen vei i " + varselVarighet(int(varte)) + ". Nå teller målingene for Starlink igjen.", Kort: "k-ping"}
	}
	hendelser.legg(Hendelse{T: na, Gruppe: "nett", Tittel: v.Tittel, Tekst: v.Tekst})
	a.meld(v)
}

func reserveStatus() map[string]any {
	paa, fra := reserven.naa()
	return map[string]any{"paa": paa, "fra": fra, "vpn": vpnNaa()}
}

// utenReserve tar bort minuttene som gikk en annen vei enn Starlink, eller som ble målt et annet sted.
func utenReserve(mm []Minutt) []Minutt {
	ut := make([]Minutt, 0, len(mm))
	for _, m := range mm {
		if !m.AL && !annetSted(m.T) {
			ut = append(ut, m)
		}
	}
	return ut
}
