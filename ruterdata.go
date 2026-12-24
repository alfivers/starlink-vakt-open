package main

// Tall fra Starlink-ruteren (0.8.7): ping ledd for ledd, hvor full Wi-Fi-kanalen er, ruterens egne varsler, tap mot
// Google, Cloudflare og navnetjeneren, og Starlinks egen hendelseslogg fra både antennen og ruteren.
//
// Bare lesing, av en fast adresse, og bare når «mål også hjemmenettet» er på og nettet er Starlink. Offentlig
// IP-adresse, navnetjenerens adresse, serienummer, navn på nett og enheter og oppsettet av ruteren ligger i de samme
// svarene, men leses ikke ut. Ingenting herfra sendes fra maskinen, bortsett fra det brukeren selv ser og sender i en
// undersøkelse.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"
)

const (
	srutHver     = 30 * time.Second
	srutHistHver = 5 * time.Minute
	srutSerie    = 60  // minutter i grafene
	uxMaks       = 200 // hendelser som leses av gangen
)

// ruterSporStatus og ruterSporHist er de samme rene lesespørsmålene som antennen får: get_status og get_history.
var (
	ruterSporStatus = []byte{0, 0, 0, 0, 3, 0xE2, 0x3E, 0}
	ruterSporHist   = []byte{0, 0, 0, 0, 3, 0xFA, 0x3E, 0}
)

// Hopp er ett ledd slik ruteren måler det. Ms er 0 når leddet ikke svarte.
type Hopp struct {
	Ms   float32 `json:"ms"`
	Tap  float32 `json:"tap"`  // prosent akkurat nå
	Tap5 float32 `json:"tap5"` // prosent siste fem minutter
}

// Baand sier hvor stor del av tiden Wi-Fi-kanalen er i bruk, i prosent.
type Baand struct {
	Opptatt float32 `json:"opptatt"`
	Naboer  float32 `json:"naboer"` // andres nett på samme kanal
	Eget    float32 `json:"eget"`   // det ruteren selv sender og tar imot
}

// TapSerie er pakketapet mot ett mål den siste timen, ett tall per minutt.
type TapSerie struct {
	Navn  string    `json:"navn"`
	Snitt float32   `json:"snitt"`
	Verst float32   `json:"verst"`
	Serie []float32 `json:"serie"`
}

// Srut er det Starlink-ruteren selv melder.
type Srut struct {
	Tid     int64      `json:"tid"`
	Antenne *Hopp      `json:"antenne,omitempty"`
	Punkt   *Hopp      `json:"punkt,omitempty"`
	Punkt6  *Hopp      `json:"punkt6,omitempty"`
	Nett    *Hopp      `json:"nett,omitempty"`
	B24     *Baand     `json:"b24,omitempty"`
	B5      *Baand     `json:"b5,omitempty"`
	Varsler []string   `json:"varsler,omitempty"`
	IPSek   float64    `json:"ip_sek,omitempty"` // sekunder siden offentlig IPv4 ble byttet, aldri selve adressen
	UtenNet bool       `json:"uten_nett,omitempty"`
	Tap     []TapSerie `json:"tap,omitempty"`
}

var ruterVarsler = map[int]string{
	1: "Ruteren er for varm og holder igjen farten. Gi den luft rundt seg.", 2: "Ny programvare til ruteren venter på å bli installert.",
	4: "En kabel i ruteren går bare på 10 Mbit/s. Sjekk pluggene.", 5: "En kabel i ruteren går bare på 100 Mbit/s. Sjekk kabel og plugger.",
	10: "Dårlig forbindelse på kabelen til antennen.", 11: "Mesh-punktene bytter vei hele tiden. Flytt dem nærmere hverandre.",
	12: "Forbindelsen mellom mesh-punktene er ustabil.", 14: "Feil i nettverksbryteren i ruteren.",
	15: "Ruteren gir strøm til antennen, men får ikke kontakt med den.", 16: "Sikringen for strøm til antennen er gått.",
	17: "Antennen trekker for mye strøm fra ruteren.", 19: "For høy spenning inn til ruteren.", 20: "For lav spenning inn til ruteren.",
	21: "Mange tapte pinger på kabelen mellom ruteren og antennen.", 25: "Et mesh-punkt på kabel bruker ikke kabelen ut på nettet.",
}

