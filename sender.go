package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Hver time sendes et sammendrag av de ferdige timene til starlink.iversenonline.no. Det er bare tall:
// postnummer, abonnement, antenne, programversjon, operativsystem, ping-metode, når du godtok vilkårene, og målingene.
// Ingen navn, adresse eller annet. Er nettet nede, ligger målingene i kø her og sendes når nettet er tilbake (inntil sju døgn).
// Svaret fra serveren brukes bare til kvittering, sammenligning, vær og kartpunkt. Det kan aldri starte noe i programmet.
const (
	mottak    = nettsted + "/vakt.php"
	koDager   = 7
	maksTimer = 168
)

var sendKlient = &http.Client{
	Timeout: 25 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
		Proxy:             http.ProxyFromEnvironment,
		ForceAttemptHTTP2: true,
	},
	// Ingen videresending: svaret skal komme fra vår adresse og ingen annen.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Time er sammendraget av én time, slik det sendes.
type Time struct {
	T  int64    `json:"t"`            // starten av timen, unix
	N  int      `json:"n"`            // minutter med måling
	A  float32  `json:"a"`            // median ping 1.1.1.1
	B  float32  `json:"b"`            // median ping 8.8.8.8
	X  float32  `json:"x"`            // typisk 95-persentil
	J  float32  `json:"j"`            // jitter
	L  float32  `json:"l"`            // pakketap %
	O  int      `json:"o"`            // sekunder med brudd
	V  float32  `json:"v"`            // median ping vg.no
	R  float32  `json:"r,omitempty"`  // ruteren: median svartid (bare tallet, aldri adressen)
	RL float32  `json:"rl,omitempty"` // ruteren: tapte pinger i prosent
	H  *float32 `json:"h,omitempty"`  // antennen: andel av tiden sikten er hindret, prosent
	PP float32  `json:"pp,omitempty"` // antennen: egen ping til Starlink-punktet
	PD float32  `json:"pd,omitempty"` // antennen: tapte pinger til Starlink-punktet, prosent
	// Sekunder med brudd fordelt på årsak (summen kan være lavere enn O når årsaken er ukjent)
	OH int `json:"oh,omitempty"` // hindring
	ON int `json:"on,omitempty"` // Starlink-nettet
	OA int `json:"oa,omitempty"` // antennen selv
	OL int `json:"ol,omitempty"` // hjemmenettet
	OU int `json:"ou,omitempty"` // etter ruteren, uten at antennen har sagt hvorfor
}

type rapport struct {
	V        int       `json:"v"`
	ID       string    `json:"id"`
	Nokkel   string    `json:"nokkel"`
	Postnr   string    `json:"postnr"`
	Plan     string    `json:"plan"`
	Kit      string    `json:"kit"`
	Ver      string    `json:"ver"`
	OS       string    `json:"os"`
	Metode   string    `json:"metode"`
	Samtykke string    `json:"samtykke"`
	Vilkar   int       `json:"vilkar"`
	PingHver int       `json:"iv,omitempty"`   // sekunder mellom pingene
	Nett     string    `json:"nett"`           // nettypen brukeren har valgt. Serveren avgjør selv om det er Starlink
	Sted     []float64 `json:"sted,omitempty"` // valgfritt: stedet fra kartet, avrundet til en rute på ca. 3 x 5 km
	Naa      *naaTall  `json:"naa,omitempty"`  // linja akkurat nå, så en ny bruker synes hos oss med en gang
	Timer    []Time    `json:"timer"`
	Fart     []Fart    `json:"fart"`
}

// naaTall er et øyeblikksbilde: pingen i siste målte minutt og hvor mange minutter som er målt siste time.
// A, L, O og R er timen så langt: median ping, pakketap, sekunder med brudd og ruterens svartid.
type naaTall struct {
	P float32 `json:"p"`
	P2 float32 `json:"p2,omitempty"` // siste minutt: median ping mot 8.8.8.8
	PV float32 `json:"pv,omitempty"` // siste minutt: median mot vg.no
	J float32 `json:"j,omitempty"`   // siste minutt: jitter
	M int     `json:"m"`
	A float32 `json:"a"`
	L float32 `json:"l"`
	O int     `json:"o"`
	R float32 `json:"r,omitempty"`
}

// bestillSending ber sendeløkka sende med en gang (etter oppsett og etter en fartstest), uten å vente på neste runde.
func (a *App) bestillSending() {
	select {
	case a.sendNa <- struct{}{}:
	default:
	}
}

