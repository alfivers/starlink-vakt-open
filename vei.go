package main

import (
	"context"
	"encoding/binary"
	"math"
	"net"
	"regexp"
	"strings"
	"time"
)

// Veien ut: hvert ledd mellom maskinen og internett (mesh, ruter, Starlink-antenne), målt for seg. Da kan
// programmet si hvor det stopper. Programmet pinger bare adresser på hjemmenettet, og logger seg aldri inn
// på ruteren eller mesh-systemet.

const fasePingVei = 830 * time.Millisecond // leddene pinges så lenge etter hele sekundet, aldri samtidig med noe annet

// starlinkPunkt er adressen Starlink bruker for første punkt i sitt eget nett (delt adresseområde, såkalt CGNAT).
const starlinkPunkt = "100.64.0.1"

// Ledd er ett stopp på veien ut.
type Ledd struct {
	Navn  string  `json:"navn"`
	Adr   string  `json:"adr"`
	Merke string  `json:"merke,omitempty"` // f.eks. «TP-Link Deco», gjettet ut fra adressen
	Ms    float32 `json:"ms"`              // siste svartid, 0 = ikke svar
	Sett  bool    `json:"sett"`            // har svart minst én gang
	Tid   int64   `json:"tid,omitempty"`
	Tap   float32 `json:"tap"`         // andel uten svar av de siste pingene, prosent
	Jit   float32 `json:"jitter"`      // hvor mye svartiden varierer, ms
	N     int     `json:"n,omitempty"` // hvor mange pinger tallene bygger på
	hist  []float32
}

const leddHistorikk = 60 // så mange pinger per ledd huskes

// ny legger til ett svar (0 = uteblitt) og regner ut tap og jitter på nytt.
func (l *Ledd) ny(ms float32, t int64) {
	l.Ms, l.Tid = ms, t
	if ms > 0 {
		l.Sett = true
	}
	l.hist = append(l.hist, ms)
	if len(l.hist) > leddHistorikk {
		l.hist = append([]float32(nil), l.hist[len(l.hist)-leddHistorikk:]...)
	}
	l.Tap, l.Jit, l.N = leddTall(l.hist)
}

// leddTall gir tapet i prosent og snittet av forskjellen mellom ett svar og det neste.
func leddTall(h []float32) (tap, jitter float32, n int) {
	var tapt, par int
	var sum float64
	var forr float32
	for _, v := range h {
		if v == 0 {
			tapt++
			continue
		}
		if forr > 0 {
			sum += math.Abs(float64(v - forr))
			par++
		}
		forr = v
	}
	if len(h) > 0 {
		tap = float32(100 * float64(tapt) / float64(len(h)))
	}
	if par > 0 {
		jitter = float32(sum / float64(par))
	}
	return tap, jitter, len(h)
}

// Wifi er den trådløse forbindelsen mellom maskinen og første ledd.
type Wifi struct {
	Signal int    `json:"signal"`          // prosent
	Baand  string `json:"baand,omitempty"` // 2,4 GHz eller 5 GHz
	Kanal  int    `json:"kanal,omitempty"`
	Fart   int    `json:"fart,omitempty"`    // koblingshastighet ned til maskinen, Mbit/s
	FartUt int    `json:"fart_ut,omitempty"` // og fra maskinen til ruteren (0.9.0)
	Gen    int    `json:"gen,omitempty"`     // Wi-Fi-generasjon, 4 til 7
	Dbm    int    `json:"dbm,omitempty"`     // signalstyrke i dBm, når systemet oppgir den
	Nektet bool   `json:"nektet,omitempty"`  // Windows lar ikke programmet lese signalet før posisjon er slått på
	Ukjent bool   `json:"ukjent,omitempty"`  // fant ikke ut om det er WiFi eller kabel, eller signalet mangler
	Punkt  string `json:"punkt,omitempty"`   // de to siste delene av tilgangspunktets adresse, for mesh-bytter
}