// spoerRuter sender ett av de faste spørsmålene til Starlink-ruteren og gir svaret uten gRPC-rammen.
func spoerRuter(ctx context.Context, sporsmal []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", "http://"+starlinkRuter+"/SpaceX.API.Device.Device/Handle", bytes.NewReader(sporsmal))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("TE", "trailers")
	res, err := dishKlient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, dishMaksSvar))
	if len(b) > 5 && b[0] == 0 {
		if l := int(binary.BigEndian.Uint32(b[1:5])); l > 0 && l <= len(b)-5 {
			return b[5 : 5+l], nil
		}
	}
	return nil, errors.New("uventet svar fra ruteren")
}

func pbDel(b []byte, felt int) (ut []byte) {
	pbLes(b, func(nr, wt int, _ uint64, d []byte) {
		if nr == felt && wt == 2 {
			ut = d
		}
	})
	return ut
}

func enDes32(x float32) float32 { return float32(math.Round(float64(x)*10) / 10) }

func prosent(wt int, v uint64) float32 { return enDes32(100 * pbFloat(wt, v, 0, 1)) }

func tolkBaand(d []byte) *Baand {
	var b Baand
	pbLes(d, func(nr, wt int, v uint64, _ []byte) {
		switch nr {
		case 1:
			b.Opptatt = prosent(wt, v)
		case 2, 3:
			b.Eget = min(100, enDes32(b.Eget+prosent(wt, v)))
		case 4:
			b.Naboer = prosent(wt, v)
		}
	})
	if b == (Baand{}) {
		return nil // eldre rutere har feltet uten tall i
	}
	return &b
}

// tolkRuterStatus leser svaret på get_status fra ruteren. Bare feltene som er nevnt her, leses ut.
func tolkRuterStatus(b []byte) *Srut {
	d := pbDel(b, 3004)
	if d == nil {
		return nil
	}
	s := &Srut{}
	var hopp [4]Hopp // antenne, punkt, punkt IPv6, nett
	pbLes(d, func(nr, wt int, v uint64, d []byte) {
		switch nr {
		case 1013:
			hopp[0].Ms = enDes32(pbFloat(wt, v, 0, 10000))
		case 1012:
			hopp[0].Tap = prosent(wt, v)
		case 1018:
			hopp[0].Tap5 = prosent(wt, v)
		case 1015:
			hopp[1].Ms = enDes32(pbFloat(wt, v, 0, 10000))
		case 1014:
			hopp[1].Tap = prosent(wt, v)
		case 1020:
			hopp[1].Tap5 = prosent(wt, v)
		case 1029:
			hopp[2].Ms = enDes32(pbFloat(wt, v, 0, 10000))
		case 1027:
			hopp[2].Tap = prosent(wt, v)
		case 1028:
			hopp[2].Tap5 = prosent(wt, v)
		case 1005:
			hopp[3].Ms = enDes32(pbFloat(wt, v, 0, 10000))
		case 1004:
			hopp[3].Tap = prosent(wt, v)
		case 1021:
			hopp[3].Tap5 = prosent(wt, v)
		case 1008:
			if wt == 2 {
				s.B24 = tolkBaand(d)
			}
		case 1009:
			if wt == 2 {
				s.B5 = tolkBaand(d)
			}
		case 1010:
			if wt == 2 {
				pbLes(d, func(nr, wt int, v uint64, _ []byte) {
					if t := ruterVarsler[nr]; wt == 0 && v != 0 && t != "" && !slices.Contains(s.Varsler, t) {
						s.Varsler = append(s.Varsler, t)
					}
				})
			}
		case 1030:
			s.IPSek = math.Round(float64(pbFloat(wt, v, 0, 1e9)))
		case 1035:
			s.UtenNet = wt == 0 && v != 0
		}
	})
	for i, maal := range []**Hopp{&s.Antenne, &s.Punkt, &s.Punkt6, &s.Nett} {
		if h := hopp[i]; h != (Hopp{}) { // null i alt betyr at ruteren ikke måler dette leddet
			*maal = &h
		}
	}
	return s
}

