package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

// Hver time sendes et sammendrag av de ferdige timene til starlink.iversenonline.no, og hvert kvarter et lite
// øyeblikksbilde med tallene for timen så langt. Slår brukeren av deling, sendes ingenting. Det er bare tall:
// postnummer, abonnement, antenne, programversjon, operativsystem, ping-metode, når du godtok vilkårene, og målingene.
// Har brukeren sagt ja til det, følger også antall GPS-satellitter, hvor mange grader antennen peker feil, og hvor mye av timen
// den smeltet snø. Aldri retningen eller posisjonen. Ingen navn, adresse eller annet. Er nettet nede, ligger målingene i kø her og sendes når nettet er tilbake (inntil 30 døgn).
// Svaret fra serveren brukes bare til kvittering, sammenligning, vær og kartpunkt. Det kan aldri starte noe i programmet.
const (
	mottak    = nettsted + "/vakt.php"
	koDager   = 30  // så lenge ligger usendte timer i kø (maskinen i dvale, nettet nede). Serveren godtar det samme
	maksTimer = 100 // timer per sending. Er køen lengre, sendes resten i de neste sendingene, eldst først
	sendRolig = 15  // minutter mellom øyeblikksbildene til vanlig. Teksten i veiviseren sier det samme
	sendIvrig = 3   // minutter med ett bilde i minuttet etter start, dvale og når nettet har vært borte
)

// sendIvrigTil: fram til dette tidspunktet sendes det hvert minutt. Settes ved start og når maskinen våkner.
var sendIvrigTil atomic.Int64

// sendKoMer: forrige sending tømte ikke køen, så neste kommer om et minutt.
var sendKoMer atomic.Bool

// nesteSending sier hvor lenge det er til neste sending. Til vanlig hvert kvarter (serveren kan be om sjeldnere, se takt.go), på et fast
// minutt og sekund per enhet så ikke alle sender samtidig. I den ivrige perioden hvert minutt.
func nesteSending(na time.Time, minutt int, sekund time.Duration, ivrig bool) time.Duration {
	neste := na.Truncate(time.Minute).Add(time.Minute + sekund)
	if neste.Sub(na) < 30*time.Second {
		neste = neste.Add(time.Minute)
	}
	if !ivrig {
		takt := int64(taktNaa())
		for (neste.Unix()/60)%takt != int64(minutt)%takt {
			neste = neste.Add(time.Minute)
		}
	}
	return neste.Sub(na)
}

// vaakneVakt oppdager at maskinen har sovet (klokka har hoppet mer enn ventetiden tilsier) og ber om
// sending med en gang. Da kommer køen inn straks, og vi ser at linja er oppe igjen.
func (a *App) vaakneVakt(ctx context.Context) {
	forrige := time.Now().Round(0) // uten den monotone klokka, som står stille i dvale
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(20 * time.Second):
		}
		na := time.Now().Round(0)
		hopp := na.Sub(forrige)
		forrige = na
		if hopp > 2*time.Minute || hopp < -time.Minute {
			oppeSiden.Store(na.Unix())
			sendIvrigTil.Store(na.Add(sendIvrig * time.Minute).Unix())
			select {
			case a.sendNa <- struct{}{}:
			default:
			}
		}
	}
}