// wifiMinutt gir signalet og farten på koblingen slik de var ved siste lesing. 0 på kabel og når det ikke er oppgitt.
func (l *Lokal) wifiMinutt() (signal, fart int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.wifi == nil || l.tilkobling == "kabel" || l.tilkobling == "" && kabelHusket() {
		return 0, 0
	}
	return l.wifi.Signal, l.wifi.Fart
}

// wifiGen er Wi-Fi-generasjonen for typene Windows bruker (DOT11_PHY_TYPE).
var wifiGen = map[uint32]int{7: 4, 8: 5, 10: 6, 11: 7}

// wifiSanntid leser WLAN_REALTIME_CONNECTION_QUALITY fra Windows 11: type, signal i prosent, fart ned og opp i kbit/s,
// og for den første koblingen frekvens i MHz og styrke i dBm. Gir nil når svaret ikke ser riktig ut.
func wifiSanntid(b []byte) *Wifi {
	if len(b) < 40 {
		return nil
	}
	tall := func(i int) uint32 { return binary.LittleEndian.Uint32(b[i*4:]) }
	if tall(1) < 1 || tall(1) > 100 {
		return nil
	}
	w := &Wifi{Gen: wifiGen[tall(0)], Signal: int(tall(1)), Fart: int(tall(2) / 1000), FartUt: int(tall(3) / 1000)}
	if tall(5) == 0 {
		return w
	}
	switch mhz := tall(7); {
	case mhz >= 2400 && mhz < 2500:
		w.Baand = "2,4 GHz"
	case mhz >= 5000 && mhz < 5925:
		w.Baand = "5 GHz"
	case mhz >= 5925 && mhz < 7200:
		w.Baand = "6 GHz"
	}
	if dbm := int(int32(tall(9))); dbm < 0 && dbm > -120 {
		w.Dbm = dbm
	}
	return w
}

// wifiKanalBaand finner båndet fra kanalen. ny er sant for Wi-Fi 6 og nyere, som også kan gå på 6 GHz. Der brukes noen av
// de samme kanalnumrene på flere bånd. Er kanalen tvetydig, er svaret tomt, og da må systemet spørres.
func wifiKanalBaand(kanal int, ny bool) string {
	seks := ny && kanal%4 == 1 // 6 GHz: 1, 5, 9 … 233. 5 GHz: 36, 40 … 144 og 149, 153 … 177
	switch {
	case kanal < 1 || kanal > 233:
		return ""
	case seks && (kanal <= 14 || kanal >= 149 && kanal <= 177):
		return ""
	case kanal <= 14:
		return "2,4 GHz"
	case seks:
		return "6 GHz"
	case kanal >= 32 && kanal <= 177:
		return "5 GHz"
	}
	return ""
}

var reBaand = regexp.MustCompile(`:\s*(2[.,]4|5|6)\s*GHz\s*$`)

// baandFraTekst leser linja med båndet i svaret fra «netsh wlan show interfaces». Linjer med navnet på nettet hoppes over.
func baandFraTekst(t string) string {
	for _, l := range strings.Split(t, "\n") {
		navn, _, _ := strings.Cut(l, ":")
		if n := strings.ToLower(navn); strings.Contains(n, "ssid") || strings.Contains(n, "prof") {
			continue
		}
		if m := reBaand.FindStringSubmatch(strings.TrimRight(l, "\r ")); m != nil {
			return strings.Replace(m[1], ".", ",", 1) + " GHz"
		}
	}
	return ""
}

// tilkoblingValg er det brukeren kan velge under Innstillinger. Tom = finn selv.
var tilkoblingValg = map[string]bool{"": true, "kabel": true, "wifi": true}

// medTilkobling lar brukerens valg gå foran det programmet fant selv. I en virtuell maskin eller container
// ser ikke programmet det trådløse kortet, og tror da at maskinen står på kabel.
func medTilkobling(valg string, w *Wifi) *Wifi {
	switch {
	case valg == "kabel":
		return nil
	case valg == "wifi" && w == nil:
		return &Wifi{Ukjent: true} // på WiFi, men signalet kan ikke leses
	}
	return w
}