// tapSerie gjør kvartminuttene i ruterens ringbuffer om til ett tall per minutt, eldst først.
func tapSerie(navn string, ring []float32, teller uint64) (TapSerie, bool) {
	n := len(ring)
	if n < 4 || teller == 0 {
		return TapSerie{}, false
	}
	antall := n
	if teller < uint64(n) {
		antall = int(teller)
	}
	antall = min(antall, srutSerie*4)
	antall -= antall % 4
	ut := TapSerie{Navn: navn, Serie: []float32{}}
	var alt float64
	for i := antall; i > 0; i -= 4 {
		var sum float64
		for k := range 4 {
			x := float64(ring[(teller-uint64(i)+uint64(k))%uint64(n)])
			if math.IsNaN(x) || x < 0 {
				x = 0
			}
			sum += min(x, 1)
		}
		m := enDes32(float32(100 * sum / 4))
		alt += 100 * sum / 4
		ut.Verst = max(ut.Verst, m)
		ut.Serie = append(ut.Serie, m)
	}
	if len(ut.Serie) == 0 {
		return ut, false
	}
	ut.Snitt = enDes32(float32(alt / float64(len(ut.Serie))))
	return ut, true
}

// tolkRuterHist leser svaret på get_history fra ruteren: tapet mot kjente mål, og ruterens hendelseslogg.
// Navnetjenernes adresser ligger i svaret, men leses ikke ut. De får nummer i stedet.
func tolkRuterHist(b []byte, na int64) (tap []TapSerie, logg []UXHendelse, ok bool) {
	d := pbDel(b, 3006)
	if d == nil {
		return nil, nil, false
	}
	var teller uint64
	ringer := map[int][]float32{}
	var dns [][]float32
	pbLes(d, func(nr, wt int, v uint64, d []byte) {
		switch nr {
		case 2:
			if wt == 0 {
				teller = v
			}
		case 1003, 1004, 1005, 1006, 1007, 1008:
			ringer[nr] = pbFloater(ringer[nr], wt, v, d, 4000)
		case 1009:
			if wt == 2 && len(dns) < 4 {
				var ring []float32
				pbLes(pbDel(d, 2), func(nr, wt int, v uint64, d []byte) {
					if nr == 2 {
						ring = pbFloater(ring, wt, v, d, 4000)
					}
				})
				dns = append(dns, ring)
			}
		case 1010:
			if wt == 2 {
				logg = tolkUXLogg(d, na)
			}
		}
	})
	legg := func(navn string, ring []float32) {
		if s, ok := tapSerie(navn, ring, teller); ok {
			tap = append(tap, s)
		}
	}
	legg("Starlink-punktet", ringer[1003])
	legg("Starlink-punktet (IPv6)", ringer[1004])
	legg("Google", ringer[1005])
	legg("Google (IPv6)", ringer[1006])
	legg("Cloudflare", ringer[1007])
	legg("Cloudflare (IPv6)", ringer[1008])
	for i, r := range dns {
		navn := "Navnetjeneren (DNS)"
		if len(dns) > 1 {
			navn = "Navnetjener " + strconv.Itoa(i+1) + " (DNS)"
		}
		legg(navn, r)
	}
	return tap, logg, true
}

// ---------- Starlinks egen hendelseslogg ----------

// UXHendelse er én linje i loggen antennen og ruteren fører selv. Hvilken enhet det gjelder, leses ikke ut.
type UXHendelse struct {
	S     int64   // start, unix
	D     float32 // sekunder
	Grunn int
	Alvor bool
}