var sendKlient = &http.Client{
	Timeout: 25 * time.Second,
	Transport: &http.Transport{
		IdleConnTimeout:   90 * time.Second, // en gammel forbindelse kan være død etter et nettbytte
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
	U  int      `json:"u,omitempty"`  // 1 = timen er ikke ferdig ennå. Den sendes på nytt når den er det (0.9.11)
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
	// Bare når brukeren har sagt ja til å dele dem (Config.DelMer, se antenneTall)
	G  *float32 `json:"g,omitempty"`  // antennen: snitt av antall GPS-satellitter
	GV *float32 `json:"gv,omitempty"` // antennen: grader fra den ideelle retningen (bare avviket, aldri retningen)
	VM *float32 `json:"vm,omitempty"` // antennen: andel av timen med snøsmelting, prosent

	varme *float32 // regnet ut av timer, sendes ikke før antenneTall flytter det til VM
	// Sekunder med brudd fordelt på årsak (summen kan være lavere enn O når årsaken er ukjent)
	OH int `json:"oh,omitempty"` // hindring
	ON int `json:"on,omitempty"` // Starlink-nettet
	OA int `json:"oa,omitempty"` // antennen selv
	OL int `json:"ol,omitempty"` // hjemmenettet
	OU int `json:"ou,omitempty"` // etter ruteren, uten at antennen har sagt hvorfor
	OP int `json:"op,omitempty"` // av dette: antennen fikk ny programvare (0.9.9), så det ikke telles som feil på linja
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
	AutoOppd bool      `json:"ao"`             // automatisk oppdatering er slått på
	OppdFeil bool      `json:"of,omitempty"`   // siste forsøk på å installere en ny versjon feilet (ja eller nei, aldri feilteksten)
	Butikk   bool      `json:"bu,omitempty"`   // installert fra Microsoft Store (0.9.12)
	FW       string    `json:"fw,omitempty"`   // antennens programvareversjon, bare når brukeren har sagt ja til den (Config.DelFW, fra 0.8.6)
	// Bare når brukeren har sagt ja til nettopp dette (Config.DelHjem, fra 0.9.1), se delhjem.go
	Hjem  *hjemTall      `json:"hj,omitempty"` // kabel eller Wi-Fi, bånd, signal og fart på koblingen
	Jorda map[string]int `json:"jr,omitempty"` // siste «Ping jorda rundt», millisekunder til hvert sted

	Timer []Time `json:"timer"`
	Fart  []Fart `json:"fart"`
}

// naaTall er et øyeblikksbilde: pingen i siste målte minutt og hvor mange minutter som er målt siste time.
// A, L, O og R er timen så langt: median ping, pakketap, sekunder med brudd og ruterens svartid.
type naaTall struct {
	P  float32 `json:"p"`
	P2 float32 `json:"p2,omitempty"` // siste minutt: median ping mot 8.8.8.8
	PV float32 `json:"pv,omitempty"` // siste minutt: median mot vg.no
	J  float32 `json:"j,omitempty"`  // siste minutt: jitter
	M  int     `json:"m"`
	A  float32 `json:"a"`
	L  float32 `json:"l"`
	O  int     `json:"o"`
	R  float32 `json:"r,omitempty"`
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
	Time int64 `json:"time"`           // siste time serveren har bekreftet
	Fart int64 `json:"fart"`           // siste fartstest serveren har bekreftet
	Delt int64 `json:"delt,omitempty"` // når delingen sist ble slått på: ingenting som er målt før dette, sendes
}

// timeMinst er så mange minutter en time må ha for å bli med. Under det er tallene for tilfeldige.
const timeMinst = 5

// timer slår sammen minutter til timer. Minutter med fartstest tas ikke med (fartstesten gir kunstig høy ping).
// Sparte maskinen strøm en del av timen, brukes svartidene fra resten: i sparemodus svarer maskinen selv tregere.
func timer(min []Minutt) []Time {
	var ut []Time
	var cur []Minutt
	flush := func() {
		if len(cur) < timeMinst {
			cur = cur[:0]
			return
		}
		var a, b, x, vv, rr, pp []float64
		var j, l, rl, hh, pd float64
		var o, rn, dn, vs, vanlige, nj int
		for _, m := range cur {
			if !m.SP {
				vanlige++
			}
		}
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
				if m.VS {
					vs++
				}
				if m.PP > 0 {
					pp = append(pp, float64(m.PP))
				}
			}
			l += float64(m.L)
			o += m.O
			if m.SP && vanlige >= timeMinst {
				continue
			}
			nj++
			j += float64(m.J)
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
		}
		r := func(v float64) float32 { return float32(math.Round(v*10) / 10) }
		t := Time{T: cur[0].T - cur[0].T%3600, N: len(cur), A: r(median(a)), B: r(median(b)), X: r(median(x)),
			J: r(j / float64(nj)), L: r(l / float64(len(cur))), O: o, V: r(median(vv))}
		if rn >= timeMinst {
			t.R, t.RL = r(median(rr)), r(rl/float64(rn))
		}
		if dn >= timeMinst {
			h := float32(math.Round(hh/float64(dn)*100) / 100)
			v := r(100 * float64(vs) / float64(dn))
			t.H, t.PP, t.PD, t.varme = &h, r(median(pp)), r(pd/float64(dn)), &v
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
	// Et lite øyeblikksbilde (pingen nå og timen så langt) sendes hvert kvarter, og hvert minutt de
	// første tre minuttene etter start og dvale. Timesammendragene sendes bare én gang hver, når timen er
	// ferdig. Det som ikke kom fram, ligger i kø og sendes senere. Første sending kommer ett minutt etter start.
	sekund := time.Duration(2+binary.BigEndian.Uint32(h[:4])%56) * time.Second
	minutt := int(binary.BigEndian.Uint32(h[4:8]) % (2 * taktMest))
	sendIvrigTil.Store(time.Now().Add(sendIvrig * time.Minute).Unix())
	go a.vaakneVakt(ctx)
	vent := forsteSending
	var sistSendt time.Time
	avvist, stille := 0, 0 // avvisninger på rad, og forsøk på rad uten svar mens nettet ellers virker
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
			a.mu.Lock()
			a.status.SendFeil = "" // en gammel sendefeil gjelder ikke når ingenting skal sendes
			a.mu.Unlock()
			continue
		}
		if why := a.manglerSted(time.Now().Unix()); why != "" {
			a.mu.Lock()
			a.status.SendFeil = why
			a.mu.Unlock()
			vent = 5 * time.Minute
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
		hosOss := errors.Is(err, errIngenKontakt) && (a.maal.naa().Brudd || !harNett())
		if hosOss && !errors.Is(err, errForMange) {
			// Nettet er borte: når det kommer tilbake, vil vi se det med en gang og få inn køen.
			sendIvrigTil.Store(time.Now().Add(sendIvrig * time.Minute).Unix())
		}
		ivrig := time.Now().Unix() < sendIvrigTil.Load() || (err == nil && sendKoMer.Load())
		vent = nesteSending(time.Now(), minutt, sekund, ivrig)
		var av avvistFeil
		switch {
		case err == nil:
			avvist, stille = 0, 0
		case errors.Is(err, errForMange):
			vent += 9 * time.Minute // serveren ber oss vente: ikke spør igjen før om ti minutter
		case errors.As(err, &av):
			avvist++
			vent += ventEtterAvvisning(avvist) // serveren sa nei: det hjelper ikke å spørre hvert minutt
		case errors.Is(err, errIngenKontakt):
			if hosOss {
				stille = 0
				vent += time.Minute // nettet er nede: prøv litt sjeldnere, målingene ligger trygt i kø
			} else {
				stille++
				vent += ventUtenSvar(stille) // nettet virker, men serveren svarer ikke: gi den ro
			}
		}
	}
}

