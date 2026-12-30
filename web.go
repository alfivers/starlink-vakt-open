package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed web
var webFiler embed.FS

// Oversikten er en liten nettside på maskinen. Standard er at den bare kan åpnes fra maskinen selv
// (127.0.0.1). Med «vis på hjemmenettet» kan andre på nettet se den, men alt som endrer noe krever
// at forespørselen kommer fra maskinen selv og har kjøringens tilfeldige nøkkel.
func (a *App) startWeb(ctx context.Context) error {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFiler, "web")
	statisk := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "", http.StatusMethodNotAllowed)
			return
		}
		// Typen settes her og ikke av Windows: en feil filtype i registeret ville ellers fått nettleseren til å
		// nekte å kjøre skriptet (nosniff), og brukeren ville sett en tom side.
		switch strings.ToLower(path.Ext(r.URL.Path)) {
		case ".js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		case ".css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		case ".svg":
			w.Header().Set("Content-Type", "image/svg+xml")
		case ".txt":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		case ".jpg":
			w.Header().Set("Content-Type", "image/jpeg")
		case ".png":
			w.Header().Set("Content-Type", "image/png")
		case ".ico":
			w.Header().Set("Content-Type", "image/x-icon")
		case ".html", "":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		statisk.ServeHTTP(w, r)
	})
	mux.HandleFunc("/api/status", a.apiStatus)
	mux.HandleFunc("/api/levende", a.apiLevende(ctx))
	mux.HandleFunc("/api/norge", a.apiNorge(ctx))
	mux.HandleFunc("/api/enkel", a.apiEnkel)
	mux.HandleFunc("/api/vinduer", a.apiVinduer)
	mux.HandleFunc("/api/bruddmonster", a.apiBruddMonster) // når på døgnet bruddene kommer (0.9.5)
	mux.HandleFunc("/api/sikt", a.apiSikt)                 // hindret sikt mot været, time for time (0.9.5)
	mux.HandleFunc("/api/side", a.apiSide)                 // nyheter og personvern fra nettsiden, som ren tekst (0.9.7)
	mux.HandleFunc("/api/linje", a.apiLinje)
	mux.HandleFunc("/api/spol", a.apiSpol)
	mux.HandleFunc("/api/fortelling", a.apiFortelling)
	mux.HandleFunc("/api/maaned", a.apiMaaned)
	mux.HandleFunc("/api/landet", a.apiLandet)
	mux.HandleFunc("/api/himmel-dager", a.apiHimmelDager)
	mux.HandleFunc("/api/hook", a.endring(a.apiHook))
	mux.HandleFunc("/api/sno", a.apiSno)
	mux.HandleFunc("/api/innsikt", a.apiInnsikt)
	mux.HandleFunc("/api/forbruk", a.apiForbruk)
	mux.HandleFunc("/api/forbruk/grense", a.endring(a.apiForbrukGrense))
	mux.HandleFunc("/api/enheter", a.apiEnheter)
	mux.HandleFunc("/api/enheter/start", a.endring(a.apiEnheterStart))
	mux.HandleFunc("/api/ruter-klienter", a.endring(a.apiRuterKlienter))
	mux.HandleFunc("/api/upnp", a.endring(a.apiUpnp))
	mux.HandleFunc("/api/wifi-naa", bareMaskinen(a.apiWifiNaa))
	mux.HandleFunc("/api/kanaler", a.endring(a.apiKanaler))
	mux.HandleFunc("/api/spill", a.apiSpill)
	mux.HandleFunc("/api/spill/start", a.endring(a.apiSpillStart))
	mux.HandleFunc("/api/puls", a.apiPuls)
	mux.HandleFunc("/api/puls/start", a.endring(a.apiPulsStart))
	mux.HandleFunc("/api/jorda", a.apiJorda)
	mux.HandleFunc("/api/jorda/start", a.endring(a.apiJordaStart))
	mux.HandleFunc("/api/jorda/daglig", a.apiJordaDaglig)
	mux.HandleFunc("/api/jorda/daglig/sett", a.endring(a.apiJordaDagligSett))
	mux.HandleFunc("/api/kobletest", a.endring(a.apiKobletest))
	mux.HandleFunc("/api/serie", tungForAndre(a.apiSerie))
	mux.HandleFunc("/api/historikk", tungForAndre(a.apiHistorikk))
	mux.HandleFunc("/api/brudd-merknad", a.endring(a.apiMerknad))
	mux.HandleFunc("/api/merke", a.endring(a.apiMerke))
	mux.HandleFunc("/api/krasj", bareMaskinen(a.apiKrasj))
	mux.HandleFunc("/api/krasj/svar", a.endring(a.apiKrasjSvar))
	mux.HandleFunc("/api/eksport.csv", tungForAndre(a.apiEksport))
	mux.HandleFunc("/api/apne", a.endring(a.apiApne))
	mux.HandleFunc("/api/adresse", a.godtaTilgang(a.apiAdresse))
	mittVaer.last(a.dir)
	mux.HandleFunc("/api/min-adresse", a.endring(a.apiMinAdresse))
	mux.HandleFunc("/api/antenne", a.endring(a.apiAntenne))
	mux.HandleFunc("/api/saker", a.apiSaker)
	mux.HandleFunc("/api/saker/lukk", a.endring(a.apiSakLukk))
	mux.HandleFunc("/api/saker/slett", a.endring(a.apiSakSlett))
	mux.HandleFunc("/api/godta", a.godtaTilgang(a.apiGodta))
	mux.HandleFunc("/api/innstillinger", a.endring(a.apiInnstillinger))
	mux.HandleFunc("/api/diagnose", bareMaskinen(a.apiDiagnose))
	oppsett.fil = filepath.Join(a.dir, "oppsettkode.txt")
	mux.HandleFunc("/api/oppsettkode", a.apiOppsettKode)
	mux.HandleFunc("/api/sendt", a.apiSendt)
	mux.HandleFunc("/api/stille", a.endring(func(w http.ResponseWriter, r *http.Request, b []byte) { // «ikke forstyrr»: 0 = av, -1 = ut dagen
		var in struct {
			Min int `json:"min"`
		}
		if json.Unmarshal(b, &in) != nil || in.Min < -1 || in.Min > 24*60 {
			svarJSON(w, map[string]any{"ok": false})
			return
		}
		varslene.stille(in.Min)
		svarJSON(w, map[string]any{"ok": true, "stille_til": varslene.stilleNaa()})
	}))
	mux.HandleFunc("/api/varsel-prov", a.endring(func(w http.ResponseWriter, r *http.Request, _ []byte) { // vises bare her, og teller ikke i loggen
		ok := varslene.prov()
		svarJSON(w, map[string]any{"ok": ok, "why": "Prøv igjen om litt. Et annet varsel står for tur."})
	}))
	mux.HandleFunc("/api/himmel", func(w http.ResponseWriter, r *http.Request) { // hindringskartet fra antennen, bare til oversikten
		if h := a.lokal.himmelKart(); h != nil {
			svarJSON(w, map[string]any{"r": h.R, "c": h.C, "d": intListe(h.D), "nord": h.Nord})
			return
		}
		svarJSON(w, map[string]any{"r": 0})
	})
	mux.HandleFunc("/api/hendelser", func(w http.ResponseWriter, r *http.Request) { // loggen har adresser hjemmenettet, så den vises bare på maskinen selv
		if !fraMaskinen(r) {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		if r.URL.Query().Get("csv") != "" {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="starlink-vakt-logg.csv"`)
			fmt.Fprintln(w, csvBOM+"tid;gruppe;hendelse;forklaring;tall")
			ren := csvTekst
			for _, h := range hendelser.alle() {
				var tall []string
				for _, x := range h.Tall {
					tall = append(tall, x[0]+": "+x[1])
				}
				fmt.Fprintf(w, "%s;%s;%s;%s;%s\n", time.Unix(h.T, 0).Format("2006-01-02 15:04:05"), h.Gruppe, ren(h.Tittel), ren(h.Tekst), ren(strings.Join(tall, " | ")))
			}
			return
		}
		svarJSON(w, map[string]any{"liste": hendelser.alle()})
	})
	mux.HandleFunc("/api/hendelser/tom", a.endring(func(w http.ResponseWriter, r *http.Request, _ []byte) {
		hendelser.toem()
		a.mu.Lock()
		a.cfg.LoggTomt = time.Now().Unix()
		a.mu.Unlock()
		a.lagre()
		svarJSON(w, map[string]any{"ok": true})
	}))
	mux.HandleFunc("/api/dns-sjekk", a.endring(func(w http.ResponseWriter, r *http.Request, _ []byte) {
		ok := dnsSjekkNaa(r.Context())
		svarJSON(w, map[string]any{"ok": ok})
	}))
	mux.HandleFunc("/api/pause", a.endring(func(w http.ResponseWriter, r *http.Request, b []byte) {
		var in struct {
			Pause bool `json:"pause"`
		}
		json.Unmarshal(b, &in)
		maalPause.Store(in.Pause)
		log.Println("Målingene satt på pause:", in.Pause)
		svarJSON(w, map[string]any{"ok": true, "pause": in.Pause})
	}))
	mux.HandleFunc("/api/skjul", a.endring(func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		a.mu.Lock()
		mini := !a.cfg.MiniAv
		a.mu.Unlock()
		svarJSON(w, map[string]any{"ok": mini && skjulMedMini() || skjulVindu()}) // også «Legg ved klokka» gir minivinduet
	}))
	mux.HandleFunc("/api/mini-data", a.apiMiniData)
	mux.HandleFunc("/api/mini", a.endring(func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		svarJSON(w, map[string]any{"ok": aapneMini()})
	}))
	mux.HandleFunc("/api/vis", a.endring(func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		svarJSON(w, map[string]any{"ok": visVindu()})
	}))
	mux.HandleFunc("/api/fart-naa", a.endring(a.startFart))
	mux.HandleFunc("/api/fart-live", a.apiFartLive)
	mux.HandleFunc("/api/oppdater", a.endring(func(w http.ResponseWriter, r *http.Request, _ []byte) {
		select {
		case a.oppdNa <- true:
		default:
		}
		svarJSON(w, map[string]any{"ok": true})
	}))
	// Installerer en ny versjon. Krever brukerens trykk på «Installer» for nøyaktig det versjonsnummeret som vises.
	mux.HandleFunc("/api/installer", a.endring(func(w http.ResponseWriter, r *http.Request, b []byte) {
		var in struct {
			Nr int `json:"nr"`
		}
		json.Unmarshal(b, &in)
		a.mu.Lock()
		venter := a.status.NyNr
		a.mu.Unlock()
		if in.Nr <= 0 || in.Nr != venter {
			svarJSON(w, map[string]any{"ok": false, "why": "Ingen ny versjon venter på godkjenning."})
			return
		}
		select {
		case a.installerNa <- in.Nr:
		default:
		}
		svarJSON(w, map[string]any{"ok": true})
	}))
	mux.HandleFunc("/api/avslutt", a.endring(func(w http.ResponseWriter, r *http.Request, _ []byte) {
		svarJSON(w, map[string]any{"ok": true})
		go func() { time.Sleep(300 * time.Millisecond); stoppTjeneste(); a.avslutt() }()
	}))
	mux.HandleFunc("/api/slett", a.endring(a.apiSlett))
	mux.HandleFunc("/api/tilbakemelding", a.endring(a.apiTilbakemelding))
	mux.HandleFunc("/api/undersok", a.endring(a.apiUndersok))
	mux.HandleFunc("/api/undersok-send", a.endring(a.apiUndersokSend))
	mux.HandleFunc("/api/autostart", a.endring(a.apiAutostart))
	mux.HandleFunc("/api/skrivebord", a.endring(a.apiSkrivebord))

	a.mu.Lock()
	lan := a.cfg.LAN
	a.mu.Unlock()
	vert := "127.0.0.1"
	if lan || a.oppsettAktiv() {
		vert = "0.0.0.0"
	}
	var ln net.Listener
	var err error
	for i := 0; i < 30; i++ { // etter en oppdatering kan den gamle versjonen holde porten et øyeblikk
		ln, err = net.Listen("tcp4", fmt.Sprintf("%s:%d", vert, a.port))
		if err == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: a.vakt(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Println("Oversikten:", err)
		}
	}()
	go func() {
		<-ctx.Done()
		c, s := context.WithTimeout(context.Background(), 2*time.Second)
		defer s()
		srv.Shutdown(c)
	}()
	return nil
}

func fraMaskinen(r *http.Request) bool {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	return err == nil && net.ParseIP(h).IsLoopback()
}

// serBruk: forbruket vises på maskinen selv, og på andre enheter hjemme når oversikten vises på hjemmenettet og eieren ikke har skjult det.
func (a *App) serBruk(r *http.Request) bool {
	if fraMaskinen(r) {
		return true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.LAN && !a.cfg.LANSkjulBruk
}

// bareMaskinen stenger et endepunkt for andre på hjemmenettet, også når oversikten vises der.
func bareMaskinen(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !fraMaskinen(r) {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		f(w, r)
	}
}

// tungeKall begrenser de tunge lesekallene (flere uker med minutter per kall) fra andre på hjemmenettet til to om
// gangen, så ingen enhet der kan holde en liten maskin opptatt og forstyrre målingene. Maskinen selv er ikke begrenset.
var tungeKall = make(chan struct{}, 2)

func tungForAndre(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !fraMaskinen(r) {
			select {
			case tungeKall <- struct{}{}:
				defer func() { <-tungeKall }()
			default:
				w.Header().Set("Retry-After", "5")
				http.Error(w, "Opptatt. Prøv igjen om litt.", http.StatusTooManyRequests)
				return
			}
		}
		h(w, r)
	}
}

// forAndre er det andre på hjemmenettet får se: tallene, uten adressene i nettet. bruk: forbruket er også med.
func (l LokalStatus) forAndre(bruk bool) LokalStatus {
	l.Ruter = ""
	l.Vei = append([]Ledd(nil), l.Vei...)
	for i := range l.Vei {
		l.Vei[i].Adr = ""
	}
	if l.Wifi != nil {
		w := *l.Wifi
		w.Punkt = ""
		l.Wifi = &w
	}
	if l.Dish != nil && !bruk { // trafikken akkurat nå er det samme som forbruket, og følger samme valg (serBruk)
		d := *l.Dish
		d.Ned, d.Opp = 0, 0
		l.Dish = &d
	}
	return l
}

// utenMerknad tar bort det brukeren selv har skrevet om bruddene.
func utenMerknad(bb []Brudd) []Brudd {
	ut := append([]Brudd(nil), bb...)
	for i := range ut {
		ut[i].Egen, ut[i].Merk = "", ""
	}
	return ut
}

func fraHjemmenett(r *http.Request) bool {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

// sammeDelnett: avsenderen står i samme delnett som adressen forbindelsen kom inn på. En privat adresse alene er
// ikke nok: da ville alle på et jobbnett, et hotell eller bak en VPN sluppet inn når maskinen tas med dit.
func sammeDelnett(r *http.Request) bool {
	if !fraHjemmenett(r) {
		return false
	}
	la, _ := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if la == nil { // bare i tester: en ekte forbindelse har alltid en lokal adresse
		return true
	}
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(h)
	aa, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range aa {
		if n, ok := a.(*net.IPNet); ok && n.IP.Equal(la.IP) {
			return n.Contains(ip)
		}
	}
	return false
}

// andreKall holder antallet samtidige oppslag fra andre maskiner nede, så målingene ikke forstyrres.
var andreKall = make(chan struct{}, 8)

// vakt sjekker alle forespørsler: riktig vertsnavn (stopper «DNS rebinding»), og sikkerhetshoder.
func (a *App) vakt(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		a.mu.Lock()
		lan := a.cfg.LAN
		a.mu.Unlock()
		bareOppsett := !lan && a.oppsettAktiv() // mens koden gjelder, slipper hjemmenettet inn til oppsettet, og ikke mer
		lan = lan || bareOppsett
		if bareOppsett && !fraMaskinen(r) && strings.HasPrefix(r.URL.Path, "/api/") {
			switch r.URL.Path {
			case "/api/status", "/api/oppsettkode", "/api/godta", "/api/adresse":
			default:
				http.Error(w, "", http.StatusForbidden)
				return
			}
		}
		lokal := host == "127.0.0.1" || host == "localhost"
		// Fra hjemmenettet godtas bare en IP-adresse eller maskinens eget navn (stopper DNS-rebinding fra fremmede nettsider).
		lanVert := net.ParseIP(host) != nil
		if mn, err := os.Hostname(); err == nil && mn != "" {
			mn, _, _ = strings.Cut(mn, ".")                                                              // noen maskiner oppgir hele navnet
			for _, hale := range []string{"", ".local", ".lan", ".home", ".home.arpa", ".localdomain"} { // navnene vanlige rutere gir
				lanVert = lanVert || mn != "" && strings.EqualFold(strings.TrimSuffix(host, "."), mn+hale)
			}
		}
		if !lokal && !(lan && !fraMaskinen(r) && lanVert) {
			if !fraMaskinen(r) {
				http.Error(w, "Feil adresse. Bruk IP-adressen til maskinen der programmet kjører, for eksempel http://192.168.1.50:"+strconv.Itoa(a.port)+"/", http.StatusForbidden)
				return
			}
			http.Error(w, "Feil adresse. Bruk http://127.0.0.1:"+strconv.Itoa(a.port)+"/", http.StatusForbidden)
			return
		}
		if !fraMaskinen(r) && !lan {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		// Visning på hjemmenettet gjelder bare hjemmenettet: avsenderen må ha en privat adresse. Står maskinen på et
		// nett med offentlige adresser, slipper ingen utenfra inn.
		if !fraMaskinen(r) && !sammeDelnett(r) {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		// En fremmed nettside skal ikke kunne sette i gang oppslag her, selv om den ikke får lest svaret.
		if s := r.Header.Get("Sec-Fetch-Site"); strings.HasPrefix(r.URL.Path, "/api/") && s != "" && s != "same-origin" && s != "none" {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		if !fraMaskinen(r) {
			select {
			case andreKall <- struct{}{}:
				defer func() { <-andreKall }()
			default:
				w.Header().Set("Retry-After", "2")
				http.Error(w, "", http.StatusTooManyRequests)
				return
			}
		}
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-src https://starlink.iversenonline.no; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		hd.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// endring: bare POST, bare fra maskinen selv, med kjøringens nøkkel og riktig Origin.
func (a *App) endring(f func(http.ResponseWriter, *http.Request, []byte)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !fraMaskinen(r) {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		// Forespørselen må komme fra vår egen side. Adressen i Host er alt sjekket (se vakt), så en SSH-tunnel
		// med en annen port enn programmets egen slipper også gjennom (0.9.2).
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host && o != "http://127.0.0.1:"+strconv.Itoa(a.port) && o != "http://localhost:"+strconv.Itoa(a.port) {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Vakt")), []byte(a.token)) != 1 {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 16<<10)) // en lang tilbakemelding med æøå tar mer enn fire kB
		if err != nil {
			http.Error(w, "", http.StatusBadRequest)
			return
		}
		f(w, r, b)
	}
}

// godtaTilgang: fra maskinen selv som vanlig, eller fra hjemmenettet med nøkkelen oppsettkoden ga.
func (a *App) godtaTilgang(f func(http.ResponseWriter, *http.Request, []byte)) http.HandlerFunc {
	vanlig := a.endring(f)
	return func(w http.ResponseWriter, r *http.Request) {
		if fraMaskinen(r) {
			vanlig(w, r)
			return
		}
		if r.Method != http.MethodPost || !fraHjemmenett(r) || !egenOrigin(r) || a.godtatt() || !oppsett.gyldig(r.Header.Get("X-Vakt")) {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 4096))
		if err != nil {
			http.Error(w, "", http.StatusBadRequest)
			return
		}
		f(w, r, b)
		if a.godtatt() {
			// Satt opp fra en annen maskin: da skal oversikten også kunne ses derfra (bare lesing).
			a.mu.Lock()
			a.cfg.LAN = true
			a.mu.Unlock()
			a.lagre()
			oppsett.ferdig()
		}
	}
}

func (a *App) hentPrisNytt() *PrisNytt {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.prisNytt
}

func svarJSON(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil { // skal ikke skje, men et tomt svar ville gitt en død side uten forklaring
		log.Println("Svar kunne ikke lages:", err)
		http.Error(w, "intern feil", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write(b)
}

func (a *App) apiStatus(w http.ResponseWriter, r *http.Request) {
	naa := a.maal.naa()
	t := time.Now().Unix()
	sn := a.lager.snittene(t)
	a.mu.Lock()
	cfg := a.cfg
	st := a.status
	sam := a.sammen
	pkt := a.punkt
	a.mu.Unlock()
	var sted []float64
	if cfg.Lat != 0 {
		sted = []float64{cfg.Lat, cfg.Lon}
		if fraMaskinen(r) {
			pkt = &Punkt{Lat: cfg.Lat, Lon: cfg.Lon} // kartet i oversikten følger stedet brukeren selv har valgt
		} // andre på hjemmenettet får kommunens midtpunkt, ikke stedet som er valgt
	}
	ut := map[string]any{
		"versjon": versjon, "os": osNavn(), "butikk": iButikk(), "godtatt": cfg.Godtatt != "" && cfg.VilkarNr >= vilkarNr,
		"postnr": cfg.Postnr, "nett": cfg.Nett, "plan": cfg.Plan, "kit": cfg.Kit, "fart_hver": cfg.FartHver, "auto_oppdater": cfg.AutoOppdater, "deler": !cfg.IkkeDel, "del_mer": cfg.DelMer, "del_fw": cfg.DelFW, "del_hjem": cfg.DelHjem, "hjem_spurt": cfg.HjemSpurt, "krasj_send": cfg.KrasjSend, "nett_spurt": cfg.NettSpurt == nettSpurt, "pause": maalPause.Load(),
		"lan": cfg.LAN, "lan_bruk": !cfg.LANSkjulBruk, "ser_bruk": a.serBruk(r), "status": st, "naa": naa, "lokal_paa": !cfg.LokalAv,
		"oppetid":    sn.oppetid,
		"siste_fart": a.lager.sisteFart(), "fart7": sn.fart7, "fart_linja": fartForLinja(sn.fart7, sn.fartAL, a.ikkeStarlinkNaa()), "egen7": sn.egen7, "sammen": sam, "kan_endre": fraMaskinen(r),
		"skrivefeil": skrivefeilNaa(), "autostart": harAutostart(), "pris_nytt": a.hentPrisNytt(), "trenger_kode": !fraMaskinen(r) && a.oppsettAktiv(), "id": cfg.ID, "punkt": pkt, "ko_timer": a.iKo(t),
		"ruter": cfg.Ruter, "tilkobling": cfg.Tilkobling, "fart_tak": cfg.FartTak, "ant_hver": cfg.AntHver, "wifi_hver": cfg.WifiHver, "eget": egetForbruk(), "brukt_mb": bruktMB(a.lager.alleFart(maanedStart(time.Now()))) + fartFeilet.mbI(maanedStart(time.Now())), "kobletest": a.kobleStatus(), "lokal": a.lokalMedSml(), "sted": sted, "ping_hver": cfg.PingHver,
		"dns": dnsSist.status(), "varsler": varslene.status(), "strom": a.stromStatus(cfg), "strom_sone": cfg.StromSone, "strom_nett": cfg.StromNett,
		"varsel": map[string]bool{"paa": !cfg.VarselAv, "kval": !cfg.VarselKvalAv, "ant": !cfg.VarselAntAv, "morgen": !cfg.VarselMorgenAv, "vaer": !cfg.VarselVaerAv, "natt": cfg.VarselNatt},
	}
	ut["ping_snitt"], ut["veier"], ut["reserve"] = sn.ping, sn.veier, reserveStatus()
	ut["behold"], ut["fart_smart"] = a.lager.beholdNaa(), !cfg.FartSmartAv
	ut["batteri"] = map[string]bool{"paa": !cfg.BatteriAv, "sparer": batteriSpar.Load()}
	ut["strom_spar"], ut["maalt7"] = stromSpar.Load(), sn.dekning
	ut["skrivebord"] = map[string]bool{"kan": kanSkrivebord && fraMaskinen(r), "paa": harSnarvei()}
	ut["klokke"] = map[string]bool{"kan": kanSkjules, "paa": cfg.MinimerKlokke}
	ut["mini"] = map[string]bool{"kan": kanSkjules, "paa": !cfg.MiniAv}
	ut["to_oppe"], ut["sl_nede"], ut["forste"], ut["datagrense"] = a.toOppeNaa(t), a.slNedeSiden(), a.lager.forsteTiden(t), datagrense()
	ut["dom"] = a.dom(t)
	ut["uker"] = a.ukene(t)
	if fraMaskinen(r) {
		ut["sha256"] = egenSum()
		ut["signatur"] = egenSignatur()
		ut["nokkel_laast"], ut["krasj"] = cfg.NokkelK != "", lesKrasj(a.dir) != ""
		ut["min_ip"], ut["leverandor"] = lesMinIP(), leverandor()
		ut["hook"] = a.hookStatus()
		ut["mitt"] = mittVaer.status(time.Now()) // adressen og været der
		ut["antenne"] = antenner.status()
	} else if v := mittVaer.tall(time.Now()); v != nil {
		ut["mitt"] = v // andre på hjemmenettet får værtallene, aldri adressen eller posisjonen (0.9.3b)
	}
	if tt, tx := a.hjemmeVurdering(t); tt != "" {
		ut["hjem"] = map[string]string{"tittel": tt, "tekst": tx}
	}
	ut["tidligere"] = cfg.Godtatt != "" // har godtatt en eldre versjon av vilkårene
	if fraMaskinen(r) && (cfg.Godtatt == "" || cfg.VilkarNr < vilkarNr) {
		// Forslag til ruteradresse i oppstartsvalget. Leses fra maskinens egen rutetabell, ingenting sendes ut.
		forslag, funnet := standardRuter, false
		if gw := standardGateway(); gw != nil {
			if ip := ruterAdresse(gw.String()); ip != nil && ip.String() != dishIP {
				forslag, funnet = ip.String(), true
			}
		}
		ut["ruter_forslag"], ut["ruter_funnet"] = forslag, funnet
	}
	if fraMaskinen(r) {
		ut["token"] = a.token // nettleseren kan bare lese dette fra vår egen side (ingen CORS-hoder)
	} else {
		// Andre på hjemmenettet ser målingene, men ikke enhetens ID, postnummeret, stedet, adressene i nettet,
		// navnetjeneren eller varslene (de kan nevne enheter).
		ut["id"], ut["ruter"], ut["postnr"], ut["sted"], ut["lokal"] = "", "", "", nil, a.lokalMedSml().forAndre(a.serBruk(r))
		ut["varsler"] = map[string]any{"logg": []Varsel{}, "stille_til": 0, "aktiv": ""}
		if !a.serBruk(r) { // navnetjeneren følger samme valg som forbruket og enhetene (0.9.15)
			ut["dns"] = nil
		}
	}
	svarJSON(w, ut)
}

// apiSerie gir det grafene trenger for en periode: 1t, 24t, 7d eller 30d.
func (a *App) apiSerie(w http.ResponseWriter, r *http.Request) {
	per := map[string]int64{"1t": 3600, "24t": 86400, "7d": 7 * 86400, "30d": 30 * 86400}
	p := r.URL.Query().Get("p")
	sek, ok := per[p]
	if !ok {
		p, sek = "24t", 86400
	}
	t := time.Now().Unix()
	var punkter []Minutt
	switch p {
	case "1t", "24t":
		punkter = a.lager.alleMinutter(t - sek)
	case "7d":
		punkter = samle(a.lager.minutter(t-sek), 900)
	default:
		punkter = samle(a.lager.minutter(t-sek), 3600)
	}
	// Varmekart (ukedag x time) og fordeling over de siste 28 dagene, uansett periode.
	mm28 := a.lager.minutter(t - 28*86400)
	var varme [7][24][]float64
	fordeling := make([]int, 6) // <20, 20-30, 30-50, 50-100, 100-200, >200
	grenser := []float32{20, 30, 50, 100, 200}
	for _, m := range mm28 {
		if m.A <= 0 {
			continue
		}
		tm := time.Unix(m.T, 0)
		dag := (int(tm.Weekday()) + 6) % 7 // mandag = 0
		varme[dag][tm.Hour()] = append(varme[dag][tm.Hour()], float64(m.A))
		i := sort.Search(len(grenser), func(i int) bool { return m.A < grenser[i] })
		fordeling[i]++
	}
	var vk [7][24]float64
	for d := range varme {
		for h := range varme[d] {
			vk[d][h] = math.Round(median(varme[d][h])*10) / 10
		}
	}
	bruddP, brudd30 := a.lager.alleBrudd(t-sek), a.lager.alleBrudd(t-30*86400)
	merker, selv := []Merke{}, []Merke{}
	if fraMaskinen(r) {
		merker, selv = append(merker, merkene.alle(a.lager, t)...), autoMerker(hendelser.alle(), t-30*86400)
	} else {
		bruddP, brudd30 = utenMerknad(bruddP), utenMerknad(brudd30)
	}
	siste := append([]Minutt{}, a.lager.alleMinutter(t-1800)...) // den siste halvtimen, alltid i minutter, uansett valgt periode
	svarJSON(w, map[string]any{"p": p, "merker": merker, "auto_merker": selv, "normalt": normalomraade(mm28), "punkter": punkter, "siste": siste, "brudd": bruddP, "alle_brudd": brudd30,
		"fart": a.lager.alleFart(t - 90*86400), "varme": vk, "fordeling": fordeling, "vaer": a.lager.alleVaer(t - 48*3600), "varsel": hentVarsel(t), "vaer30": a.lager.alleVaer(t - 30*86400), "timer48": timer(a.lager.minutter(t - 48*3600)),
		"dogn": samle(a.lager.minutter(t-86400-900), 900), "timer": dogntimer(mm28), "dager": a.lager.dagerBak(time.Unix(t, 0), 90)}) // det siste døgnet i kvarter, til tidslinja, uansett valgt periode
}

// samle slår sammen minutter til lengre biter (15 min eller 1 time) for de lange periodene.
func samle(mm []Minutt, lengde int64) []Minutt {
	var ut []Minutt
	var cur []Minutt
	flush := func() {
		if len(cur) == 0 {
			return
		}
		var a, b, x, vv, rr, hh, pp []float64
		var j, l, rl float64
		var mi, q1, q3 []float64
		var ks int
		var varmet bool
		var mx float32
		var o, n, hakk, sene, rn int
		for _, m := range cur {
			mx = max(mx, m.Mx, m.X)
			hakk += m.K
			sene += m.S
			ks += m.KS
			varmet = varmet || m.VS
			if m.Mi > 0 {
				mi, q1, q3 = append(mi, float64(m.Mi)), append(q1, float64(m.Q1)), append(q3, float64(m.Q3))
			}
			if m.RN {
				rn++
				rl += float64(m.RL)
			}
			if m.A > 0 {
				a = append(a, float64(m.A))
			}
			if m.B > 0 {
				b = append(b, float64(m.B))
			}
			x = append(x, float64(m.X))
			if m.V > 0 {
				vv = append(vv, float64(m.V))
			}
			j += float64(m.J)
			l += float64(m.L)
			o += m.O
			n += m.N
			if m.RN && m.R > 0 {
				rr = append(rr, float64(m.R))
			}
			if m.DN {
				hh = append(hh, float64(m.H))
				if m.PP > 0 {
					pp = append(pp, float64(m.PP))
				}
			}
		}
		k := float64(len(cur))
		ny := Minutt{T: cur[0].T - cur[0].T%lengde, A: float32(median(a)), B: float32(median(b)), X: float32(persentil(x, 95)),
			J: float32(j / k), L: float32(l / k), O: o, N: n, V: float32(median(vv)), K: hakk, S: sene,
			KS: ks, VS: varmet, Mx: mx, Mi: float32(persentil(mi, 0)), Q1: float32(median(q1)), Q3: float32(median(q3))}
		if rn > 0 { // ruteren ble målt: ta med tapet også, så et kvarter der den ikke svarte, ikke ser friskt ut
			ny.R, ny.RL, ny.RN = float32(median(rr)), float32(rl/float64(rn)), true
		}
		if len(hh) > 0 {
			ny.H, ny.PP, ny.DN = float32(median(hh)), float32(median(pp)), true
		}
		ut = append(ut, ny)
		cur = cur[:0]
	}
	for _, m := range mm {
		if len(cur) > 0 && m.T/lengde != cur[0].T/lengde {
			flush()
		}
		cur = append(cur, m)
	}
	flush()
	return ut
}

func (a *App) apiEksport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="starlink-vakt.csv"`)
	// Et helt år er titalls megabyte. Den vanlige fristen på 30 sekunder kunne kuttet fila på en treg maskin.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
	fmt.Fprintln(w, csvBOM+"tid;ping_1111_ms;ping_8888_ms;p95_ms;jitter_ms;tap_prosent;brudd_sek;pinger;ping_vg_ms;fartstest;ruter_ms;ruter_tap_prosent;hindring_prosent;antenne_ping_ms;antenne_tap_prosent;hakk;sene_svar;tap_1111_prosent;tap_8888_prosent;dns_ms;tls_vg_ms;verste_ms;ipv4_ms;ipv6_ms;annen_linje;wifi_prosent;wifi_mbit")
	a.lager.hverLagret(func(m Minutt) { // alt som er lagret, ikke bare måneden som ligger i minnet
		linje := fmt.Sprintf("%s;%.1f;%.1f;%.1f;%.1f;%.1f;%d;%d;%.1f;%t;%.1f;%.1f;%.2f;%.1f;%.1f;%d;%d;%.1f;%.1f;%.0f;%.0f;%.1f;%.1f;%.1f;%t;%d;%d\n", time.Unix(m.T, 0).Format("2006-01-02 15:04"), m.A, m.B, m.X, m.J, m.L, m.O, m.N, m.V, m.F, m.R, m.RL, m.H, m.PP, m.PD, m.K, m.S, m.LA, m.LB, m.D, m.TL, m.Mx, m.I4, m.I6, m.AL, m.WS, m.WF)
		io.WriteString(w, strings.ReplaceAll(linje, ".", ",")) // norsk Excel leser 12.5 som en dato
	})
}

// csvTekst holder teksten i én rute. Navn på enheter kommer fra nettet, og et regneark skal vise dem, ikke regne dem ut.
func csvTekst(t string) string {
	t = strings.NewReplacer(";", ",", "\n", " ", "\r", " ", "\t", " ", `"`, "'").Replace(t)
	if t != "" && strings.ContainsRune("=+-@", rune(t[0])) {
		return "'" + t
	}
	return t
}

// csvBOM gjør at Excel leser æ, ø og å riktig.
const csvBOM = "\ufeff"

type innst struct {
	Postnr       *string    `json:"postnr"`
	Nett         *string    `json:"nett"`
	Plan         *string    `json:"plan"`
	Kit          *string    `json:"kit"`
	FartHver     *int       `json:"fart_hver"`
	AutoOppdater *bool      `json:"auto_oppdater"`
	LAN          *bool      `json:"lan"`
	LANBruk      *bool      `json:"lan_bruk"`
	PingHver     *int       `json:"ping_hver"`
	AntHver      *int       `json:"ant_hver"`      // sekunder, 0 = standard
	WifiHver     *int       `json:"wifi_hver"`     // minutter, 0 = standard
	Ruter        *string    `json:"ruter"`         // tom = finn selv
	Tilkobling   *string    `json:"tilkobling"`    // kabel, wifi eller tom = finn selv
	FartTak      *int       `json:"fart_tak"`      // GB i måneden til planlagte fartstester, 0 = ikke noe tak
	Lokal        *bool      `json:"lokal"`         // mål hjemmenettet (ruter og antenne)
	Varsel       *bool      `json:"varsel"`        // vis varsler ved klokka
	VarselKval   *bool      `json:"varsel_kval"`   // pakketap, høy ping og høy jitter
	VarselAnt    *bool      `json:"varsel_ant"`    // det antennen melder
	VarselMorgen *bool      `json:"varsel_morgen"` // oppsummering om morgenen
	VarselNatt   *bool      `json:"varsel_natt"`   // stille om natta
	VarselVaer   *bool      `json:"varsel_vaer"`   // storm, snø og solstorm
	StromSone    *string    `json:"strom_sone"`    // prisområde for strøm, tom = gjett
	StromNett    *int       `json:"strom_nett"`    // nettleie i øre/kWh
	Sted         *[]float64 `json:"sted"`          // [lat, lon] fra kartet, eller tom liste for å fjerne
	Deler        *bool      `json:"deler"`         // send anonyme sammendrag til starlink.iversenonline.no (av = bare lokalt)
	DelMer       *bool      `json:"del_mer"`       // ta med GPS-antall, avvik i retning og snøsmelting i det som deles
	DelFW        *bool      `json:"del_fw"`        // ta med programvareversjonen til antennen
	DelHjem      *bool      `json:"del_hjem"`      // ta med tall fra hjemmenettet og «Ping jorda rundt»
	KrasjSend    *bool      `json:"krasj_send"`    // send krasjrapporter av seg selv
	Behold       *int       `json:"behold"`        // dager målingene lagres
	FartSmart    *bool      `json:"fart_smart"`    // vent med planlagte fartstester når linja er i bruk
	Batteri      *bool      `json:"batteri"`       // mål sjeldnere på batteri
	Klokke       *bool      `json:"klokke"`        // legg vinduet ved klokka når det minimeres
	Mini         *bool      `json:"mini"`          // vis minivinduet når det minimeres
}

func (a *App) bruk(b []byte) (bool, string) {
	var in innst
	if err := json.Unmarshal(b, &in); err != nil {
		return false, "ugyldig"
	}
	if in.Postnr != nil && *in.Postnr != "" && !rePostnr.MatchString(*in.Postnr) {
		return false, "Postnummeret må ha fire sifre."
	}
	if in.Postnr != nil && *in.Postnr == "" && (in.Deler == nil || *in.Deler) {
		return false, "Skriv postnummeret ditt for å dele, eller slå av deling."
	}
	a.mu.Lock()
	manglerNr := in.Postnr == nil && in.Deler != nil && *in.Deler && a.cfg.Postnr == ""
	skruddPaa := in.Deler != nil && *in.Deler && a.cfg.IkkeDel
	a.mu.Unlock()
	if manglerNr {
		return false, "Skriv postnummeret ditt for å dele, eller slå av deling."
	}
	if in.Nett != nil && !nettValg[*in.Nett] {
		return false, "ugyldig nettype"
	}
	if in.Plan != nil && !planer[*in.Plan] {
		return false, "ugyldig abonnement"
	}
	if in.Kit != nil && !kits[*in.Kit] {
		return false, "ugyldig antenne"
	}
	if in.FartHver != nil && !fartValg[*in.FartHver] {
		return false, "ugyldig valg for hastighetstest"
	}
	if in.PingHver != nil && !pingValg[*in.PingHver] {
		return false, "ugyldig valg for ping"
	}
	if in.AntHver != nil && !antHverValg[*in.AntHver] || in.WifiHver != nil && !wifiHverValg[*in.WifiHver] {
		return false, "ugyldig valg for hvor ofte det leses"
	}
	if in.StromSone != nil && !stromSoner[*in.StromSone] {
		return false, "ugyldig prisområde"
	}
	if in.StromNett != nil && (*in.StromNett < 0 || *in.StromNett > 300) {
		return false, "Nettleien må være mellom 0 og 300 øre per kWh."
	}
	if in.Ruter != nil && *in.Ruter != "" && ruterAdresse(*in.Ruter) == nil {
		return false, "Ruter-adressen må være en adresse på hjemmenettet, for eksempel 192.168.1.1. La feltet stå tomt for å finne den automatisk."
	}
	if in.FartTak != nil && !takValg[*in.FartTak] {
		return false, "ugyldig datatak"
	}
	if in.Tilkobling != nil && !tilkoblingValg[*in.Tilkobling] {
		return false, "ugyldig tilkobling"
	}
	if in.Behold != nil && !beholdValg[*in.Behold] {
		return false, "ugyldig lagringstid"
	}
	var lat, lon float64
	if in.Sted != nil && len(*in.Sted) != 0 {
		if len(*in.Sted) != 2 {
			return false, "ugyldig sted"
		}
		if lat, lon = rundSted((*in.Sted)[0], (*in.Sted)[1]); lat == 0 {
			return false, "Stedet må ligge i Norge."
		}
	}
	if skruddPaa { // før delingen slås på: det som ble målt mens den var av, sendes aldri
		if err := a.startKoNaa(); err != nil {
			return false, "Delingen ble ikke slått på, for programmet fikk ikke skrevet til disken. Er den full?"
		}
	}
	a.mu.Lock()
	if in.Postnr != nil {
		a.cfg.Postnr = *in.Postnr
	}
	if in.Nett != nil {
		a.cfg.Nett = *in.Nett
		a.cfg.NettSpurt, a.nettTreff = nettSvart, 0 // brukeren har nettopp valgt: ikke spør om det samme
	}
	if in.Plan != nil {
		a.cfg.Plan = *in.Plan
	}
	if in.Kit != nil {
		a.cfg.Kit = *in.Kit
	}
	if in.FartHver != nil && a.cfg.FartHver != *in.FartHver {
		a.cfg.FartHver = *in.FartHver
		select {
		case a.fartEndret <- struct{}{}:
		default:
		}
	}
	if in.AutoOppdater != nil {
		a.cfg.AutoOppdater = *in.AutoOppdater
	}
	if in.LAN != nil {
		a.cfg.LAN = *in.LAN
	}
	if in.LANBruk != nil {
		a.cfg.LANSkjulBruk = !*in.LANBruk
	}
	if in.PingHver != nil {
		a.cfg.PingHver = *in.PingHver
	}
	if in.AntHver != nil {
		a.cfg.AntHver = *in.AntHver
	}
	if in.WifiHver != nil {
		a.cfg.WifiHver = *in.WifiHver
	}
	a.cfg.settIntervall()
	if in.Ruter != nil {
		a.cfg.Ruter = *in.Ruter
	}
	if in.FartTak != nil {
		a.cfg.FartTak = *in.FartTak
	}
	if in.Tilkobling != nil {
		a.cfg.Tilkobling = *in.Tilkobling
		a.lokal.settTilkobling(*in.Tilkobling)
	}
	if in.Lokal != nil {
		a.cfg.LokalAv = !*in.Lokal
	}
	if in.Varsel != nil {
		a.cfg.VarselAv = !*in.Varsel
	}
	if in.VarselKval != nil {
		a.cfg.VarselKvalAv = !*in.VarselKval
	}
	if in.VarselAnt != nil {
		a.cfg.VarselAntAv = !*in.VarselAnt
	}
	if in.VarselNatt != nil {
		a.cfg.VarselNatt = *in.VarselNatt
	}
	if in.VarselMorgen != nil {
		a.cfg.VarselMorgenAv = !*in.VarselMorgen
	}
	if in.VarselVaer != nil {
		a.cfg.VarselVaerAv = !*in.VarselVaer
	}
	if in.StromSone != nil {
		a.cfg.StromSone = *in.StromSone
	}
	if in.StromNett != nil {
		n := *in.StromNett
		a.cfg.StromNett = &n
	}
	stromen.settSone(stromValgSone(a.cfg))
	if in.Sted != nil {
		a.cfg.Lat, a.cfg.Lon = lat, lon
	}
	if in.Deler != nil {
		a.cfg.IkkeDel = !*in.Deler
	}
	if in.DelMer != nil {
		a.cfg.DelMer = delMerNei
		if *in.DelMer {
			a.cfg.DelMer = delMerJa
		}
	}
	if in.KrasjSend != nil {
		a.cfg.KrasjSend = delMerNei
		if *in.KrasjSend {
			a.cfg.KrasjSend = delMerJa
		}
	}
	if in.DelHjem != nil {
		a.cfg.DelHjem = delMerNei
		if *in.DelHjem {
			a.cfg.DelHjem = delMerJa
		}
	}
	if in.DelFW != nil {
		a.cfg.DelFW = delMerNei
		if *in.DelFW {
			a.cfg.DelFW = delMerJa
		}
	}
	if in.FartSmart != nil {
		a.cfg.FartSmartAv = !*in.FartSmart
	}
	if in.Klokke != nil {
		a.cfg.MinimerKlokke = *in.Klokke
	}
	if in.Mini != nil {
		a.cfg.MiniAv = !*in.Mini
	}
	if in.Batteri != nil {
		if a.cfg.BatteriAv = !*in.Batteri; a.cfg.BatteriAv {
			batteriSpar.Store(false)
		}
	}
	if in.Behold != nil {
		a.cfg.Behold = *in.Behold
	}
	a.mu.Unlock()
	ikkeLagret := a.lagre()
	if in.Behold != nil && *in.Behold != a.lager.beholdNaa() {
		a.lager.settBehold(*in.Behold)
		a.lager.rydd()
		glemHistorikk()
	}
	// Velges et annet sted på kartet, gjelder ikke den gamle adressen lenger.
	if in.Sted != nil {
		mittVaer.glemHvisFlyttet(lat, lon)
	}
	if skruddPaa {
		a.bestillSending()
	}
	if ikkeLagret != nil {
		return false, "Valget gjelder nå, men ble ikke lagret på disken og er glemt neste gang programmet starter. Er disken full?"
	}
	return true, ""
}

func (a *App) apiGodta(w http.ResponseWriter, r *http.Request, b []byte) {
	var in struct {
		Ansvar bool    `json:"ansvar"`
		Deling bool    `json:"deling"`
		Postnr *string `json:"postnr"`
	}
	json.Unmarshal(b, &in)
	if !in.Ansvar {
		svarJSON(w, map[string]any{"ok": false, "why": "Du må godta at du bruker programmet på eget ansvar."})
		return
	}
	if in.Deling && in.Postnr == nil {
		svarJSON(w, map[string]any{"ok": false, "why": "Skriv postnummeret ditt, eller velg å bruke programmet bare lokalt."})
		return
	}
	// Oppstartsvalg: abonnement, antenne, hastighetstest, pingtakt og ruter må være valgt før programmet starter.
	var valg innst
	json.Unmarshal(b, &valg)
	valg.Deler = &in.Deling
	if valg.Nett == nil || valg.Plan == nil || valg.Kit == nil || valg.FartHver == nil || valg.PingHver == nil || valg.Lokal == nil || valg.Ruter == nil {
		svarJSON(w, map[string]any{"ok": false, "why": "Du må velge abonnement, antenne, hastighetstest, pingtakt og ruter før du starter."})
		return
	}
	if *valg.Lokal && *valg.Ruter != "" && ruterAdresse(*valg.Ruter) == nil { // tomt felt: programmet finner ruteren selv
		svarJSON(w, map[string]any{"ok": false, "why": "Skriv ruterens adresse, for eksempel 192.168.1.1, eller slå av måling av hjemmenettet."})
		return
	}
	a.mu.Lock()
	spurt := a.cfg.NettSpurt
	a.mu.Unlock()
	if ok, why := a.bruk(b); !ok {
		svarJSON(w, map[string]any{"ok": false, "why": why})
		return
	}
	a.mu.Lock()
	a.cfg.NettSpurt = spurt // valget i veiviseren er ikke et svar på spørsmålet: det er der det er lettest å velge feil
	varLokal := a.cfg.IkkeDel && a.cfg.Godtatt != ""
	a.mu.Unlock()
	if in.Deling && varLokal { // brukte programmet bare lokalt før: de gamle målingene sendes aldri
		if err := a.startKoNaa(); err != nil {
			svarJSON(w, map[string]any{"ok": false, "why": "Programmet fikk ikke skrevet til disken. Er den full?"})
			return
		}
	}
	a.mu.Lock()
	a.cfg.IkkeDel = !in.Deling
	if in.Deling { // teksten i veiviseren nevner GPS-antall, avvik, snøsmelting og programvareversjon. Et tidligere nei blir stående
		if a.cfg.DelMer == 0 {
			a.cfg.DelMer = delMerJa
		}
		if a.cfg.DelFW == 0 {
			a.cfg.DelFW = delMerJa
		}
	}
	if a.cfg.Godtatt == "" { // ny bruker: har nettopp svart på alt i veiviseren
		a.cfg.HjemSpurt = true
	}
	a.cfg.Godtatt = time.Now().Format(time.RFC3339)
	a.cfg.VilkarNr = vilkarNr
	a.mu.Unlock()
	a.lagre()
	log.Println("Vilkår godtatt. Deling av anonyme sammendrag:", in.Deling)
	// Meld fra til oss med en gang, og kjør en første fartstest hvis ingen er tatt, så den nye brukeren synes straks.
	a.bestillSending()
	a.mu.Lock()
	vilFart := a.cfg.FartHver != 0
	a.mu.Unlock()
	if vilFart && a.lager.sisteFart() == nil {
		go func() {
			time.Sleep(time.Minute) // la pingen komme i gang først, så testen får med svartiden
			select {
			case a.fartNa <- struct{}{}:
			default:
			}
		}()
	}
	// Autostart er forhåndsvalgt i veiviseren, så programmet er i gang igjen etter en omstart uten at brukeren gjør noe.
	var ekstra struct {
		Autostart  bool `json:"autostart"`
		Skrivebord bool `json:"skrivebord"`
	}
	json.Unmarshal(b, &ekstra)
	if ekstra.Skrivebord && kanSkrivebord {
		go func() {
			if err := settSkrivebord(true); err != nil {
				log.Println("Snarvei på skrivebordet:", err)
			}
		}()
	}
	if ekstra.Autostart {
		if err := settAutostart(true); err != nil {
			log.Println("Autostart:", err)
		}
	}
	svarJSON(w, map[string]any{"ok": true})
}

func (a *App) apiInnstillinger(w http.ResponseWriter, r *http.Request, b []byte) {
	a.mu.Lock()
	lanFor := a.cfg.LAN
	a.mu.Unlock()
	ok, why := a.bruk(b)
	a.mu.Lock()
	lanEtter := a.cfg.LAN
	a.mu.Unlock()
	svarJSON(w, map[string]any{"ok": ok, "why": why, "omstart": lanFor != lanEtter})
}

// apiSlett: sletter alt hos oss og her, og avslutter. Programfila kan så slettes.
func (a *App) apiSlett(w http.ResponseWriter, r *http.Request, b []byte) {
	ctx, stopp := context.WithTimeout(r.Context(), 15*time.Second)
	defer stopp()
	// Er deling av og ingenting noen gang sendt herfra, finnes det ikke noe hos oss å slette. Da kontaktes ikke serveren.
	a.mu.Lock()
	aldriSendt := a.cfg.IkkeDel && !a.cfg.HarSendt
	a.mu.Unlock()
	if _, err := os.Stat(filepath.Join(a.dir, "sendt.json")); err == nil {
		aldriSendt = false
	}
	if !aldriSendt {
		if err := a.slettHosOss(ctx); err != nil {
			svarJSON(w, map[string]any{"ok": false, "why": err.Error() + ". Ingenting er slettet. Prøv igjen når nettet virker."})
			return
		}
	}
	stengSkriving(true) // løkkene går til programmet er avsluttet, men skal ikke skrive noe nytt
	a.lager.slettAlt()
	glemHistorikk()
	mittVaer.sett(nil)
	varslene.toem()
	os.Remove(filepath.Join(a.dir, sluttFil))
	landet.toem()
	himmelHist.toem()
	jordaLogg.toem()
	stromen.toem()
	innsikt.toem()
	hendelser.toem()
	settAutostart(false)
	a.mu.Lock()
	gammelID, iLager := a.cfg.ID, a.cfg.NokkelK != ""
	a.mu.Unlock()
	if iLager {
		glemNokkel(gammelID)
	}
	a.mu.Lock()
	a.cfg = Config{ID: tilfeldigHex(16), Nokkel: tilfeldigHex(32), FartHver: fartTre, Fart3: true, AutoOppdater: true}
	a.slettet = true
	a.mu.Unlock()
	log.SetOutput(os.Stderr) // loggen tømmes og slettes også
	os.Truncate(filepath.Join(a.dir, "vakt.log"), 0)
	ryddData(a.dir)
	svarJSON(w, map[string]any{"ok": true})
	go func() { time.Sleep(500 * time.Millisecond); stoppTjeneste(); a.avslutt() }()
}

func (a *App) apiAutostart(w http.ResponseWriter, r *http.Request, b []byte) {
	var in struct {
		Paa bool `json:"paa"`
	}
	json.Unmarshal(b, &in)
	if err := settAutostart(in.Paa); err != nil {
		svarJSON(w, map[string]any{"ok": false, "why": strings.TrimSpace(err.Error())})
		return
	}
	svarJSON(w, map[string]any{"ok": true})
}

func (a *App) apiSkrivebord(w http.ResponseWriter, _ *http.Request, b []byte) {
	var in struct {
		Paa bool `json:"paa"`
	}
	json.Unmarshal(b, &in)
	if err := settSkrivebord(in.Paa); err != nil {
		svarJSON(w, map[string]any{"ok": false, "why": "Snarveien: " + err.Error() + "."})
		return
	}
	svarJSON(w, map[string]any{"ok": true})
}

// iKo teller ferdige timer som ennå ikke er bekreftet mottatt av serveren (de ligger trygt her til de er sendt).
func (a *App) iKo(t int64) int {
	// Regnes høyst én gang i minuttet: oversikten spør annethvert sekund, og svaret endrer seg bare hver time.
	a.huskMu.Lock()
	if a.koMin == t/60 {
		n := a.koSist
		a.huskMu.Unlock()
		return n
	}
	a.huskMu.Unlock()
	n := a.iKoRegn(t)
	a.huskMu.Lock()
	a.koMin, a.koSist = t/60, n
	a.huskMu.Unlock()
	return n
}

func (a *App) iKoRegn(t int64) int {
	s, err := a.lesSendt()
	if err != nil {
		return 0
	}
	fra := max(s.Time+3600, t-koDager*24*3600)
	n := 0
	for _, x := range timer(a.lager.minutter(fra)) {
		if x.T < t-t%3600 && x.T > s.Time {
			n++
		}
	}
	return n
}

// apiTilbakemelding sender en forbedring eller kommentar brukeren selv har skrevet, til nettstedet.
// Bare teksten, e-postadressen hvis brukeren oppgir den, programversjon og operativsystem.
func (a *App) apiTilbakemelding(w http.ResponseWriter, r *http.Request, b []byte) {
	var inn struct {
		Melding  string `json:"melding"`
		Epost    string `json:"epost"`
		Diagnose bool   `json:"diagnose"` // legg ved diagnosen brukeren nettopp har sett
	}
	if json.Unmarshal(b, &inn) != nil || len([]rune(strings.TrimSpace(inn.Melding))) < 5 {
		svarJSON(w, map[string]any{"ok": false, "why": "Skriv litt mer før du sender."})
		return
	}
	// Fra 0.9.4 må e-postadressen være med: uten den kan vi ikke svare, og de fleste meldinger trenger et svar.
	if e := strings.TrimSpace(inn.Epost); !epostForm.MatchString(e) {
		svarJSON(w, map[string]any{"ok": false, "why": "Skriv inn e-postadressen din, så vi kan svare deg."})
		return
	}
	if len(inn.Melding) > 6000 || len(inn.Epost) > 120 {
		svarJSON(w, map[string]any{"ok": false, "why": "Meldingen er for lang (høyst 1500 tegn)."})
		return
	}
	var vedlegg string
	if inn.Diagnose {
		a.mu.Lock()
		vedlegg = a.sistDiagnose
		a.mu.Unlock()
	}
	ok, why := a.sendMelding(r.Context(), inn.Melding, strings.TrimSpace(inn.Epost), vedlegg)
	svarJSON(w, map[string]any{"ok": ok, "why": why})
}

// sendMelding sender en tekst brukeren har valgt å sende, med eller uten vedlegg. Gikk det ikke, følger en forklaring.
func (a *App) sendMelding(ctx context.Context, tekst, epost, vedlegg string) (bool, string) {
	if a.aapneNokkelen() != nil {
		return false, "Nøkkellageret på maskinen svarer ikke. Prøv igjen senere."
	}
	a.mu.Lock()
	id, nokkel := a.cfg.ID, a.cfg.Nokkel
	a.mu.Unlock()
	melding := map[string]any{"v": 1, "id": id, "nokkel": nokkel, "melding": tekst, "epost": epost, "ver": versjon, "os": osNavn()}
	if vedlegg != "" {
		melding["diagnose"] = vedlegg
	}
	body, _ := json.Marshal(melding)
	c, avbryt := context.WithTimeout(ctx, 20*time.Second)
	defer avbryt()
	req, _ := http.NewRequestWithContext(c, "POST", mottak, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon)
	res, err := sendKlient.Do(req)
	if err != nil {
		return false, "Fikk ikke kontakt med starlink.iversenonline.no. Prøv igjen senere."
	}
	defer res.Body.Close()
	var svar struct {
		OK  bool   `json:"ok"`
		Why string `json:"why"`
	}
	json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&svar)
	if !svar.OK {
		hvorfor := "Meldingen ble ikke tatt imot. Prøv igjen senere, eller skriv til post@iversenonline.no."
		if svar.Why == "for-mange" {
			hvorfor = "Du har sendt flere meldinger på kort tid. Prøv igjen om en time."
		}
		return false, hvorfor
	}
	// Nå finnes det noe hos oss under denne ID-en, også når deling er av. «Slett alt» må da spørre serveren.
	a.mu.Lock()
	forste := !a.cfg.HarSendt
	a.cfg.HarSendt = true
	a.mu.Unlock()
	if forste {
		a.lagre()
	}
	return true, ""
}

// lokalMedSml er statusen for hjemmenettet, med antennens bruddlogg satt opp mot programmets egen.
func (a *App) lokalMedSml() LokalStatus {
	s := a.lokal.status()
	if h := s.Hist; h != nil {
		vaaken := slices.DeleteFunc(slices.Clone(h.Brudd), func(b DishBrudd) bool { return !a.lager.maalteVed(b.S) })
		h.Sml = sammenlignBrudd(a.lager.alleBrudd(h.Fra), vaaken, h.Fra)
		if n := len(h.Brudd); n > 50 {
			h.Brudd = h.Brudd[n-50:]
		}
	}
	return s
}

// intListe gjør bytes om til tall, så JSON blir en vanlig liste og ikke base64.
func intListe(b []uint8) []int {
	ut := make([]int, len(b))
	for i, x := range b {
		ut[i] = int(x)
	}
	return ut
}
