package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Fartstesten bruker Cloudflares åpne målepunkter (samme som speed.cloudflare.com). Ikke vår server.
const (
	cfNed = "https://speed.cloudflare.com/__down?bytes="
	cfOpp = "https://speed.cloudflare.com/__up"
	// Samme oppskrift som fartstesten på nettsiden (0.9.5), så tallene kan sammenlignes: antall strømmer øker med to
	// om gangen så lenge farten stiger, og oppstarten teller ikke med.
	nedStart   = 6
	nedMaks    = 16
	oppStart   = 4
	oppMaks    = 10
	nedVarm    = 2 * time.Second // oppstarten som ikke teller
	oppVarm    = 1500 * time.Millisecond
	nedOkTil   = 4500 * time.Millisecond // nye strømmer legges bare til så lenge
	oppOkTil   = 3500 * time.Millisecond
	nedTak     = 600_000_000 // så mye er nok: da stopper testen etter nedOkTil
	oppTak     = 150_000_000
	nedTid     = 10 * time.Second
	oppTid     = 8 * time.Second
	nedBiter   = 50_000_000 // per forespørsel; en ny startes når en blir ferdig, innenfor tiden. Testserveren nekter 100 MB og mer fra programmer (0.9.6)
	oppBiter   = 10_000_000
	minAvstand = time.Hour       // planlagte tester: aldri oftere enn én gang i timen
	fartMinst  = 3 * time.Second // så lenge må det være målt etter oppvarmingen når testserveren stopper testen

	pingUnderLast = 250 * time.Millisecond

	// Fra 0.9.11: er farten jevn, blir svaret ikke bedre av å fortsette. Fiber er som regel ferdig etter halve tiden og
	// bruker da langt mindre data. Farten på Starlink svinger mer, og da måles det hele tiden ut som før.
	jevnHver   = 500 * time.Millisecond
	jevnAntall = 5    // så mange halve sekunder på rad (2,5 s) må være like
	jevnSlark  = 0.10 // største forskjell mellom dem, som andel av snittet
)

// jevnFart sier om de siste målingene er så like at testen kan stoppe.
func jevnFart(v []float64) bool {
	if len(v) < jevnAntall {
		return false
	}
	v = v[len(v)-jevnAntall:]
	lav, hoy, sum := v[0], v[0], 0.0
	for _, x := range v {
		lav, hoy, sum = min(lav, x), max(hoy, x), sum+x
	}
	return lav > 0 && (hoy-lav) <= jevnSlark*sum/jevnAntall
}

// stengt husker når Cloudflare tar imot tester igjen. De sier selv hvor lenge vi skal
// vente (Retry-After). Hva grensen bygger på, er ikke dokumentert.
type stengt struct{ til atomic.Int64 }

var fartStengt stengt

func (s *stengt) sett(retryAfter string, na time.Time) {
	if sek, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && sek > 0 {
		s.til.Store(na.Unix() + int64(min(sek, 2*3600)))
	}
}

// igjen er hvor lenge det er til det åpner. 0 når det ikke er stengt.
func (s *stengt) igjen(na time.Time) time.Duration {
	return time.Duration(max(0, s.til.Load()-na.Unix())) * time.Second
}

// sisteColo er datasenteret Cloudflare svarte fra (siste tre bokstaver i Cf-Ray-hodet).
var sisteColo atomic.Value

var fartKlient = &http.Client{Timeout: 30 * time.Second}

// fartBrudd teller strømmene som falt ut i testen som går. Hver retning får erstattet opptil fartBruddMaks.
var fartBrudd atomic.Int64

const fartBruddMaks = 4