var errIngenKontakt = errors.New("fikk ikke kontakt med starlink.iversenonline.no (målingene ligger i kø og sendes senere)")

// errForMange: serveren har fått for mange sendinger fra adressen eller enheten den siste timen.
var errForMange = fmt.Errorf("%w", errIngenKontakt)

// avvistFeil er et svar der serveren sier nei til sendingen. Da prøves det sjeldnere, se ventEtterAvvisning.
type avvistFeil struct{ tekst string }

func (e avvistFeil) Error() string { return e.tekst }

// ventUtenSvar gir ekstra ventetid når serveren er nede: 1, 2, 4, 8 og deretter 15 minutter. Da får den ikke alle på en gang
// når den kommer tilbake, og målingene ligger trygt i kø imens.
func ventUtenSvar(n int) time.Duration {
	return min(time.Minute<<min(max(n, 1)-1, 4), 15*time.Minute)
}

// ventEtterAvvisning gir ekstra ventetid etter n avvisninger på rad: 5, 10, 20 og 40 minutter, deretter en time.
// En sending brukeren selv utløser (for eksempel ved å lagre innstillinger), går likevel med en gang.
func ventEtterAvvisning(n int) time.Duration {
	if n < 1 {
		return 0
	}
	if n > 5 {
		n = 5
	}
	d := 5 * time.Minute << (n - 1)
	if d > time.Hour {
		d = time.Hour
	}
	return d
}

// startKoNaa brukes når deling slås på: bare målinger fra nå av sendes. Det som ble målt mens delingen var av,
// blir liggende på maskinen og sendes aldri.
// Kan det ikke skrives, skal delingen ikke slås på: ellers ville de gamle målingene blitt med i neste sending.
func (a *App) startKoNaa() error {
	b, _ := json.Marshal(sendtFraNaa())
	return skrivTrygt(filepath.Join(a.dir, "sendt.json"), b)
}

