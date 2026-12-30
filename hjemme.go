// Hjemmenettet: enhetene på nettet, Starlink-ruterens egen liste, ruterens teller (UPnP), mesh-bytter,
// naboenes kanaler og spilltesten. Alt startes av brukeren (unntatt når vedkommende selv har slått på
// vakt for nye enheter), alt er lesing, og ingenting herfra sendes til starlink.iversenonline.no.
package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- Enheter på hjemmenettet ----------

// Enhet er én enhet slik maskinen ser den i ARP-tabellen.
type Enhet struct {
	Mac  string `json:"mac"`
	IP   string `json:"ip"`
	Navn string `json:"navn,omitempty"`
	Sett int64  `json:"sett"` // første gang programmet så den
	Ny   bool   `json:"ny,omitempty"`
}

var enheter struct {
	sync.Mutex
	fil    string
	Kjent  map[string]int64 // mac -> første gang sett
	liste  []Enhet
	tid    int64
	kjorer bool
}

var arpLinje = regexp.MustCompile(`(\d{1,3}(?:\.\d{1,3}){3})\)?\s.*?\b([0-9a-fA-F]{1,2}(?:[:-][0-9a-fA-F]{1,2}){5})\b`)

// tolkArp leser «arp -a» (Windows og Mac) og /proc/net/arp (Linux). Kringkasting og tomme linjer hoppes over.
func tolkArp(tekst string) []Enhet {
	sett := map[string]bool{}
	var ut []Enhet
	for _, l := range strings.Split(tekst, "\n") {
		m := arpLinje.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		ip := ruterAdresse(m[1])
		deler := strings.FieldsFunc(m[2], func(r rune) bool { return r == ':' || r == '-' })
		for i := range deler {
			if len(deler[i]) == 1 {
				deler[i] = "0" + deler[i]
			}
		}
		mac := strings.ToLower(strings.Join(deler, ":"))
		forste, _ := strconv.ParseUint(deler[0], 16, 8)
		if ip == nil || forste&1 != 0 || mac == "00:00:00:00:00:00" || sett[mac] {
			continue // ikke privat, kringkasting eller fleravsender
		}
		sett[mac] = true
		ut = append(ut, Enhet{Mac: mac, IP: ip.String()})
	}
	return ut
}

// merkEnheter setter «sett første gang» og «ny». Første gjennomgang gir ingen nye: da er alt ukjent.
func merkEnheter(funnet []Enhet, kjent map[string]int64, na int64) (map[string]int64, int) {
	forste := len(kjent) == 0
	if kjent == nil {
		kjent = map[string]int64{}
	}
	nye := 0
	for i := range funnet {
		t, finnes := kjent[funnet[i].Mac]
		if !finnes {
			t = na
			if forste {
				t = na - 86400 // fra første søk: regnes aldri som ny
			}
			if len(kjent) < 1000 {
				kjent[funnet[i].Mac] = t
			}
			if !forste {
				nye++
			}
		}
		funnet[i].Sett = t
		funnet[i].Ny = !forste && na-t < 86400
	}
	return kjent, nye
}

// finnEnheter vekker adressene i ruterens nett med en tom pakke, og leser så maskinens ARP-tabell.
func (a *App) finnEnheter() {
	enheter.Lock()
	if enheter.kjorer {
		enheter.Unlock()
		return
	}
	enheter.kjorer = true
	enheter.Unlock()
	if ip := ruterAdresse(a.lokal.status().Ruter); ip != nil {
		for i := 1; i < 255; i++ {
			if c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(ip[0], ip[1], ip[2], byte(i)), Port: 9}); err == nil {
				c.Write([]byte{0})
				c.Close()
			}
			time.Sleep(4 * time.Millisecond)
		}
		time.Sleep(2 * time.Second)
	}
	liste := tolkArp(arpTekst())
	navnCtx, avbryt := context.WithTimeout(context.Background(), 6*time.Second)
	defer avbryt()
	var wg sync.WaitGroup
	for i := range liste {
		wg.Add(1)
		go func(e *Enhet) {
			defer wg.Done()
			if n, err := net.DefaultResolver.LookupAddr(navnCtx, e.IP); err == nil && len(n) > 0 {
				e.Navn = renNavn(strings.TrimSuffix(n[0], "."))
			}
		}(&liste[i])
	}
	wg.Wait()
	sort.Slice(liste, func(i, j int) bool {
		return binary.BigEndian.Uint32(net.ParseIP(liste[i].IP).To4()) < binary.BigEndian.Uint32(net.ParseIP(liste[j].IP).To4())
	})
	na := time.Now().Unix()
	enheter.Lock()
	var nye int
	enheter.Kjent, nye = merkEnheter(liste, enheter.Kjent, na)
	enheter.liste, enheter.tid, enheter.kjorer = liste, na, false
	if enheter.fil != "" {
		if b, err := json.Marshal(enheter.Kjent); err == nil {
			skrivTrygt(enheter.fil, b)
		}
	}
	enheter.Unlock()
	a.mu.Lock()
	vakt := a.cfg.EnhetVakt
	a.mu.Unlock()
	if nye > 0 && vakt {
		a.meld(Varsel{T: na, Type: "ny_enhet", Tittel: "Ny enhet på nettet", Tekst: "En enhet programmet ikke har sett før, har koblet seg til. Se «Nettet mitt»."})
	}
}