func (a *App) fartLokke(ctx context.Context) {
	nyttForsok := false     // en planlagt test som feilet, prøves én gang til etter et kvarter
	var ventTil time.Time   // en planlagt test venter på ledig linje, høyst til dette tidspunktet
	var ventetFra time.Time // og da begynte ventingen
	hoppet := false         // forrige planlagte test ble hoppet over fordi linja var i bruk
	var tattIgjen time.Time // når en planlagt test sist ble prøvd: en daglig test som gikk tapt om natta, tas igjen høyst én gang i døgnet
	var tidligst time.Time  // ikke se på nytt før dette (noe sto i veien)
	var behandlet time.Time // når en planlagt test sist ble forsøkt eller hoppet over, så samme tidsrom ikke prøves i ring
	var kontroll time.Time  // farten var langt under det vanlige: test én gang til da
	oppeSiden.CompareAndSwap(0, time.Now().Unix())
	ferdigVentet := func() {
		ventTil = time.Time{}
		a.settFartVenter("")
	}
	for {
		vent := a.nesteFart(behandlet)
		if kanTaIgjen(tattIgjen, time.Now()) && a.dagligForsinket(time.Now()) {
			vent = min(vent, 10*time.Minute)
		}
		if !ventTil.IsZero() {
			vent = min(vent, fartVentHver)
		}
		if !kontroll.IsZero() {
			vent = min(vent, time.Until(kontroll))
		}
		igjen := nyttForsok
		if igjen {
			vent = min(vent, 15*time.Minute)
		}
		vent = max(vent, 0, time.Until(tidligst), fartRoIgjen(time.Now()))
		vent = max(vent, fartStengt.igjen(time.Now())) // Cloudflare har bedt oss vente: spør ikke før tiden
		nyttForsok = false
		planlagt := false
		maal := time.Now().Round(0).Add(vent) // et klokkeslett, for ventingen står stille mens Mac og Linux sover
	steg:
		select {
		case <-ctx.Done():
			return
		case <-a.fartNa:
		case <-a.fartEndret:
			ferdigVentet()
			continue // regn ut ventetiden på nytt med det nye valget
		case <-time.After(fartSteg(time.Now(), maal)):
			if rest := maal.Sub(time.Now().Round(0)); rest > vent { // klokka er stilt tilbake: regn ut på nytt
				nyttForsok = igjen
				continue
			} else if rest > 0 {
				goto steg
			} else if rest < -time.Minute { // maskinen har sovet forbi tidspunktet: gi den ro først
				oppeSiden.Store(time.Now().Unix())
			}
			if fartRoIgjen(time.Now()) > 0 {
				nyttForsok = igjen
				continue
			}
			tidligst = time.Now().Add(fartVentHver) // gjelder bare når testen ikke blir tatt nå
			if maalPause.Load() {
				ferdigVentet()
				continue // alle målinger er satt på pause
			}
			planlagt, tattIgjen = true, time.Now().Round(0)
			a.mu.Lock()
			av, tak := a.cfg.FartHver == 0, a.cfg.FartTak
			a.mu.Unlock()
			if av {
				ferdigVentet()
				continue
			}
			if mnd := maanedStart(time.Now()); overTak(tak, a.lager.alleFart(mnd), fartFeilet.mbI(mnd)) {
				log.Println("Fartstest hoppet over: datataket for måneden er nådd")
				behandlet, kontroll = time.Now(), time.Time{}
				ferdigVentet()
				continue
			}
			grunn, trafikk := a.fartGrunn(time.Now().Unix()) // trafikk: kan bare stoppe én test på rad
			if grunn != "" && !(trafikk && hoppet) {         // aldri to på rad: ellers ville et kamera som alltid sender, stoppet alle testene
				if ventTil.IsZero() {
					ventetFra = time.Now()
					ventTil = time.Now().Add(fartVentMaksPC)
					if trafikk {
						ventTil = time.Now().Add(fartVentMaks)
					}
				}
				if time.Now().Before(ventTil) {
					a.settFartVenter(grunn)
					continue
				}
				log.Println("Fartstest hoppet over:", grunn)
				behandlet, kontroll = ventetFra, time.Time{} // ikke nå: da ville en natt-test som ble oppgitt på dagen, tatt med seg dagens
				hoppet = hoppet || trafikk
				ferdigVentet()
				continue
			}
			hoppet = false
		}
		ferdigVentet()
		erKontroll := planlagt && !kontroll.IsZero() && !time.Now().Before(kontroll)
		if planlagt && !erKontroll {
			if s := a.lager.sisteFart(); s != nil && time.Since(time.Unix(s.T, 0)).Abs() < minAvstand { // en test fra «framtida» (klokka gikk feil) stopper ikke de neste
				continue
			}
		}
		if planlagt && !tung.prov("fart") { // en annen tung jobb går: prøv igjen om litt
			nyttForsok = igjen
			tidligst = time.Now().Add(time.Minute)
			continue
		} else if !planlagt && !tung.vent(ctx, "fart") {
			return
		}
		kontroll = time.Time{}
		a.mu.Lock()
		a.status.FartKjorer = true
		a.mu.Unlock()
		a.maal.fart.Store(true)
		a.maal.fartSett.Store(true)
		fartLive.start()
		f, err := maalFart(ctx, a.maal)
		a.maal.fart.Store(false)
		tung.slipp()
		tidligst = time.Time{}
		a.mu.Lock()
		a.status.FartKjorer = false
		a.mu.Unlock()
		select { // et klikk mens testen gikk, skal ikke starte en til
		case <-a.fartNa:
		default:
		}
		if err != nil {
			fartFeilet.legg(maanedStart(time.Now()), f.MB)
			fartLive.ferdig(err)
			log.Println("Fartstest feilet:", err)
			nyttForsok = planlagt && !igjen && !erKontroll
			if nyttForsok {
				tidligst = time.Now().Add(15 * time.Minute)
			} else if planlagt {
				behandlet = time.Now()
			}
			continue
		}
		f.AL = a.ikkeStarlinkNaa() // en test gjennom VPN sier ikke hva Starlink-linja klarer
		a.merkFart(&f)
		if planlagt && !erKontroll && fartUvanlig(f, a.lager.alleFart(f.T-30*86400)) {
			f.UB = true // kan være noen i huset som brukte linja, eller en treg testserver: sjekk før tallet blir stående
			kontroll = time.Now().Add(15 * time.Minute)
		}
		f.KS = fartKabelMistenkt(f) // etter at vi vet om testen gikk over Starlink
		if planlagt && !erKontroll && (f.KS || f.SB > fartBruddMaks) && kontroll.IsZero() {
			kontroll = time.Now().Add(15 * time.Minute) // kan være tilfeldig: se om det gjentar seg
		}
		rekord := rekordVarsel(f, a.lager.alleFart(0))
		a.lager.leggTilFart(f)
		if rekord != nil {
			a.meld(*rekord)
		}
		fartLive.ferdig(nil) // etter lagringen, så «Lagret» er sant når det vises
		a.bestillSending()   // resultatet sendes med en gang
		log.Printf("Fartstest: %.0f ned, %.0f opp, %.0f ms", f.Ned, f.Opp, f.Ping)
	}
}