// uxTekst er hendelsene programmet ikke alt fanger opp selv. Brudd, ny IP-adresse og batteri er med andre steder.
var uxTekst = map[int][2]string{
	12: {"Mye pakketap ned", "Antennen mistet mange pakker på vei ned fra satellitten."},
	13: {"Ruteren ble nullstilt", "Ruteren ble satt tilbake til fabrikkoppsett."},
	14: {"Ruteren startet på nytt", "En omstart av ruteren gir et par minutter uten nett."},
	15: {"Ruteren mistet strømmen", "Ruteren ble slått av og på, eller strømmen var borte."},
	16: {"Oppsettet i ruteren ble endret", "Noen endret innstillinger i Starlink-appen, eller Starlink gjorde det."},
	17: {"Ruteren fikk ny programvare", "Starlink oppdaterer ruteren selv."},
	18: {"Ruteren ble for varm", "Gi ruteren luft rundt seg."},
	20: {"Omstart etter nytt oppsett", "Utstyret startet på nytt for å ta i bruk nye innstillinger."},
	22: {"Svakt signal over tid", "Signalet var svakt lenge, ofte på grunn av kraftig regn eller våt snø."},
	23: {"Ingen forbindelse på kabelen", "Kabelen mellom antennen og ruteren var uten kontakt. Sjekk pluggene."},
	24: {"Treg kabel", "Kabelen gikk saktere enn den skal. Sjekk kabel og plugger."},
	25: {"Kabelen gikk på 100 Mbit/s", "Kabelen gikk saktere enn den skal. Sjekk kabel og plugger."},
	26: {"Tapte pinger til Starlink-punktet", "Ruteren mistet kontakt med Starlink-punktet på bakken en stund."},
	27: {"Tapte pinger til Starlink-punktet (IPv6)", "Gjelder bare IPv6. Det meste går over IPv4 i stedet."},
	28: {"Mye tap på en kabel i hjemmet", "En kabel fra ruteren til en enhet mistet mange pakker."},
	29: {"Mye tap på kabelen til antennen", "Sjekk kabelen mellom ruteren og antennen."},
	30: {"En enhet fikk ikke adresse", "Ruteren klarte ikke å gi en enhet adresse på nettet."},
	31: {"Ruteren er tom for adresser", "Det er flere enheter enn ruteren har adresser til."},
	32: {"Navnetjeneren svarte ikke", "Nettsider kan bruke lang tid på å åpne når dette skjer."},
	33: {"Navnetjeneren svarte ikke (IPv6)", "Gjelder bare IPv6."},
	34: {"Egen navnetjener slått av", "Ruteren sluttet å bruke navnetjeneren som er satt opp."},
	35: {"Egen navnetjener slått på", "Ruteren bruker navnetjeneren som er satt opp."},
	36: {"For mange enheter på Wi-Fi", "Ruteren har nådd grensen for hvor mange enheter den tar imot."},
	37: {"For mange enheter på Wi-Fi", "Ruteren har nådd grensen for hvor mange enheter den tar imot."},
	38: {"Mesh-punktene byttet vei", "Skjer det ofte, står punktene for langt fra hverandre."},
	39: {"Ruteren er full av forbindelser", "En enhet har åpnet svært mange forbindelser samtidig."},
	40: {"Ruteren mistet kontakt med antennen", "Sjekk kabelen mellom ruteren og antennen."},
	41: {"Antennen er koblet i feil kontakt", "Kabelen fra antennen skal i kontakten merket for den."},
	42: {"En enhet kobler til og fra", "En enhet mistet Wi-Fi flere ganger. Den står kanskje for langt unna."},
	43: {"En enhet bytter bånd", "En enhet hoppet mellom 2,4 og 5 GHz flere ganger."},
	44: {"En enhet bytter mesh-punkt", "En enhet hoppet mellom mesh-punktene flere ganger."},
	45: {"Et mesh-punkt bytter forbindelse", "Skjer det ofte, står punktet for langt unna ruteren."},
	46: {"Treg forbindelse mellom mesh-punktene", "Flytt punktene nærmere hverandre, eller bruk kabel."},
	47: {"Mange naboer på samme kanal", "Naboenes nett tok mye plass på Wi-Fi-kanalen."},
	48: {"En enhet åpner svært mange forbindelser", "Kan være fildeling, eller en enhet som er blitt infisert."},
	49: {"Treg kabel i hjemmet", "En kabel fra ruteren til en enhet gikk saktere enn den skal."},
	51: {"Mesh-forbindelsen faller ut og inn", "Flytt punktene nærmere hverandre, eller bruk kabel."},
	53: {"Ingen forbindelse på kabelen til antennen", "Sjekk kabelen mellom ruteren og antennen."},
}