// renNavn tar bort styretegn fra navn andre enheter oppgir, og korter dem ned.
func renNavn(s string) string {
	ut := []rune{}
	for _, r := range s {
		if r >= 32 && r != 127 && len(ut) < 60 {
			ut = append(ut, r)
		}
	}
	return string(ut)
}

func (a *App) apiEnheter(w http.ResponseWriter, r *http.Request) {
	if !a.serBruk(r) {
		http.Error(w, "", http.StatusForbidden)
		return
	}
	a.mu.Lock()
	vakt := a.cfg.EnhetVakt
	a.mu.Unlock()
	enheter.Lock()
	defer enheter.Unlock()
	liste := append([]Enhet{}, enheter.liste...)
	if !fraMaskinen(r) { // andre ser navnene, men ikke adressene
		for i := range liste {
			liste[i].Mac, liste[i].IP = "", ""
		}
	}
	svarJSON(w, map[string]any{"liste": liste, "tid": enheter.tid, "kjorer": enheter.kjorer, "vakt": vakt})
}

func (a *App) apiEnheterStart(w http.ResponseWriter, _ *http.Request, b []byte) {
	var in struct {
		Vakt *bool `json:"vakt"`
	}
	json.Unmarshal(b, &in)
	if in.Vakt != nil {
		a.mu.Lock()
		a.cfg.EnhetVakt = *in.Vakt
		a.mu.Unlock()
		a.lagre()
	} else {
		go a.finnEnheter()
		time.Sleep(50 * time.Millisecond)
	}
	svarJSON(w, map[string]any{"ok": true})
}

// ---------- Starlink-ruterens egen liste ----------

const starlinkRuter = "192.168.1.1:9000" // fast adresse, ingen andre kan spørres

// ruterSpor er Request{wifi_get_clients: {}} (felt 3002). Sendes når brukeren trykker på knappen, og når det skal varsles
// om høy trafikk (hvembruker.go, høyst én gang i timen).
var ruterSpor = []byte{0, 0, 0, 0, 4, 0xD2, 0xBB, 0x01, 0x00}

// Klient er én enhet slik Starlink-ruteren melder den. Ned og Opp er byte siden den koblet til.
type Klient struct {
	Navn   string  `json:"navn"`
	Signal float32 `json:"signal,omitempty"`
	Ned    float64 `json:"ned"`
	Opp    float64 `json:"opp"`
	// 0.8.7
	Baand  string  `json:"baand,omitempty"`   // kabel, 2,4 GHz eller 5 GHz
	RNed   int     `json:"r_ned,omitempty"`   // farten ruteren og enheten snakker sammen med, Mbit/s
	ROpp   int     `json:"r_opp,omitempty"`   //
	Ping   float32 `json:"ping,omitempty"`    // ms, snitt siste fem minutter
	Tap    float32 `json:"tap,omitempty"`     // prosent, siste fem minutter
	Hopp   int     `json:"hopp,omitempty"`    // antall ledd via mesh
	Bremse bool    `json:"bremset,omitempty"` // ruteren begrenser farten til enheten
}

var klientBaand = map[uint64]string{1: "kabel", 2: "2,4 GHz", 3: "5 GHz", 4: "5 GHz"}