func sendtFraNaa() sendtStatus {
	na := time.Now()
	return sendtStatus{Time: na.Truncate(time.Hour).Unix(), Fart: na.Unix(), Delt: na.Unix()}
}

// gyldigVaer slipper bare gjennom vær for hele timer i tidsrommet, med rimelige tall og et kjent symbolformat.
// Svaret fra serveren skal aldri kunne fylle disken eller legge fremmed tekst inn i oversikten.
func gyldigVaer(v Vaer, fra, til int64) bool {
	if v.T < fra || v.T > til || v.T%3600 != 0 {
		return false
	}
	if v.Sym != nil && !reSym.MatchString(*v.Sym) {
		return false
	}
	innen := func(p *float64, lo, hi float64) bool { return p == nil || (*p >= lo && *p <= hi) }
	return innen(v.Temp, -90, 60) && innen(v.Nedbor, 0, 500) && innen(v.Vind, 0, 150) && innen(v.Sky, 0, 100) && innen(v.Kp, 0, 9)
}

// lesSendt sier hvor langt det er sendt. Finnes ikke fila, er ingenting sendt. Kan den ikke leses, vet vi ikke hva
// brukeren har sagt ja til å dele, og da sendes ingenting. Er innholdet ødelagt, begynner sendingen fra nå av.
func (a *App) lesSendt() (sendtStatus, error) {
	b, err := os.ReadFile(filepath.Join(a.dir, "sendt.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return sendtStatus{}, nil
	} else if err != nil {
		return sendtStatus{}, err
	}
	var s sendtStatus
	if json.Unmarshal(b, &s) != nil {
		return sendtFraNaa(), nil
	}
	return s, nil
}

func (a *App) send(ctx context.Context) error {
	if err := a.aapneNokkelen(); err != nil {
		return errors.New("nøkkellageret på maskinen svarer ikke. Målingene ligger i kø")
	}
	utgave := antUtgave.Load()
	pingHver := a.maal.hver() // før låsen: den spør innstillingene selv
	s, err := a.lesSendt()
	if err != nil {
		return errors.New("fant ikke ut hva som er sendt før. Målingene ligger i kø")
	}
	naa := time.Now().Truncate(time.Hour).Unix()
	fra := s.Time + 3600
	if grense := naa - koDager*24*3600; fra < grense {
		fra = grense
	}
	var tt []Time
	brudd := a.lager.alleBrudd(fra - 86400)
	a.mu.Lock()
	mer := a.cfg.DelMer == delMerJa
	a.mu.Unlock()
	for _, t := range timer(a.lager.minutter(fra)) {
		if t.T <= naa && t.T > s.Time {
			if t.T == naa { // timen som går: den vises hos oss med en gang, og erstattes når den er ferdig
				t.U = 1
			}
			t.OH, t.ON, t.OA, t.OL, t.OU = aarsakSekunder(brudd, t.T)
			t.OP = planlagtSekunder(brudd, t.T)
			if mer {
				innsikt.antenneTall(&t)
			}
			tt = append(tt, t)
		}
	}
	// Eldst først: serveren kvitterer for den nyeste timen den fikk, så resten av køen kommer i neste sending.
	sendKoMer.Store(len(tt) > maksTimer)
	if len(tt) > maksTimer {
		tt = tt[:maksTimer]
	}
	var ff []Fart
	for _, f := range a.lager.alleFart(s.Fart + 1) {
		if f.T > naa-koDager*24*3600 && !f.AL {
			ff = append(ff, fartTilSending(f))
		}
	}
	if len(ff) > maksTimer { // eldst først, resten i neste sending
		ff = ff[:maksTimer]
		sendKoMer.Store(true)
	}
	a.mu.Lock()
	r := rapport{V: 1, ID: a.cfg.ID, Nokkel: a.cfg.Nokkel, Postnr: a.cfg.Postnr, Plan: a.cfg.Plan, Kit: a.cfg.Kit,
		Ver: versjon, OS: osNavn(), Metode: a.maal.hentMetode(), Samtykke: a.cfg.Godtatt, Vilkar: a.cfg.VilkarNr, Timer: tt, Fart: ff}
	r.PingHver = pingHver
	r.AutoOppd, r.OppdFeil = a.cfg.AutoOppdater, a.status.OppdFeil
	r.Butikk = iButikk()
	delFW, delHjem := a.cfg.delerFW(), a.cfg.DelHjem == delMerJa
	r.Nett = a.cfg.Nett
	if r.Nett == "" {
		r.Nett = "sl"
	}
	if a.cfg.Lat != 0 {
		r.Sted = []float64{a.cfg.Lat, a.cfg.Lon}
	}
	a.mu.Unlock()
	if delFW && innsikt.gjelderHer() { // etter at låsen er sluppet: innsikten har sin egen lås
		r.FW = innsikt.sisteSw()
	}
	if delHjem {
		r.Hjem, r.Jorda = a.hjemTilDeling()
	}
	r.Naa = regnNaa(a.lager.minutter(time.Now().Unix()-3600), brudd, naa, s.Delt)
	if antUtgave.Load() != utgave { // målingene hører til ett sted og postnummeret til et annet: begynn på nytt
		a.bestillSending()
		return errors.New("stedet ble byttet. Målingene sendes om litt")
	}
	body, _ := json.Marshal(r)
	for len(body) > 60000 && len(r.Timer) > 1 { // serveren tar imot 64 kB: del opp heller enn å bli avvist
		r.Timer = r.Timer[:len(r.Timer)/2]
		sendKoMer.Store(true)
		body, _ = json.Marshal(r)
	}
	req, _ := http.NewRequestWithContext(ctx, "POST", mottak, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon)
	res, err := sendKlient.Do(req)
	if err != nil {
		return errIngenKontakt
	}
	huskSending(r)
	a.mu.Lock()
	forsteGang := !a.cfg.HarSendt
	a.cfg.HarSendt = true
	a.mu.Unlock()
	if forsteGang {
		a.lagre()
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
		Varsel   []Vaer          `json:"varsel"`
		Punkt    *Punkt          `json:"punkt"`
		Takt     int             `json:"takt"`   // minutter mellom sendingene, se takt.go
		Siste    int             `json:"siste"`  // nyeste versjonsnummer hos oss: bare et hint om å se etter oppdatering nå
		Butikk   int             `json:"butikk"` // nyeste versjonsnummer som er godkjent i Microsoft Store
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
	if egetNr, _ := strconv.Atoi(versjonNr); iButikk() && egetNr > 0 && svar.Butikk > egetNr { // Windows oppdaterer selv, men kan vente lenge når programmet alltid er i gang
		a.settOppd("En nyere versjon er klar i Microsoft Store. Windows henter den av seg selv, eller du kan åpne Microsoft Store og hente den nå.", nil)
	}
	if svar.OK {
		settTakt(svar.Takt)
	}
	a.mu.Lock()
	if svar.Starlink != nil {
		a.status.Starlink = svar.Starlink
	}
	if nettValg[svar.Nett] {
		a.status.Nett = svar.Nett
	}
	a.mu.Unlock()
	if svar.Starlink != nil {
		a.spoerOmNett(*svar.Starlink)
	}
	if !svar.OK {
		switch svar.Why {
		case "ikke-starlink":
			return avvistFeil{"ikke Starlink-nett: målingene sendes ikke (de lagres fortsatt her)"}
		case "for-mange":
			return errForMange
		case "sjekk-utilgjengelig", "opptatt", "feil":
			return errIngenKontakt
		case "":
			return avvistFeil{"serveren svarte ikke riktig (" + res.Status + ", " + svarType(res) + ")"}
		default:
			return avvistFeil{"serveren avviste sendingen: " + rensTekst(svar.Why, 80)}
		}
	}
	if t := min(svar.Time, naa-3600); t > s.Time { // timen som går, er aldri levert: den sendes på nytt når den er ferdig
		s.Time = t
	}
	if svar.Fart > s.Fart && svar.Fart <= time.Now().Unix() {
		s.Fart = svar.Fart
	}
	b, _ := json.Marshal(s)
	skrivTrygt(filepath.Join(a.dir, "sendt.json"), b)
	var sam struct {
		Omraade *Andre `json:"omraade"`
	}
	if json.Unmarshal(svar.Sammen, &sam) == nil {
		if b := a.lager.andreVedBrudd(sam.Omraade, time.Now().Unix()); b != nil {
			hendelser.legg(Hendelse{T: time.Now().Unix(), Gruppe: "brudd", Tittel: "Var det bare deg?", Tekst: "Bruddet kl. " + kl(b.S) + ": " + andreTekst(b.Andre)})
		}
	}
	a.mu.Lock()
	a.status.SistSendt = time.Now().Unix()
	a.mu.Unlock()
	if antUtgave.Load() != utgave { // svaret gjelder stedet vi forlot
		a.bestillSending()
		return nil
	}
	// Været brukes bare til visning. Likevel sjekkes hver rad: riktig tidsrom, rimelige tall og høyst 60 rader.
	na := time.Now().Unix()
	var varsel []Vaer
	for _, v := range svar.Varsel {
		if len(varsel) < 24 && gyldigVaer(v, na-3600, na+36*3600) {
			varsel = append(varsel, v)
		}
	}
	if len(varsel) > 0 {
		settVarsel(varsel)
	}
	for i, v := range svar.Vaer {
		if i >= 60 {
			break
		}
		if gyldigVaer(v, na-72*3600, na+3600) {
			a.lager.leggTilVaer(v)
		}
	}
	a.mu.Lock()
	if svar.Pop != nil {
		a.status.Pop = &Pop{Kode: rensTekst(svar.Pop.Kode, 16), Navn: rensTekst(svar.Pop.Navn, 40)}
	}
	if svar.Punkt != nil && svar.Punkt.Lat > 57 && svar.Punkt.Lat < 81 && svar.Punkt.Lon > -10 && svar.Punkt.Lon < 35 {
		a.punkt = svar.Punkt
	}
	if len(svar.Sammen) > 0 && json.Valid(svar.Sammen) {
		a.sammen = svar.Sammen
	}
	a.mu.Unlock()
	landet.nytt(svar.Sammen, time.Now().Unix())
	return nil
}

// regnNaa lager øyeblikksbildet av minuttene den siste timen. timen er starten på timen vi er inne i. Minutter
// som ble målt før delingen ble slått på (delt), tas ikke med: de skal aldri sendes.
func regnNaa(mm []Minutt, brudd []Brudd, timen, delt int64) *naaTall {
	nu := &naaTall{}
	// Timen vi er inne i, regnet rett fra minuttene, så tallene finnes fra første minutt (ikke først etter ti).
	var pa, pr []float64
	var tap float64
	var nm int
	for _, m := range mm {
		if m.N == 0 || m.T < delt {
			continue
		}
		nu.M++
		if m.F { // vår egen hastighetstest fylte linja: brudd teller, svartidene gjør ikke
			if m.T >= timen {
				nu.O += m.O
			}
			continue
		}
		nu.P, nu.P2, nu.PV, nu.J = m.A, m.B, m.V, m.J
		if m.T < timen {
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
	if nu.M > 60 {
		nu.M = 60
	}
	if _, _, oa, ol, _ := aarsakSekunder(brudd, timen); oa+ol > 0 {
		nu.O = max(0, nu.O-oa-ol) // omstart av antennen og feil i hjemmenettet skal ikke se ut som brudd hos Starlink for de andre
	}
	if nm > 0 {
		nu.A, nu.L, nu.R = float32(median(pa)), float32(tap/float64(nm)), float32(median(pr))
	}
	return nu
}

// rensTekst kutter en tekst fra serveren og fjerner linjeskift, styretegn og tegn som kan bli til formatering.
func rensTekst(s string, maks int) string {
	s = strings.Map(func(r rune) rune {
		if r == '<' || r == '>' || r == '&' || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > maks {
		s = string(r[:maks])
	}
	return strings.TrimSpace(s)
}

// svarType sier hva slags svar som kom. En nettside i stedet for data betyr som regel en sperreside på veien.
func svarType(res *http.Response) string {
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		return "fikk en nettside i stedet for svar"
	}
	return "uventet svar"
}

// slettHosOss ber serveren slette alt som er lagret fra denne enheten.
func (a *App) slettHosOss(ctx context.Context) error {
	if err := a.aapneNokkelen(); err != nil {
		return errors.New("nøkkellageret på maskinen svarer ikke")
	}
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
		return errors.New("serveren bekreftet ikke slettingen (" + res.Status + ", " + svarType(res) + ")")
	}
	return nil
}

const (
	forsteSending = time.Minute
)

// planlagtSekunder er sekundene i timen som gikk med til at antennen fikk ny programvare.
func planlagtSekunder(brudd []Brudd, t int64) (sek int) {
	for _, b := range brudd {
		if fra, til := max(b.S, t), min(b.S+int64(b.D), t+3600); b.Plan && til > fra {
			sek += int(til - fra)
		}
	}
	return
}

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