// merkeFor gjetter hvem som har laget ruteren, ut fra adressen den bruker som standard. Det er en
// gjetning (brukeren kan ha endret adressen), og vises derfor som «ser ut som».
func merkeFor(ip net.IP) string {
	v4 := ip.To4()
	if v4 == nil || v4[0] != 192 || v4[1] != 168 {
		return ""
	}
	switch v4[2] {
	case 68:
		return "TP-Link Deco"
	case 4:
		return "eero"
	case 86:
		return "Google Nest Wifi"
	case 50:
		return "Asus"
	case 8:
		return "Huawei mobilruter"
	case 178:
		return "Fritz!Box"
	}
	return ""
}

// starlinkIntern: private adresser Starlink bruker i sitt eget nett (172.16.250–253 i sporinger fra 122 Starlink-sonder
// hos RIPE Atlas, desember 2026). De dukker opp når leddet før (100.64.0.1) ikke svarer, og er ikke rutere hjemme.
func starlinkIntern(v4 net.IP) bool { return v4[0] == 172 && v4[1] == 16 && v4[2] >= 248 }

// byggVei setter opp leddene. spor er adressene sporingen fant (kan være tom), gw er ruteren maskinen bruker.
// Starlink-ruteren og antennen legges til som kandidater. De vises først når de har svart.
func byggVei(gw net.IP, spor []net.IP, starlink bool) []Ledd {
	var ips []net.IP
	har := func(ip net.IP) bool {
		for _, x := range ips {
			if x.Equal(ip) {
				return true
			}
		}
		return false
	}
	if gw != nil {
		ips = append(ips, gw)
	}
	for _, ip := range spor {
		if v4 := ip.To4(); v4 != nil && v4.IsPrivate() && !starlinkIntern(v4) && !har(v4) && len(ips) < 4 {
			ips = append(ips, v4)
		}
	}
	slRuter := net.ParseIP(standardRuter).To4()
	if starlink && len(spor) == 0 && !har(slRuter) {
		ips = append(ips, slRuter) // uten sporing: se om Starlink-ruteren står bak mesh-systemet
	}
	var ut []Ledd
	for i, ip := range ips {
		l := Ledd{Adr: ip.String(), Merke: merkeFor(ip)}
		switch {
		case i == 0 && deltAdresse(ip):
			l.Navn = "Starlinks nett (default gateway)"
		case starlink && ip.Equal(slRuter):
			l.Navn = "Starlink-ruteren"
		case l.Merke != "":
			l.Navn = "Mesh eller egen ruter"
		case i == 0:
			l.Navn = "Ruteren"
		default:
			l.Navn = "Ruter nummer " + string(rune('1'+i))
		}
		ut = append(ut, l)
	}
	if starlink {
		ut = append(ut, Ledd{Navn: "Starlink-antennen", Adr: dishIP})
		// Første punkt i Starlinks eget nett, på den andre siden av satellitten. Vises først når det har svart.
		if gw.String() != starlinkPunkt {
			ut = append(ut, Ledd{Navn: "Starlinks nett (første punkt)", Adr: starlinkPunkt})
		}
	}
	return ut
}