// fartStegMaks er det lengste det ventes om gangen. Har maskinen sovet forbi tidspunktet, går testen høyst så lenge etter.
const fartStegMaks = 10 * time.Minute

// fartSteg gir hvor lenge det skal ventes før klokka sees på igjen. 0 = tidspunktet er nådd.
func fartSteg(na, maal time.Time) time.Duration {
	return max(0, min(maal.Round(0).Sub(na.Round(0)), fartStegMaks))
}

// kanTaIgjen: sov maskinen forbi natta flere døgn på rad, skal testen tas igjen hver dag, ikke bare den første.
func kanTaIgjen(sist, na time.Time) bool {
	return sist.IsZero() || na.Before(sist) || na.Round(0).Sub(sist) > 20*time.Hour
}

// dagligForsinket er sann når den daglige testen ikke har gått på over et døgn. Den går om natta, og en PC som er av da,
// ville ellers aldri fått en test.
func (a *App) dagligForsinket(na time.Time) bool {
	a.mu.Lock()
	daglig := a.cfg.FartHver == 24
	a.mu.Unlock()
	s := a.lager.sisteFart()
	return daglig && s != nil && na.Sub(time.Unix(s.T, 0)) > 30*time.Hour
}

// nesteFart regner ut når neste planlagte test skal gå. Minuttet er fast for hver enhet (spredt ut fra ID),
// så ikke alle tester samtidig. Daglig test går mellom kl. 02 og 05.
func (a *App) nesteFart(behandlet time.Time) time.Duration {
	a.mu.Lock()
	hver := a.cfg.FartHver
	id := a.cfg.ID
	a.mu.Unlock()
	if hver == 0 {
		return time.Hour
	}
	h := sha256.Sum256([]byte("fart|" + id))
	spredning := time.Duration(binary.BigEndian.Uint32(h[:4])%3600) * time.Second
	naa := time.Now()
	if hver == fartTre {
		siste := behandlet
		if s := a.lager.sisteFart(); s != nil && s.T > siste.Unix() {
			siste = time.Unix(s.T, 0)
		}
		return time.Until(nesteVindu(naa, siste, time.Unix(oppeSiden.Load(), 0), id))
	}
	if hver == 24 {
		natt := time.Date(naa.Year(), naa.Month(), naa.Day(), 2, 0, 0, 0, naa.Location()).Add(spredning * 3)
		for !natt.After(naa) {
			natt = natt.AddDate(0, 0, 1)
		}
		return time.Until(natt)
	}
	start := naa.Truncate(time.Hour).Add(spredning)
	for !start.After(naa) || start.Hour()%hver != 0 {
		start = start.Add(time.Hour)
	}
	return time.Until(start)
}