func tolkUXLogg(b []byte, na int64) (ut []UXHendelse) {
	pbLes(b, func(nr, wt int, _ uint64, d []byte) {
		if nr != 1 || wt != 2 || len(ut) >= uxMaks {
			return
		}
		var h UXHendelse
		pbLes(d, func(nr, wt int, v uint64, _ []byte) {
			if wt != 0 {
				return
			}
			switch nr {
			case 1:
				h.Alvor = v == 1
			case 2:
				if v < 1000 {
					h.Grunn = int(v)
				}
			case 3:
				h.S = dishTid(int64(v), na)
			case 4:
				if v < 7*86400*1e9 {
					h.D = enDes32(float32(float64(v) / 1e9))
				}
			}
		})
		if _, kjent := uxTekst[h.Grunn]; h.S > 0 && kjent {
			ut = append(ut, h)
		}
	})
	return ut
}

const uxRo = 1800 // samme slags hendelse innen en halv time blir én linje

// uxNye gjør hendelsene om til linjer i loggen. De som alt står der, og gjentakelser rett etter, hoppes over.
func uxNye(ux []UXHendelse, har []Hendelse) (ut []Hendelse) {
	sist := map[string][]int64{}
	for _, h := range har {
		if h.Slag != "" {
			sist[h.Slag] = append(sist[h.Slag], h.T)
		}
	}
	ux = slices.Clone(ux)
	slices.SortStableFunc(ux, func(a, b UXHendelse) int { return int(a.S - b.S) })
	for _, h := range ux {
		slag := "sl_" + strconv.Itoa(h.Grunn)
		if slices.ContainsFunc(sist[slag], func(t int64) bool { return h.S-t < uxRo && t-h.S < uxRo }) {
			continue
		}
		sist[slag] = append(sist[slag], h.S)
		t := uxTekst[h.Grunn]
		tekst := "Fra Starlinks egen logg."
		if h.D >= 1 {
			tekst += " Varte i " + varselVarighet(int(h.D)) + "."
		}
		ut = append(ut, Hendelse{T: h.S, Gruppe: "antenne", Tittel: t[0], Tekst: tekst, Alvor: h.Alvor, Slag: slag, Raad: t[1]})
	}
	return ut
}

// fraStarlink legger nye linjer fra Starlinks egen logg inn på riktig sted i «Alt som har skjedd». Uten varsel.
func (g *Logg) fraStarlink(ux []UXHendelse) {
	if len(ux) == 0 {
		return
	}
	g.mu.Lock()
	tomt := g.tomt
	g.mu.Unlock()
	ux = slices.DeleteFunc(slices.Clone(ux), func(h UXHendelse) bool { return h.S <= tomt }) // tømt av brukeren: kommer ikke tilbake
	g.leggSortert(uxNye(ux, g.alle()))
}

// ---------- Løkka ----------

func (l *Lokal) srutLokke(ctx context.Context, valgt func() (string, bool)) {
	feil := 0
	vent := 8 * time.Second
	var nesteHist, sistTap time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(vent):
		}
		if _, paa := valgt(); !paa {
			l.settSrut(nil)
			vent, feil = 10*time.Second, 0
			continue
		}
		if maalPause.Load() {
			vent = 5 * time.Second
			continue
		}
		na := time.Now()
		b, err := spoerRuter(ctx, ruterSporStatus)
		var s *Srut
		if err == nil {
			s = tolkRuterStatus(b)
		}
		if s == nil {
			// Egen ruter eller omkobling (bypass): da finnes ingen Starlink-ruter, og det spørres sjelden.
			feil++
			vent = srutHver
			if feil >= 3 {
				l.settSrut(nil)
				vent = 5 * time.Minute
			}
			if feil > 12 {
				vent = 30 * time.Minute
			}
			continue
		}
		feil, vent = 0, srutHver
		s.Tid = na.Unix()
		l.mu.Lock()
		if l.srut != nil && na.Sub(sistTap) < 3*srutHistHver { // eldre tapsgrafer ville sett ferske ut
			s.Tap = l.srut.Tap
		}
		l.mu.Unlock()
		if na.After(nesteHist) {
			nesteHist = na.Add(srutHistHver)
			if h, err := spoerRuter(ctx, ruterSporHist); err == nil {
				if tap, ux, ok := tolkRuterHist(h, na.Unix()); ok {
					s.Tap, sistTap = tap, na
					if l.vedLogg != nil {
						l.vedLogg(ux)
					}
				}
			}
		}
		l.settSrut(s)
	}
}

func (l *Lokal) settSrut(s *Srut) {
	l.mu.Lock()
	l.srut = s
	l.mu.Unlock()
}