// veiLokke finner leddene ved start og hvert 10. minutt, og pinger dem ett om gangen: aldri mer enn én
// ping per sekund herfra, og alltid 830 ms etter hele sekundet. Første ledd er ruteren som ruterLokke alt
// måler, så den pinges ikke en gang til her.
func (l *Lokal) veiLokke(ctx context.Context, p pinger, valgt func() (string, bool), tempo func() (int, bool), harAntenne func() bool) {
	var funnet, wifiLest time.Time
	var seq uint16
	var forrigeGw string
	sporNr := 0 // 0 = ingen sporing i gang, ellers leddet som spørres neste gang
	var spor []net.IP
	for {
		if !ventTilFase(ctx, fasePingVei, time.Second) {
			return
		}
		if _, paa := valgt(); !paa {
			l.mu.Lock()
			l.vei, l.wifi = nil, nil
			l.mu.Unlock()
			funnet, sporNr = time.Time{}, 0
			continue
		}
		if maalPause.Load() { // pause betyr at ingenting pinges, heller ikke leddene på veien ut
			continue
		}
		nytt := wifiEndret.Swap(false)
		if nytt {
			glemWifi()
		}
		if nytt || time.Since(wifiLest) >= wifiLesHver(int(wifiHver.Load()), false) {
			wifiLest = time.Now()
			w := lesWifi()
			l.mu.Lock()
			forrige := l.wifi
			l.wifi = w
			l.mu.Unlock()
			baandBytte(forrige, w, nytt)
		}
		l.mu.Lock()
		gw := l.ruter
		l.mu.Unlock()
		if gw == nil {
			continue
		}
		_, hurtig := tempo()
		if sporNr == 0 && !hurtig && (time.Since(funnet) > 10*time.Minute || gw.String() != forrigeGw) {
			funnet, forrigeGw, sporNr, spor = time.Now(), gw.String(), 1, nil
		}
		if sporNr > 0 { // ett ledd per sekund
			ip, ferdig := sporLedd(sporNr)
			if ip != nil {
				if sporNr == 1 { // første ledd er ruteren selv, også når den svarer med en annen av adressene sine
					ip = gw
				}
				spor = append(spor, ip)
			}
			sporNr++
			if !ferdig && sporNr <= 4 {
				continue
			}
			sporNr = 0
			ny := byggVei(gw, spor, harAntenne())
			l.mu.Lock()
			for i := range ny { // behold siste måling for ledd som fantes fra før
				for _, g := range l.vei {
					if g.Adr == ny[i].Adr {
						ny[i].Ms, ny[i].Tid, ny[i].Sett = g.Ms, g.Tid, g.Sett
						ny[i].Tap, ny[i].Jit, ny[i].N, ny[i].hist = g.Tap, g.Jit, g.N, g.hist
					}
				}
			}
			l.vei = ny
			l.mu.Unlock()
			continue
		}
		l.mu.Lock()
		n := len(l.vei)
		l.mu.Unlock()
		if n < 2 {
			continue
		}
		// Vanligvis hvert 10. sekund per ledd, og fortløpende når det mangler svar ute.
		sek := time.Now().Unix()
		runde := int64(10)
		if hurtig || n-1 > 10 {
			runde = int64(n - 1)
		}
		i := int(sek%runde) + 1
		if i >= n {
			continue
		}
		l.mu.Lock()
		ip := net.ParseIP(l.vei[i].Adr).To4()
		l.mu.Unlock()
		if ip == nil {
			continue
		}
		seq++
		d, err := pingLokal(p, ip, seq+0x6000)
		var ms float32
		if err == nil {
			ms = float32(math.Max(d.Seconds()*1000, 0.01))
		}
		l.mu.Lock()
		if i < len(l.vei) && l.vei[i].Adr == ip.String() {
			l.vei[i].ny(ms, time.Now().Unix())
		}
		l.mu.Unlock()
	}
}

// baandBytte (0.9.5) fører i loggen når maskinen går fra ett Wi-Fi-bånd til et annet på det samme nettet. Et bytte
// til 2,4 GHz forklarer ofte hvorfor farten falt. Ved bytte av nett sies det ingenting: da er alt nytt uansett.
func baandBytte(for_, na *Wifi, nyttNett bool) {
	if tx := baandTekst(for_, na, nyttNett); tx != "" {
		h := Hendelse{T: time.Now().Unix(), Gruppe: "nett", Tittel: tx}
		if na.Baand == "2,4 GHz" {
			h.Raad = "2,4 GHz rekker lenger, men er tregere og mer utsatt for støy. Skjer det ofte, står maskinen langt fra ruteren eller et mesh-punkt."
		}
		hendelser.legg(h)
	}
}

func baandTekst(for_, na *Wifi, nyttNett bool) string {
	if nyttNett || for_ == nil || na == nil || for_.Baand == "" || na.Baand == "" || for_.Baand == na.Baand {
		return ""
	}
	return "Maskinen byttet fra " + for_.Baand + " til " + na.Baand
}