func maalFart(ctx context.Context, m *Maaler) (Fart, error) {
	var f Fart
	f.T = time.Now().Unix()
	f.Ping = hvilePing(m.lager.minutter(f.T-5*60), m.naa().A)
	foer, ute := koblingNaa(), int64(0)
	fartBrudd.Store(0)
	ned, nb, pn, err := overfor(ctx, true)
	ute += fartBrudd.Swap(0)
	f.MB = float32(float64(nb) / 1e6) // også når testen feiler: det er brukt
	if err != nil {
		return f, err
	}
	fartLive.nedFerdig(ned)
	opp, ob, po, err := overfor(ctx, false)
	f.MB = float32(float64(nb+ob) / 1e6)
	if err != nil {
		return f, err
	}
	f.Ned, f.Opp = float32(ned), float32(opp)
	f.PNed, f.POpp = pn, po
	merkKobling(&f, foer, koblingNaa(), int(ute+fartBrudd.Load()))
	if c, ok := sisteColo.Load().(string); ok {
		f.Colo = c
	}
	return f, nil
}

// hvilePing er vanlig ping rett før testen: midten av de siste minuttene. Én enkelt ping kan slå feil ut.
func hvilePing(mm []Minutt, siste float32) float32 {
	var v []float64
	for _, x := range mm {
		if x.A > 0 && !x.F {
			v = append(v, float64(x.A))
		}
	}
	if len(v) == 0 {
		return siste
	}
	return float32(math.Round(median(v)*10) / 10)
}

// avvist betyr at testserveren sa nei (f.eks. for mange tester). Da er tallene verdiløse.
type avvist int

func (k avvist) Error() string { return "testserveren svarte med feil " + strconv.Itoa(int(k)) }

// nokMaalt sier om tallene kan brukes etter en feil. Raske linjer kan få nei fra testserveren midt i testen, fordi
// den teller mengden. Da er det som alt er målt, riktig så lenge det varte en stund.
func nokMaalt(e error, sek float64) bool {
	if _, nei := e.(avvist); nei {
		return sek >= fartMinst.Seconds()
	}
	return true
}