// Vaer er været i kommunen for én time (fra MET, hentet av serveren).
type Vaer struct {
	T      int64    `json:"t"`
	Temp   *float64 `json:"temp"`
	Nedbor *float64 `json:"nedbor"`
	Vind   *float64 `json:"vind"`
	Sky    *float64 `json:"sky"`
	Sym    *string  `json:"sym"`
	Kp     *float64 `json:"kp"`
}

type Punkt struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type Pop struct {
	Kode string `json:"kode"`
	Navn string `json:"navn"`
}

type sendtStatus struct {
	Time int64 `json:"time"` // siste time serveren har bekreftet
	Fart int64 `json:"fart"` // siste fartstest serveren har bekreftet
}

// timer slår sammen minutter til timer. Minutter med fartstest tas ikke med (fartstesten gir kunstig høy ping).
func timer(min []Minutt) []Time {
	var ut []Time
	var cur []Minutt
	flush := func() {
		if len(cur) < 10 {
			cur = cur[:0]
			return
		}
		var a, b, x, vv, rr, pp []float64
		var j, l, rl, hh, pd float64
		var o, rn, dn int
		for _, m := range cur {
			if m.RN {
				rn++
				rl += float64(m.RL)
				if m.R > 0 {
					rr = append(rr, float64(m.R))
				}
			}
			if m.DN {
				dn++
				hh += float64(m.H)
				pd += float64(m.PD)
				if m.PP > 0 {
					pp = append(pp, float64(m.PP))
				}
			}
			if m.A > 0 {
				a = append(a, float64(m.A))
			}
			if m.B > 0 {
				b = append(b, float64(m.B))
			}
			if m.X > 0 {
				x = append(x, float64(m.X))
			}
			if m.V > 0 {
				vv = append(vv, float64(m.V))
			}
			j += float64(m.J)
			l += float64(m.L)
			o += m.O
		}
		r := func(v float64) float32 { return float32(math.Round(v*10) / 10) }
		t := Time{T: cur[0].T - cur[0].T%3600, N: len(cur), A: r(median(a)), B: r(median(b)), X: r(median(x)),
			J: r(j / float64(len(cur))), L: r(l / float64(len(cur))), O: o, V: r(median(vv))}
		if rn >= 10 {
			t.R, t.RL = r(median(rr)), r(rl/float64(rn))
		}
		if dn >= 10 {
			h := float32(math.Round(hh/float64(dn)*100) / 100)
			t.H, t.PP, t.PD = &h, r(median(pp)), r(pd/float64(dn))
		}
		ut = append(ut, t)
		cur = cur[:0]
	}
	for _, m := range min {
		if m.F {
			continue
		}
		if len(cur) > 0 && m.T/3600 != cur[0].T/3600 {
			flush()
		}
		cur = append(cur, m)
	}
	flush()
	return ut
}

func (a *App) sendLokke(ctx context.Context) {
	a.mu.Lock()
	h := sha256.Sum256([]byte("send|" + a.cfg.ID))
	a.mu.Unlock()
	// Sendes én gang i timen, på et fast minutt per enhet (mellom :05 og :54) så ikke alle sender samtidig.
	// Rett etter start sendes det oftere, så en ny bruker raskt ser at delingen virker: første gang etter ett
	// minutt, hvert minutt de første ti minuttene, hvert femte minutt til det har gått to timer, deretter hvert kvarter.
	// Timesammendragene sendes bare én gang hver. Sendingene imellom er et lite øyeblikksbilde.
	startet := time.Now()
	forskyvning := time.Duration(5+binary.BigEndian.Uint32(h[:4])%50) * time.Minute
	vent := forsteSending
	var sistSendt time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(vent):
		case <-a.sendNa:
			if time.Since(sistSendt) < 15*time.Second { // aldri tettere enn dette, uansett hva som ber om det
				select {
				case <-ctx.Done():
					return
				case <-time.After(15 * time.Second):
				}
			}
		}
		if !a.godtatt() {
			vent = time.Minute // vilkårene er endret: ingenting sendes før brukeren har godtatt de nye
			continue
		}
		if !a.deler() {
			vent = time.Minute // brukeren har valgt «bare lokalt»: ingenting sendes
			continue
		}
		err := a.send(ctx)
		sistSendt = time.Now()
		a.mu.Lock()
		if err != nil {
			a.status.SendFeil = err.Error()
		} else {
			a.status.SendFeil = ""
		}
		a.mu.Unlock()
		if err != nil {
			log.Println("Sending:", err)
		}
		vent = time.Until(time.Now().Truncate(sendHver).Add(forskyvning))
		if vent < time.Minute {
			vent += sendHver
		}
		if siden := time.Since(startet); siden < 10*time.Minute {
			vent = time.Minute
		} else if siden < 2*time.Hour {
			vent = min(vent, 5*time.Minute)
		} else {
			vent = min(vent, 15*time.Minute) // øyeblikksbildet holdes ferskt hos oss, timesammendraget følger når timen er ferdig
		}
		if err != nil && errors.Is(err, errIngenKontakt) && vent > 10*time.Minute {
			vent = 10 * time.Minute // nettet er nede: prøv igjen snart, målingene ligger trygt i kø
		}
	}
}

