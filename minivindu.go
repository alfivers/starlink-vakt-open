package main

import (
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Minivinduet (0.8.7). Viser ping, trafikk, antennen og været i et lite vindu. Skjer det noe som betyr noe for
// linja, dukker det opp øverst: brudd (det ser vinduet selv), farevarsler, snø, vind, varsler fra antennen og lignende.
// Alt kommer fra det programmet vet fra før. Ingenting hentes eller sendes i tillegg.

const (
	vikRod  = 3
	vikGul  = 2
	vikInfo = 1
)

// Viktig er én ting brukeren bør se nå.
type Viktig struct {
	Slag   string `json:"slag"`
	Niva   int    `json:"niva"`
	Tittel string `json:"tittel"`
	Tekst  string `json:"tekst"`
}

type viktigInn struct {
	dish    *DishStatus
	reserve bool
	vpn     bool // trafikken går ut gjennom en tunnel på maskinen
	fare    []Fare
	timer   []VaerTime // været time for time, fra timen vi er i
	sol     *Varsel
	uro     string // det varslene mener er galt med linja akkurat nå
	brudd   []Brudd
}

// Bare det som gjelder her og nå. Varsler som kan stå på i månedsvis (skjev mast, treg kabel), ville ligget i veien.
var antenneViktig = map[string]Viktig{
	"thermal_shutdown":              {Niva: vikRod, Tittel: "Antennen har slått seg av"},
	"dish_water_detected":           {Niva: vikRod, Tittel: "Vann i antennen"},
	"router_water_detected":         {Niva: vikRod, Tittel: "Vann i ruteren"},
	"no_ethernet_link":              {Niva: vikGul, Tittel: "Kabelen til ruteren er borte"},
	"thermal_throttle":              {Niva: vikGul, Tittel: "Antennen er for varm"},
	"power_supply_thermal_throttle": {Niva: vikGul, Tittel: "Strømforsyningen er varm"},
	"motors_stuck":                  {Niva: vikGul, Tittel: "Motorene i antennen står fast"},
	"lower_signal_than_predicted":   {Niva: vikGul, Tittel: "Svakt signal"},
}

func erSno(sym string) bool { return strings.Contains(sym, "snow") }

// finnViktig samler det som er verdt å vise, det mest alvorlige først.
func finnViktig(x viktigInn, na int64) []Viktig {
	ut := []Viktig{}
	legg := func(slag string, niva int, tittel, tekst string) { ut = append(ut, Viktig{slag, niva, tittel, tekst}) }
	kl := func(t int64) string { return time.Unix(t, 0).Format("15:04") }

	if d := x.dish; d != nil {
		if d.Sperre != "" {
			legg("abonnement", vikRod, "Starlink har sperret linja", "Se status på abonnementet i Starlink-appen.")
		}
		for _, v := range d.Varsler {
			if a, ok := antenneViktig[v]; ok {
				legg("antenne", a.Niva, a.Tittel, varselNorsk[v])
			}
		}
		if t := d.OppdOmstart; t > na && t-na <= 2*3600 {
			legg("oppdatering", vikInfo, "Antennen starter på nytt kl. "+kl(t), "Den får ny programvare. Det gir et kort brudd.")
		}
	}
	if x.vpn && x.reserve {
		legg("reserve", vikInfo, "Du er på VPN", "Tallene gjelder veien gjennom VPN-en, ikke Starlink direkte.")
	} else if x.vpn {
		legg("reserve", vikInfo, "Du er på VPN", "Tallene gjelder veien gjennom VPN-en, ikke linja di alene.")
	} else if x.reserve {
		legg("reserve", vikGul, "Trafikken går en annen vei", "Ikke gjennom Starlink nå. Det kan være reservelinja eller mobildeling.")
	}

	vind, sno := false, false
	for _, f := range x.fare {
		if f.Slutt <= na || f.Start-na > 12*3600 {
			continue
		}
		switch f.Hendelse {
		case "gale", "wind", "polarLow":
			vind = true
		case "snow", "blowingSnow":
			sno = true
		}
		niva, tittel := vikGul, f.Navn+" fra kl. "+kl(f.Start)
		if f.Start <= na {
			tittel = f.Navn + " nå"
			if f.Niva >= 3 {
				niva = vikRod
			}
		}
		legg("farevarsel", niva, tittel, strings.TrimSpace("Til kl. "+kl(f.Slutt)+". "+f.Tekst))
	}

	var mm, kast, vinden float64
	var snorNaa bool
	var slutt int64 // første time uten snø etter at det snør nå
	for _, v := range x.timer {
		if v.T <= na-3600 || v.T > na+12*3600 {
			continue
		}
		kaldt, vaatt := v.Temp != nil && *v.Temp <= 0.5, v.Nedbor != nil && *v.Nedbor > 0
		if kaldt && vaatt {
			mm += *v.Nedbor
		}
		if v.T <= na {
			snorNaa = vaatt && erSno(v.Sym)
		} else if snorNaa && slutt == 0 && !(vaatt && erSno(v.Sym)) {
			slutt = v.T
		}
		if v.T <= na+3*3600 {
			if v.Kast != nil {
				kast = max(kast, *v.Kast)
			}
			if v.Vind != nil {
				vinden = max(vinden, *v.Vind)
			}
		}
	}
	if !vind {
		if kast >= 20 {
			legg("vind", vikGul, "Kraftige vindkast", fmt.Sprintf("Opptil %.0f m/s de neste tre timene.", kast))
		} else if vinden >= 14 {
			legg("vind", vikGul, "Mye vind", fmt.Sprintf("Opptil %.0f m/s de neste tre timene.", vinden))
		}
	}
	gir := ""
	if slutt > 0 {
		gir = " Den gir seg rundt kl. " + time.Unix(slutt, 0).Format("15") + "."
	}
	if mm >= 5 && !sno {
		legg("sno", vikGul, "Mye snø på vei", fmt.Sprintf("Omtrent %.0f cm de neste 12 timene.%s", math.Round(mm), gir))
	} else if snorNaa && !sno {
		legg("sno", vikInfo, "Det snør", strings.TrimSpace("Snøen kan legge seg på antennen."+gir))
	}

	if x.uro != "" {
		legg("linja", vikGul, x.uro, "Det har vart en stund. Klikk for å se tallene.")
	}
	if n := len(x.brudd); n > 0 {
		if b := x.brudd[n-1]; b.D > 0 && b.S+int64(b.D) <= na && na-b.S-int64(b.D) < 600 {
			t := "Det var borte i " + varselVarighet(b.D) + ", fra kl. " + kl(b.S) + "."
			if v := varselAarsak[b.K]; v != "" {
				t += " Årsak: " + v + "."
			}
			legg("tilbake", vikInfo, "Nettet er tilbake", t)
		}
	}
	if x.sol != nil {
		legg("sol", vikInfo, x.sol.Tittel, "Merkes som regel lite på Starlink. Se gjerne etter nordlys.")
	}
	slices.SortStableFunc(ut, func(a, b Viktig) int { return b.Niva - a.Niva })
	return ut
}

// Farevarslene som gjelder stedet, fra forrige henting (se vaerVarselLokke). Tomt når værvarsler er slått av.
var farene struct {
	mu sync.Mutex
	l  []Fare
}

func settFarer(l []Fare) {
	farene.mu.Lock()
	farene.l = l
	farene.mu.Unlock()
}

// vaerTimer gir været fra timen vi er i og framover: for adressen når den er lagt inn, ellers for området.
func vaerTimer(na int64) []VaerTime {
	ut := []VaerTime{}
	mittVaer.mu.Lock()
	if mittVaer.adr != nil {
		for _, t := range mittVaer.timer {
			if t.T > na-3600 {
				ut = append(ut, t)
			}
		}
	}
	mittVaer.mu.Unlock()
	if len(ut) > 0 {
		return ut
	}
	for _, v := range hentVarsel(na) {
		t := VaerTime{T: v.T, Temp: v.Temp, Nedbor: v.Nedbor, Vind: v.Vind}
		if v.Sym != nil {
			t.Sym = *v.Sym
		}
		ut = append(ut, t)
	}
	return ut
}

// apiMiniData gir det minivinduet trenger utover /api/status: den siste timen, bruddene det siste døgnet, været nå og
// det som er viktig. Været og varslene følger stedet ditt, og vises derfor bare på maskinen selv.
func (a *App) apiMiniData(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("pc") { // bare farten på denne maskinen: hentes oftere enn resten
		ut := map[string]any{}
		if fraMaskinen(r) && a.godtatt() {
			if ned, opp, ok := miniPC.les(); ok {
				ut["ned"], ut["opp"] = ned, opp
			}
		}
		svarJSON(w, ut)
		return
	}
	na := time.Now().Unix()
	bb := a.lager.alleBrudd(na - 86400)
	sek, antall, plan := 0, 0, 0
	for _, b := range bb {
		if b.Plan { // antennen oppdaterte seg: teller ikke som brudd
			plan++
			continue
		}
		antall++
		sek += b.D
	}
	ut := map[string]any{"punkter": append([]Minutt{}, a.lager.alleMinutter(na-3600)...), "brudd": antall, "planlagt": plan, "ute": sek, "viktig": []Viktig{}}
	if fraMaskinen(r) && a.godtatt() {
		if d := forbruket.idag(time.Now(), 0, 0); d != nil { // alt som har gått gjennom antennen i dag, til ruta «Data i dag»
			ut["data"] = map[string]any{"ned": d["ned"], "opp": d["opp"]}
		}
		timer := vaerTimer(na)
		if len(timer) > 0 && timer[0].T <= na {
			ut["vaer"] = timer[0]
		} else if v := vaerDa(a.lager.alleVaer(na-2*3600), na); v != nil {
			ut["vaer"] = v
		}
		farene.mu.Lock()
		fare := slices.Clone(farene.l)
		farene.mu.Unlock()
		reserve, _ := reserven.naa()
		ut["viktig"] = finnViktig(viktigInn{dish: a.lokal.status().Dish, reserve: reserve, vpn: vpnNaa(), fare: fare, timer: timer,
			sol: solVarsel(a.lager.alleVaer(na-3*3600), na), uro: varslene.aktivNaa(), brudd: bb}, na)
	}
	svarJSON(w, ut)
}

// miniPC er farten på denne maskinen til minivinduet. Den har sin egen teller, for den tette målingen går bare mens
// oversikten er åpen. Spør flere vinduer rett etter hverandre, får de det samme svaret.
var miniPC miniTeller

type miniTeller struct {
	mu       sync.Mutex
	c        pcTeller
	ned, opp float32
	tid      time.Time
}

func (m *miniTeller) les() (ned, opp float32, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ned, opp, ok = m.c.les(); ok {
		m.ned, m.opp, m.tid = ned, opp, time.Now()
	}
	return m.ned, m.opp, !m.tid.IsZero() && time.Since(m.tid) < 20*time.Second
}

// miniVakt avgjør når minivinduet skal komme og gå. Det åpnes i det øyeblikket hovedvinduet går fra synlig til
// minimert, ikke når det alt var minimert, og lukkes når hovedvinduet er framme igjen. Lukker brukeren det selv,
// kommer det ikke tilbake før neste gang vinduet minimeres.
type miniVakt struct{ synlig bool }

func (m *miniVakt) steg(vinduer, minimert int, finnes, paa bool) (aapne, lukk bool) {
	if vinduer > minimert {
		m.synlig = true
		return false, finnes
	}
	forrige := m.synlig
	m.synlig = false
	return forrige && vinduer > 0 && paa && !finnes, false
}

// Målene minivinduet åpnes med, i Windows sine punkter ved 100 % skalering. Tittellinja er regnet med.
const miniB, miniH = 320, 262