// overfor kjører flere strømmer samtidig i fast tid og regner ut Mbit/s fra det som kom fram
// etter oppvarmingen (oppstarten teller ikke med). Antall strømmer øker underveis så lenge farten stiger.
// Den returnerer også typisk ping mens overføringen pågikk.
func overfor(ctx context.Context, ned bool) (mbit float64, totalt int64, lastPing float32, err error) {
	varighet, start, maks, varm, okTil, tak := oppTid, oppStart, oppMaks, oppVarm, oppOkTil, int64(oppTak)
	if ned {
		varighet, start, maks, varm, okTil, tak = nedTid, nedStart, nedMaks, nedVarm, nedOkTil, int64(nedTak)
	}
	c, stopp := context.WithTimeout(ctx, varighet)
	defer stopp()
	var biter, etterStart atomic.Int64
	t0 := time.Now()
	oppvarmet := t0.Add(varm)
	var feil atomic.Pointer[error]
	var wg sync.WaitGroup
	var pinger []float64
	ferdig := make(chan struct{})
	go fartLive.folg(ned, &biter, t0, c.Done())
	// Egne, tette pinger mens linja er full. Målerens pinger hvert femte sekund ga bare et par tall å gå på.
	go func() {
		defer close(ferdig)
		p, _ := nyPinger()
		t := time.NewTicker(pingUnderLast)
		defer t.Stop()
		for i := 0; ; i++ {
			select {
			case <-c.Done():
				return
			case <-t.C:
				if time.Now().Before(oppvarmet) {
					continue
				}
				if d, e := p.ping(net.IPv4(1, 1, 1, 1), uint16(40000+i), time.Second); e == nil {
					pinger = append(pinger, float64(d.Microseconds())/1000)
				}
			}
		}
	}()
	var aktive atomic.Int64
	ny := func() {
		wg.Add(1)
		aktive.Add(1)
		go func() {
			defer wg.Done()
			defer aktive.Add(-1)
			for c.Err() == nil {
				var e error
				if ned {
					e = hentNed(c, &biter, &etterStart, oppvarmet)
				} else {
					e = sendOpp(c, &biter, &etterStart, oppvarmet)
				}
				if e != nil && c.Err() == nil {
					if _, nei := e.(avvist); nei {
						feil.Store(&e)
						stopp() // ingen vits i å fortsette
						return
					}
					// En strøm som faller ut, erstattes (0.9.15). Før ble den borte, og testen viste for lavt uten å si fra.
					if fartBrudd.Add(1) > fartBruddMaks {
						feil.CompareAndSwap(nil, &e)
						return
					}
					select {
					case <-c.Done():
						return
					case <-time.After(200 * time.Millisecond):
					}
				}
			}
		}()
	}
	for i := 0; i < start; i++ {
		ny()
	}
	// Flere strømmer så lenge farten stiger (mer enn 8 % på et sekund), to om gangen. Løkka teller selv med i wg,
	// så nye strømmer aldri legges til etter at de andre er ferdige.
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(time.Second)
		defer t.Stop()
		antall, forrige, sist := start, 0.0, int64(0)
		for time.Since(t0) < okTil && antall < maks && aktive.Load() > 0 {
			select {
			case <-c.Done():
				return
			case <-t.C:
				b := biter.Load()
				naa := float64(b - sist)
				sist = b
				if naa > forrige*1.08 {
					for i := 0; i < 2 && antall < maks; i++ {
						ny()
						antall++
					}
				}
				forrige = naa
			}
		}
	}()
	// Nok er nok: på raske linjer stopper testen når taket er nådd, så den ikke bruker mer data enn den må.
	go func() {
		t := time.NewTicker(120 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-c.Done():
				return
			case <-t.C:
				if biter.Load() >= tak && time.Since(t0) >= okTil {
					stopp()
					return
				}
			}
		}
	}()
	// Jevn fart: stopp når de siste halve sekundene etter oppvarmingen er nesten like, og ingen flere strømmer skal til.
	go func() {
		select {
		case <-c.Done():
			return
		case <-time.After(varm):
		}
		t := time.NewTicker(jevnHver)
		defer t.Stop()
		var v []float64
		sist, sistT := biter.Load(), time.Now()
		for {
			select {
			case <-c.Done():
				return
			case <-t.C:
				b, na := biter.Load(), time.Now()
				v = append(v, float64(b-sist)/na.Sub(sistT).Seconds())
				sist, sistT = b, na
				if time.Since(t0) >= okTil && jevnFart(v) {
					stopp()
					return
				}
			}
		}
	}()
	wg.Wait()
	sek := time.Since(oppvarmet).Seconds() // før vi venter på den siste pingen, ellers blir farten for lav
	stopp()
	<-ferdig
	lastPing = float32(math.Round(median(pinger)*10) / 10)
	if e := feil.Load(); e != nil && !nokMaalt(*e, sek) {
		retning := "opplasting"
		if ned {
			retning = "nedlasting"
		}
		return 0, biter.Load(), 0, fmt.Errorf("%w etter %.1f s %s", *e, time.Since(t0).Seconds(), retning)
	}
	if etterStart.Load() == 0 || sek <= 0 {
		if e := feil.Load(); e != nil {
			return 0, biter.Load(), 0, *e
		}
		return 0, biter.Load(), 0, io.ErrUnexpectedEOF
	}
	return float64(etterStart.Load()) * 8 / sek / 1e6, biter.Load(), lastPing, nil
}