var errIngenKontakt = errors.New("fikk ikke kontakt med starlink.iversenonline.no (målingene ligger i kø og sendes senere)")

func (a *App) lesSendt() sendtStatus {
	var s sendtStatus
	if b, err := os.ReadFile(filepath.Join(a.dir, "sendt.json")); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func (a *App) send(ctx context.Context) error {
	s := a.lesSendt()
	naa := time.Now().Truncate(time.Hour).Unix()
	fra := s.Time + 3600
	if grense := naa - koDager*24*3600; fra < grense {
		fra = grense
	}
	var tt []Time
	brudd := a.lager.alleBrudd(fra - 86400)
	for _, t := range timer(a.lager.minutter(fra)) {
		if t.T < naa && t.T > s.Time {
			t.OH, t.ON, t.OA, t.OL, t.OU = aarsakSekunder(brudd, t.T)
			tt = append(tt, t)
		}
	}
	if len(tt) > maksTimer {
		tt = tt[len(tt)-maksTimer:]
	}
	var ff []Fart
	for _, f := range a.lager.alleFart(s.Fart + 1) {
		if f.T > naa-koDager*24*3600 {
			ff = append(ff, f)
		}
	}
	a.mu.Lock()
	r := rapport{V: 1, ID: a.cfg.ID, Nokkel: a.cfg.Nokkel, Postnr: a.cfg.Postnr, Plan: a.cfg.Plan, Kit: a.cfg.Kit,
		Ver: versjon, OS: osNavn(), Metode: a.maal.hentMetode(), Samtykke: a.cfg.Godtatt, Vilkar: a.cfg.VilkarNr, Timer: tt, Fart: ff}
	r.PingHver = a.cfg.PingHver
	r.Nett = a.cfg.Nett
	if r.Nett == "" {
		r.Nett = "sl"
	}
	if a.cfg.Lat != 0 {
		r.Sted = []float64{a.cfg.Lat, a.cfg.Lon}
	}
	a.mu.Unlock()
	nu := &naaTall{}
	for _, m := range a.lager.minutter(time.Now().Unix() - 3600) {
		if m.N > 0 {
			nu.M++
			nu.P, nu.P2, nu.PV, nu.J = m.A, m.B, m.V, m.J
		}
	}
	if nu.M > 60 {
		nu.M = 60
	}
	// Timen vi er inne i, regnet rett fra minuttene, så tallene finnes fra første minutt (ikke først etter ti).
	var pa, pr []float64
	var tap float64
	var nm int
	for _, m := range a.lager.minutter(naa) {
		if m.N == 0 {
			continue
		}
		nm++
		tap += float64(m.L)
		nu.O += m.O
		if m.A > 0 {
			pa = append(pa, float64(m.A))
		}
		if m.RN && m.R > 0 {
			pr = append(pr, float64(m.R))
		}
	}
	if nm > 0 {
		nu.A, nu.L, nu.R = float32(median(pa)), float32(tap/float64(nm)), float32(median(pr))
	}
	r.Naa = nu
	body, _ := json.Marshal(r)
	req, _ := http.NewRequestWithContext(ctx, "POST", mottak, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon)
	res, err := sendKlient.Do(req)
	if err != nil {
		return errIngenKontakt
	}
	defer res.Body.Close()
	var svar struct {
		OK       bool            `json:"ok"`
		Why      string          `json:"why"`
		Starlink *bool           `json:"starlink"`
		Nett     string          `json:"nett"`
		Time     int64           `json:"time"`
		Fart     int64           `json:"fart"`
		Pop      *Pop            `json:"pop"`
		Sammen   json.RawMessage `json:"sammen"`
		Vaer     []Vaer          `json:"vaer"`
		Punkt    *Punkt          `json:"punkt"`
		Siste    int             `json:"siste"` // nyeste versjonsnummer hos oss: bare et hint om å se etter oppdatering nå
	}
	json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&svar)
	// Serveren kan ikke installere noe: hintet får bare programmet til å hente den signerte versjonsfila nå
	// i stedet for ved neste faste sjekk. Signaturen og kontrollsummen sjekkes som ellers.
	if egetNr, _ := strconv.Atoi(versjonNr); egetNr > 0 && svar.Siste > egetNr && svar.Siste != a.hintetNr {
		a.hintetNr = svar.Siste
		select {
		case a.oppdNa <- false: // som en vanlig sjekk: trinnvis utrulling og brukerens valg gjelder som ellers
		default:
		}
	}
	a.mu.Lock()
	if svar.Starlink != nil {
		a.status.Starlink = svar.Starlink
	}
	if nettValg[svar.Nett] {
		a.status.Nett = svar.Nett
	}
	a.mu.Unlock()
	if !svar.OK {
		switch svar.Why {
		case "ikke-starlink":
			return errors.New("ikke Starlink-nett: målingene sendes ikke (de lagres fortsatt her)")
		case "sjekk-utilgjengelig", "for-mange", "opptatt", "feil":
			return errIngenKontakt
		case "":
			return errors.New("serveren svarte ikke riktig (" + res.Status + ")")
		default:
			return errors.New("serveren avviste sendingen: " + svar.Why)
		}
	}
	if svar.Time > s.Time && svar.Time <= naa {
		s.Time = svar.Time
	}
	if svar.Fart > s.Fart && svar.Fart <= time.Now().Unix() {
		s.Fart = svar.Fart
	}
	b, _ := json.Marshal(s)
	os.WriteFile(filepath.Join(a.dir, "sendt.json"), b, 0o600)
	for _, v := range svar.Vaer {
		if v.T > 0 && v.T%3600 == 0 {
			a.lager.leggTilVaer(v)
		}
	}
	a.mu.Lock()
	a.status.SistSendt = time.Now().Unix()
	if svar.Pop != nil && len(svar.Pop.Kode) <= 16 {
		a.status.Pop = svar.Pop
	}
	if svar.Punkt != nil && svar.Punkt.Lat > 57 && svar.Punkt.Lat < 81 && svar.Punkt.Lon > -10 && svar.Punkt.Lon < 35 {
		a.punkt = svar.Punkt
	}
	if len(svar.Sammen) > 0 && json.Valid(svar.Sammen) {
		a.sammen = svar.Sammen
	}
	a.mu.Unlock()
	return nil
}