// tolkKlienter leser svaret. MAC- og IP-adresser leses ikke ut.
func tolkKlienter(b []byte) []Klient {
	var svar []byte
	pbLes(b, func(nr, wt int, v uint64, d []byte) {
		if nr == 3002 && wt == 2 {
			svar = d
		}
	})
	var ut []Klient
	pbLes(svar, func(nr, wt int, v uint64, d []byte) {
		if nr != 1 || wt != 2 || len(ut) >= 200 {
			return
		}
		var k Klient
		teller := func(d []byte) (n float64, fart int) {
			pbLes(d, func(nr, wt int, v uint64, _ []byte) {
				if nr == 1 && wt == 0 {
					n = float64(v)
				} else if nr == 8 && wt == 0 && v < 100000 {
					fart = int(v)
				}
			})
			return n, fart
		}
		pbLes(d, func(nr, wt int, v uint64, d []byte) {
			switch {
			case nr == 1 && wt == 2:
				k.Navn = renNavn(string(d))
			case nr == 4:
				k.Signal = pbFloat(wt, v, -120, 100)
			case nr == 5 && wt == 2: // tatt imot av ruteren = lastet opp
				k.Opp, k.ROpp = teller(d)
			case nr == 6 && wt == 2: // sendt fra ruteren = lastet ned
				k.Ned, k.RNed = teller(d)
			case nr == 9 && wt == 0:
				k.Baand = klientBaand[v]
			case nr == 32 && wt == 0 && v < 20:
				k.Hopp = int(v)
			case nr == 40 && wt == 2:
				pbLes(d, func(nr, wt int, v uint64, _ []byte) {
					if nr == 3 {
						k.Tap = prosent(wt, v)
					} else if nr == 4 {
						k.Ping = enDes32(pbFloat(wt, v, 0, 10000))
					}
				})
			case nr == 52 && wt == 2:
				pbLes(d, func(nr, wt int, v uint64, _ []byte) {
					if nr == 1 && wt == 0 {
						k.Bremse = v != 0
					}
				})
			}
		})
		if k.Navn == "" {
			k.Navn = "Uten navn"
		}
		ut = append(ut, k)
	})
	sort.Slice(ut, func(i, j int) bool { return ut[i].Ned+ut[i].Opp > ut[j].Ned+ut[j].Opp })
	return ut
}

func (a *App) apiRuterKlienter(w http.ResponseWriter, r *http.Request, _ []byte) {
	var liste []Klient
	if b, err := spoerRuter(r.Context(), ruterSpor); err == nil {
		liste = tolkKlienter(b)
	}
	if len(liste) == 0 {
		svarJSON(w, map[string]any{"ok": false, "why": "Fikk ikke svar fra en Starlink-ruter på 192.168.1.1. Bruker du egen ruter eller omkobling (bypass), finnes ikke denne lista."})
		return
	}
	svarJSON(w, map[string]any{"ok": true, "liste": liste})
}

// ---------- Ruterens teller (UPnP) ----------

// privatURL godtar bare http til den private adressen som svarte, så et svar på nettet aldri kan sende
// programmet noe annet sted.
func privatURL(s string, avsender net.IP) *url.URL {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" || ruterAdresse(u.Hostname()) == nil || !net.ParseIP(u.Hostname()).Equal(avsender) {
		return nil
	}
	return u
}

// finnKontroll leter fram adressen til ruterens teller i beskrivelsen den gir av seg selv.
func finnKontroll(beskrivelse []byte) (sti, type_ string) {
	d := xml.NewDecoder(strings.NewReader(string(beskrivelse)))
	var navn string
	for {
		t, err := d.Token()
		if err != nil {
			return "", ""
		}
		switch x := t.(type) {
		case xml.StartElement:
			navn = x.Name.Local
		case xml.CharData:
			v := strings.TrimSpace(string(x))
			if v == "" {
				continue
			}
			if navn == "serviceType" {
				type_ = v
			}
			if navn == "controlURL" && strings.Contains(type_, ":WANCommonInterfaceConfig:") {
				return v, type_
			}
		}
	}
}

var upnpKlient = &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func upnpHent(metode, adr, handling, kropp string) ([]byte, error) {
	req, err := http.NewRequest(metode, adr, strings.NewReader(kropp))
	if err != nil {
		return nil, err
	}
	if handling != "" {
		req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
		req.Header.Set("SOAPAction", `"`+handling+`"`)
	}
	res, err := upnpKlient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New(res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 256<<10))
}