func hentNed(ctx context.Context, biter, etter *atomic.Int64, oppvarmet time.Time) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", cfNed+strconv.Itoa(nedBiter), nil)
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon)
	res, err := fartKlient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		if res.StatusCode == http.StatusTooManyRequests {
			fartStengt.sett(res.Header.Get("Retry-After"), time.Now())
		}
		return avvist(res.StatusCode)
	}
	if r := res.Header.Get("Cf-Ray"); len(r) > 4 && r[len(r)-4] == '-' {
		if k := r[len(r)-3:]; strings.ToUpper(k) == k && strings.Trim(k, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == "" {
			sisteColo.Store(k)
		}
	}
	buf := make([]byte, 64<<10)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			biter.Add(int64(n))
			if time.Now().After(oppvarmet) {
				etter.Add(int64(n))
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

// telleLeser teller bytene etter hvert som de sendes.
type telleLeser struct {
	igjen     int
	biter     *atomic.Int64
	etter     *atomic.Int64
	oppvarmet time.Time
	blokk     []byte
}

func (t *telleLeser) Read(p []byte) (int, error) {
	if t.igjen <= 0 {
		return 0, io.EOF
	}
	n := len(p)
	if n > t.igjen {
		n = t.igjen
	}
	if n > len(t.blokk) {
		n = len(t.blokk)
	}
	copy(p, t.blokk[:n])
	t.igjen -= n
	t.biter.Add(int64(n))
	if time.Now().After(t.oppvarmet) {
		t.etter.Add(int64(n))
	}
	return n, nil
}

func sendOpp(ctx context.Context, biter, etter *atomic.Int64, oppvarmet time.Time) error {
	body := &telleLeser{igjen: oppBiter, biter: biter, etter: etter, oppvarmet: oppvarmet, blokk: make([]byte, 32<<10)}
	req, _ := http.NewRequestWithContext(ctx, "POST", cfOpp, body)
	req.ContentLength = oppBiter
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon)
	res, err := fartKlient.Do(req)
	if err != nil {
		return err
	}
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		if res.StatusCode == http.StatusTooManyRequests {
			fartStengt.sett(res.Header.Get("Retry-After"), time.Now())
		}
		return avvist(res.StatusCode)
	}
	return nil
}