// slettHosOss ber serveren slette alt som er lagret fra denne enheten.
func (a *App) slettHosOss(ctx context.Context) error {
	a.mu.Lock()
	body, _ := json.Marshal(map[string]any{"v": 1, "slett": 1, "id": a.cfg.ID, "nokkel": a.cfg.Nokkel})
	a.mu.Unlock()
	req, _ := http.NewRequestWithContext(ctx, "POST", mottak, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon)
	res, err := sendKlient.Do(req)
	if err != nil {
		return errors.New("fikk ikke kontakt med serveren")
	}
	defer res.Body.Close()
	var svar struct {
		OK bool `json:"ok"`
	}
	json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&svar)
	if !svar.OK {
		return errors.New("serveren bekreftet ikke slettingen")
	}
	return nil
}

const (
	sendHver      = time.Hour
	forsteSending = time.Minute
)

// aarsakSekunder fordeler bruddene i én time (fra t) på årsak, i sekunder.
func aarsakSekunder(brudd []Brudd, t int64) (oh, on, oa, ol, ou int) {
	for _, b := range brudd {
		fra, til := b.S, b.S+int64(b.D)
		if fra < t {
			fra = t
		}
		if til > t+3600 {
			til = t + 3600
		}
		if til <= fra {
			continue
		}
		sek := int(til - fra)
		switch b.K {
		case "hindring":
			oh += sek
		case "nett":
			on += sek
		case "antenne":
			oa += sek
		case "lokal":
			ol += sek
		case "ute":
			ou += sek
		}
	}
	return
}