var tallTag = regexp.MustCompile(`<NewTotalBytes(?:Received|Sent)>(\d+)<`)

// ruterTeller finner ruteren med UPnP og spør hvor mye den har tatt imot og sendt.
func ruterTeller() (ned, opp float64, err error) {
	c, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return 0, 0, err
	}
	defer c.Close()
	sporsmal := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\n\r\n"
	if _, err = c.WriteToUDP([]byte(sporsmal), &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}); err != nil {
		return 0, 0, err
	}
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 2048)
	for {
		n, fra, err := c.ReadFromUDP(buf)
		if err != nil {
			return 0, 0, errors.New("ingen svar")
		}
		var u *url.URL
		for _, l := range strings.Split(string(buf[:n]), "\r\n") {
			if k, v, ok := strings.Cut(l, ":"); ok && strings.EqualFold(k, "location") {
				u = privatURL(strings.TrimSpace(v), fra.IP)
			}
		}
		if u == nil {
			continue
		}
		beskr, err := upnpHent("GET", u.String(), "", "")
		if err != nil {
			continue
		}
		sti, type_ := finnKontroll(beskr)
		ref, perr := url.Parse(sti)
		if sti == "" || perr != nil {
			continue
		}
		k := privatURL(u.ResolveReference(ref).String(), fra.IP)
		if k == nil {
			continue
		}
		hent := func(navn string) (float64, error) {
			svar, err := upnpHent("POST", k.String(), type_+"#"+navn, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:`+navn+` xmlns:u="`+type_+`"></u:`+navn+`></s:Body></s:Envelope>`)
			if err != nil {
				return 0, err
			}
			m := tallTag.FindSubmatch(svar)
			if m == nil {
				return 0, errors.New("ukjent svar")
			}
			return strconv.ParseFloat(string(m[1]), 64)
		}
		if ned, err = hent("GetTotalBytesReceived"); err != nil {
			return 0, 0, err
		}
		if opp, err = hent("GetTotalBytesSent"); err != nil {
			return 0, 0, err
		}
		return ned, opp, nil
	}
}

var upnpSist struct {
	sync.Mutex
	t        int64
	ned, opp float64
}

func (a *App) apiUpnp(w http.ResponseWriter, _ *http.Request, _ []byte) {
	ned, opp, err := ruterTeller()
	if err != nil {
		svarJSON(w, map[string]any{"ok": false, "why": "Ruteren svarte ikke. Mange har UPnP slått av, og noen har ingen teller."})
		return
	}
	upnpSist.Lock()
	defer upnpSist.Unlock()
	ut := map[string]any{"ok": true, "ned": ned, "opp": opp}
	if upnpSist.t > 0 && ned >= upnpSist.ned && opp >= upnpSist.opp {
		ut["siden"], ut["d_ned"], ut["d_opp"] = upnpSist.t, ned-upnpSist.ned, opp-upnpSist.opp
	}
	upnpSist.t, upnpSist.ned, upnpSist.opp = time.Now().Unix(), ned, opp
	svarJSON(w, ut)
}

// ---------- Mesh: bytte av tilgangspunkt ----------

// MeshBytte er ett skifte av tilgangspunkt. Punkt er bare de to siste delene av adressen.
type MeshBytte struct {
	T      int64  `json:"t"`
	Punkt  string `json:"punkt"`
	Signal int    `json:"signal"`
	Baand  string `json:"baand,omitempty"`
}

var mesh struct {
	sync.Mutex
	bytter []MeshBytte
}

func meshSe(w *Wifi, na int64) {
	if w == nil || w.Punkt == "" {
		return
	}
	mesh.Lock()
	defer mesh.Unlock()
	if n := len(mesh.bytter); n > 0 && mesh.bytter[n-1].Punkt == w.Punkt {
		return
	}
	mesh.bytter = append(mesh.bytter, MeshBytte{na, w.Punkt, w.Signal, w.Baand})
	if len(mesh.bytter) > 200 {
		mesh.bytter = append([]MeshBytte(nil), mesh.bytter[100:]...)
	}
}

// apiWifiNaa gir den trådløse forbindelsen akkurat nå, til mesh-kortet og dekningsturen.
func (a *App) apiWifiNaa(w http.ResponseWriter, _ *http.Request) {
	wf := lesWifiNaa()
	na := time.Now().Unix()
	meshSe(wf, na)
	mesh.Lock()
	defer mesh.Unlock()
	svarJSON(w, map[string]any{"wifi": wf, "ruter_ms": a.lokal.status().RuterMs, "bytter": append([]MeshBytte{}, mesh.bytter...)})
}

// ---------- Kanalsjekk ----------

var (
	kanalLinje  = regexp.MustCompile(`(?m)^\s*(?:Channel|Kanal)\s*:\s*(\d+)`)
	signalLinje = regexp.MustCompile(`(?m)^\s*Signal\s*:\s*(\d+)\s*%`)
	bssidLinje  = regexp.MustCompile(`(?m)^\s*BSSID\s+\d+\s*:`)
)

// Kanal er hvor mange nett maskinen hører på én kanal.
type Kanal struct {
	Kanal  int `json:"kanal"`
	Antall int `json:"antall"`
	Sterke int `json:"sterke"` // med signal over 50 %
}

// tolkKanaler leser «netsh wlan show networks mode=bssid» (én blokk per tilgangspunkt) eller «kanal:signal»
// fra nmcli. Navnene på nettene leses ikke ut.
func tolkKanaler(tekst string) []Kanal {
	antall := map[int]*Kanal{}
	leggTil := func(k, s int) {
		if k < 1 || k > 233 {
			return
		}
		if antall[k] == nil {
			antall[k] = &Kanal{Kanal: k}
		}
		antall[k].Antall++
		if s >= 50 {
			antall[k].Sterke++
		}
	}
	if blokker := bssidLinje.Split(tekst, -1); len(blokker) > 1 {
		for _, b := range blokker[1:] {
			k, s := kanalLinje.FindStringSubmatch(b), signalLinje.FindStringSubmatch(b)
			if k != nil && s != nil {
				kn, _ := strconv.Atoi(k[1])
				sn, _ := strconv.Atoi(s[1])
				leggTil(kn, sn)
			}
		}
	} else {
		for _, l := range strings.Split(tekst, "\n") {
			if a, b, ok := strings.Cut(strings.TrimSpace(l), ":"); ok {
				k, err1 := strconv.Atoi(a)
				s, err2 := strconv.Atoi(b)
				if err1 == nil && err2 == nil {
					leggTil(k, s)
				}
			}
		}
	}
	ut := []Kanal{}
	for _, k := range antall {
		ut = append(ut, *k)
	}
	sort.Slice(ut, func(i, j int) bool { return ut[i].Kanal < ut[j].Kanal })
	return ut
}

func (a *App) apiKanaler(w http.ResponseWriter, _ *http.Request, _ []byte) {
	k := tolkKanaler(wifiNett())
	egen := 0
	if wf := lesWifiNaa(); wf != nil {
		egen = wf.Kanal
	}
	if len(k) == 0 {
		svarJSON(w, map[string]any{"ok": false, "why": "Fikk ingen liste. Det virker på PC og Linux med trådløst nettkort. På Windows må stedstjenester være slått på."})
		return
	}
	svarJSON(w, map[string]any{"ok": true, "kanaler": k, "egen": egen})
}

// ---------- Spilltest ----------

// spillSentre er regionene spillservere i Europa ofte står i.
var spillSentre = []string{"eu-north-1", "eu-central-1", "eu-west-2", "eu-west-1"}

// stunSvar leser porten ruteren har gitt oss, ut av svaret fra en STUN-tjener.
func stunSvar(b, id []byte) int {
	if len(b) < 20 || binary.BigEndian.Uint16(b) != 0x0101 || string(b[8:20]) != string(id) {
		return 0
	}
	a := b[20:]
	for len(a) >= 4 {
		typ, l := binary.BigEndian.Uint16(a), int(binary.BigEndian.Uint16(a[2:]))
		if 4+l > len(a) {
			break
		}
		if typ == 0x0020 && l >= 8 { // XOR-MAPPED-ADDRESS
			return int(binary.BigEndian.Uint16(a[6:]) ^ 0x2112)
		}
		a = a[min(len(a), 4+(l+3)&^3):]
	}
	return 0
}

// natType spør to tjenere fra samme port. Får vi samme port begge steder, klarer de fleste spill å koble
// spillere direkte til hverandre. Ulik port gir ofte «streng NAT».
func natType() string {
	c, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return "ukjent"
	}
	defer c.Close()
	var porter []int
	for _, vert := range []string{"stun.l.google.com:19302", "stun.cloudflare.com:3478"} {
		adr, err := net.ResolveUDPAddr("udp4", vert)
		if err != nil {
			continue
		}
		id := make([]byte, 12)
		rand.Read(id)
		c.WriteToUDP(append([]byte{0, 1, 0, 0, 0x21, 0x12, 0xA4, 0x42}, id...), adr)
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, 512)
		if n, _, err := c.ReadFromUDP(buf); err == nil {
			if p := stunSvar(buf[:n], id); p > 0 {
				porter = append(porter, p)
			}
		}
	}
	switch {
	case len(porter) < 2:
		return "ukjent"
	case porter[0] == porter[1]:
		return "aapen"
	}
	return "streng"
}

// Spill er resultatet av spilltesten.
type Spill struct {
	T       int64              `json:"t"`
	Sentre  map[string]float64 `json:"sentre"`
	Jitter  float64            `json:"jitter"`
	Tap     float64            `json:"tap"`
	Nat     string             `json:"nat"`
	Ventet  bool               `json:"-"`
	Navnene map[string]string  `json:"navn"`
}

var spill struct {
	sync.Mutex
	kjorer bool
	res    *Spill
}

func kjorSpill() {
	r := &Spill{Sentre: map[string]float64{}, Navnene: map[string]string{}}
	for _, id := range spillSentre {
		reg, _ := finnRegion(id)
		r.Sentre[id], r.Navnene[id] = tcpTid(id), reg.Navn
	}
	p, _ := nyPinger()
	var ms []float64
	const antall = 40
	for i := 0; i < antall; i++ {
		if d, err := p.ping(net.IPv4(1, 1, 1, 1), uint16(40000+i), time.Second); err == nil {
			ms = append(ms, float64(d.Microseconds())/1000)
		}
		time.Sleep(100 * time.Millisecond)
	}
	var sum float64
	for i := 1; i < len(ms); i++ {
		sum += math.Abs(ms[i] - ms[i-1])
	}
	if len(ms) > 1 {
		r.Jitter = math.Round(sum/float64(len(ms)-1)*10) / 10
	}
	r.Tap = math.Round(float64(antall-len(ms))/antall*1000) / 10
	r.Nat, r.T = natType(), time.Now().Unix()
	spill.Lock()
	spill.res, spill.kjorer = r, false
	spill.Unlock()
}

func (a *App) apiSpill(w http.ResponseWriter, _ *http.Request) {
	spill.Lock()
	defer spill.Unlock()
	svarJSON(w, map[string]any{"kjorer": spill.kjorer, "res": spill.res})
}

func (a *App) apiSpillStart(w http.ResponseWriter, _ *http.Request, _ []byte) {
	spill.Lock()
	if !spill.kjorer {
		spill.kjorer = true
		go kjorSpill()
	}
	spill.Unlock()
	svarJSON(w, map[string]any{"ok": true})
}

// ---------- løkken ----------

// hjemmeLokke følger mesh-bytter og forbruksgrensen, og ser etter nye enheter hver time når brukeren
// har bedt om det.
func (a *App) hjemmeLokke(ctx context.Context) {
	forbruket.last(filepath.Join(a.dir, "forbruk.json"))
	enheter.Lock()
	enheter.fil = filepath.Join(a.dir, "enheter.json")
	lesJSON(enheter.fil, 8<<20, &enheter.Kjent)
	enheter.Unlock()
	nesteEnheter := time.Now().Add(2 * time.Minute)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
		if maalPause.Load() {
			continue
		}
		meshSe(a.lokal.status().Wifi, time.Now().Unix())
		a.sjekkGrense()
		a.mu.Lock()
		vakt := a.cfg.EnhetVakt && !a.cfg.LokalAv
		a.mu.Unlock()
		if vakt && time.Now().After(nesteEnheter) {
			nesteEnheter = time.Now().Add(time.Hour)
			a.finnEnheter()
		}
	}
}

// toemHjemme fjerner det hjemmenett-funksjonene har lagret, når brukeren sletter alt.
func toemHjemme() {
	forbruket.toem()
	enheter.Lock()
	enheter.Kjent, enheter.liste, enheter.tid = nil, nil, 0
	if enheter.fil != "" {
		os.Remove(enheter.fil)
	}
	enheter.Unlock()
}
