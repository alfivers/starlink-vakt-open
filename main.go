// Starlink-vakt: måler Starlink-linja di hele døgnet og viser det i en oversikt i nettleseren.
// Laget av starlink.iversenonline.no. Brukes på eget ansvar.
//
// Programmet gjør bare dette:
//  1. måler linja: ping, navneoppslag og tilkobling mot faste adresser, så ofte brukeren velger
//  2. leser status fra Starlink-antennen og ruteren på hjemmenettet (bare lesing)
//  3. tester farten mot Cloudflare (speed.cloudflare.com) så ofte brukeren har valgt, automatisk høyst én gang i timen
//  4. deler et sammendrag med starlink.iversenonline.no hvis brukeren har sagt ja (se sender.go)
//  5. ser etter signerte oppdateringer. De installeres automatisk, eller når brukeren trykker, etter hva brukeren har valgt
//  6. viser oversikten på http://127.0.0.1:8790, og på hjemmenettet (bare lesing) hvis brukeren slår det på
//
// Full liste over hva det kobler seg til, står i README.md. Det tar aldri imot kommandoer fra serveren og trenger
// ikke administrator.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Settes ved bygging (-ldflags "-X main.versjon=0.1.0 -X main.versjonNr=1").
var (
	versjon   = "0.0.0-utvikling"
	versjonNr = "0"
)

const (
	nettsted     = "https://starlink.iversenonline.no"
	vilkarNr     = 4 // økes hvis vilkårene endres, da må brukeren godta på nytt (2: nye vilkår og automatisk oppdatering, 3: ruter, antenne og sted, 4: alle nett, nettype)
	standardPort = 8790
)

func main() {
	port := flag.Int("port", 0, "port for oversikten (standard 8790)")
	ingenNettleser := flag.Bool("ikke-aapne", false, "ikke åpne nettleseren ved oppstart")
	mappe := flag.String("mappe", "", "mappe for data (standard: mappen «data» ved siden av programmet)")
	visVersjon := flag.Bool("versjon", false, "vis versjon og avslutt")
	visKode := flag.Bool("kode", false, "lag en kode for oppsett fra en annen maskin på hjemmenettet, og avslutt")
	autostart := flag.Bool("autostart", false, "start av seg selv etter omstart, og avslutt")
	selvtest := flag.Bool("selvtest", false, "sjekk at programfila er hel, skriv versjonsnummeret og avslutt (brukes ved oppdatering)")
	snarvei := flag.Bool("snarvei", false, "lag snarvei i Start-menyen og avslutt (Windows, brukes ved installasjon)")
	skrivebord := flag.Bool("skrivebord", false, "lag snarvei på skrivebordet og avslutt (Windows)")
	avinst := flag.Bool("avinstaller", false, "fjern programmet fra maskinen")
	aapne := flag.Bool("aapne", false, "vis oversikten i eget vindu, og start programmet hvis det ikke går (ikonet på Linux)")
	flyttbar := flag.Bool("flyttbar", false, "ikke installer: kjør fra mappen fila ligger i (Windows)")
	flag.Parse()
	if *selvtest {
		os.Exit(kjorSelvtest())
	}
	for valg, paa := range map[string]bool{"snarvei": *snarvei, "skrivebord": *skrivebord, "avinstaller": *avinst, "aapne": *aapne} {
		if paa {
			if kode, ferdig := plattformFlagg(valg); ferdig {
				os.Exit(kode)
			}
		}
	}
	// Startet fra for eksempel Nedlastinger: legg programmet på fast plass og fortsett derfra.
	if !*flyttbar && !*visVersjon && !*visKode && !*autostart && *mappe == "" && overlatTilInstallert(os.Args[1:]) {
		return
	}
	if *visVersjon {
		fmt.Println("Linjevakt", versjon)
		return
	}

	if *mappe == "" && !*autostart && !*visKode && butikkStart(ingenNettleser) {
		return
	}

	dir := *mappe
	if dir == "" {
		exe, err := os.Executable()
		if err != nil {
			fatal("Fant ikke programfila: %v", err)
		}
		dir = filepath.Join(filepath.Dir(exe), "data")
		if d := standardDatamappe(exe); d != "" {
			dir = d
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fatal("Klarte ikke å lage datamappen %s: %v", dir, err)
	}
	if *autostart {
		if err := settAutostart(true); err != nil {
			fmt.Println("Autostart:", err)
			os.Exit(1)
		}
		fmt.Println("Autostart er slått på.")
		return
	}
	if *visKode {
		var c Config
		if b, err := os.ReadFile(filepath.Join(dir, "innstillinger.json")); err == nil && json.Unmarshal(b, &c) == nil && c.Godtatt != "" && c.VilkarNr >= vilkarNr {
			fmt.Println("Programmet er allerede satt opp. Ingen kode trengs.")
			return
		}
		kode, err := nyOppsettKode(dir)
		if err != nil {
			fmt.Println("Klarte ikke å lage koden:", err)
			os.Exit(1)
		}
		navn, _ := os.Hostname()
		fmt.Printf("Kode for oppsett: %s (gjelder i 30 minutter)\n", kode)
		fmt.Printf("Åpne http://%s.local:%d på PC-en eller mobilen, og tast koden.\n", navn, standardPort)
		// Navnet virker bare der maskinen kunngjør seg selv på nettet (mDNS). Adressen virker alltid.
		if c, err := net.Dial("udp4", "192.168.255.255:9"); err == nil { // sender ingenting: spør bare hvilken adresse maskinen ville brukt
			if ip, ok := c.LocalAddr().(*net.UDPAddr); ok && ip.IP.IsPrivate() {
				fmt.Printf("Virker ikke navnet, bruk http://%s:%d\n", ip.IP, standardPort)
			}
			c.Close()
		}
		fmt.Println("Kjører programmet allerede, må det startes på nytt før koden virker: systemctl --user restart starlink-vakt")
		return
	}
	if lf, err := aapneLogg(filepath.Join(dir, "vakt.log")); err == nil {
		log.SetOutput(lf)
	}

	// Kjører programmet allerede? Da vises bare vinduet til det som kjører, og denne kopien rører ikke dataene.
	if *port == 0 && !*ingenNettleser && kjorerAllerede(standardPort) {
		aapneNettleser(fmt.Sprintf("http://127.0.0.1:%d/", standardPort))
		return
	}
	fmt.Println("Linjevakt", versjon, "– laget av starlink.iversenonline.no. Brukes på eget ansvar.")
	startVakt(dir) // kom ikke forrige oppstart i gang? Da legges forrige versjon tilbake, eller det ses etter en rettelse
	app, err := nyApp(dir)
	if err != nil {
		fatal("%v", err)
	}
	app.startKrasjvakt()
	if *port > 0 {
		app.port = *port
	} else if app.cfg.Port > 0 {
		app.port = app.cfg.Port
	}

	ctx, stopp := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopp()
	app.avslutt = stopp

	adr := fmt.Sprintf("http://127.0.0.1:%d/", app.port)
	if err := app.startWeb(ctx); err != nil {
		// Kjører programmet allerede? Da åpnes bare vinduet til det som kjører, og denne kopien avslutter.
		kl := &http.Client{Timeout: 2 * time.Second}
		if res, err2 := kl.Get(adr + "api/status"); err2 == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK && !*ingenNettleser {
				startPent() // programmet kjører fra før: ikke en mislykket oppstart
				aapneNettleser(adr)
				return
			}
		}
		startPent()                           // porten er opptatt: ikke en feil i denne versjonen
		if os.Getenv("INVOCATION_ID") != "" { // systemd starter oss igjen etter ti sekunder: vent, så ikke minnekortet slites av stadige omstarter
			log.Printf("Porten %d er i bruk av et annet program. Prøver igjen om ti minutter.", app.port)
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Minute):
			}
		}
		fatal("Klarte ikke å starte oversikten på port %d: %v", app.port, err)
	}
	webOppe.Store(true)
	fmt.Println("Oversikten:", adr)
	fmt.Println("Stopp programmet fra ikonet ved klokka (Windows), eller med Ctrl+C.")
	if !*ingenNettleser && os.Getenv("INVOCATION_ID") == "" {
		go func() { time.Sleep(700 * time.Millisecond); aapneNettleser(adr) }()
	}

	go sikreInstallasjon()
	go app.krasjLokke(ctx)
	go kjorKurv(ctx, app, adr)

	app.kjor(ctx)
	startPent() // avsluttet av brukeren: ikke en mislykket oppstart
	app.lagre()
	app.skrivAlt()
	app.merkSlutt()
	ventPaaKurv()
	etterAvslutt() // etter en oppdatering: den nye versjonen tar over her
	log.Println("Avsluttet.")
}

// fatal brukes når programmet ikke kan starte. På Windows har programmet ikke noe konsollvindu, så feilen
// vises i en dialog. Ellers ville brukeren ikke sett noe som helst.
func fatal(format string, a ...any) {
	tekst := fmt.Sprintf(format, a...)
	log.Println("Stopper:", tekst)
	visFeil("Linjevakt kunne ikke starte.\n\n" + tekst + "\n\nSend gjerne denne meldingen til post@iversenonline.no.")
	os.Exit(1)
}

// kjorerAllerede ser om en Starlink-vakt svarer på porten fra før.
func kjorerAllerede(port int) bool {
	kl := &http.Client{Timeout: 800 * time.Millisecond}
	res, err := kl.Get(fmt.Sprintf("http://127.0.0.1:%d/api/enkel", port)) // lite svar: status er for stort til å leses her
	if err != nil {
		return false
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	return res.StatusCode == http.StatusOK && strings.Contains(string(b), `"versjon"`)
}

const loggMaks = 2 << 20 // byte

// loggFil skriver til vakt.log og til konsollen. Over 2 MB flyttes fila til vakt.log.1, og en ny begynner. Det skjer
// mens programmet kjører, så loggen ikke vokser på en maskin som står på i måneder. Pakken log tar én linje om gangen.
type loggFil struct {
	sti  string
	f    *os.File
	str  int64
	maks int64
}

func aapneLogg(sti string) (*loggFil, error) {
	l := &loggFil{sti: sti, maks: loggMaks}
	return l, l.aapne()
}

func (l *loggFil) aapne() error {
	if st, err := os.Stat(l.sti); err == nil && st.Size() > l.maks {
		os.Rename(l.sti, l.sti+".1")
	}
	f, err := os.OpenFile(l.sti, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		l.f = nil
		return err
	}
	l.f, l.str = f, 0
	if st, err := f.Stat(); err == nil {
		l.str = st.Size()
	}
	return nil
}

func (l *loggFil) Write(p []byte) (int, error) {
	os.Stderr.Write(p)
	if l.f != nil && l.str > l.maks {
		l.f.Close()
		l.aapne()
	}
	if l.f == nil {
		return len(p), nil
	}
	n, err := l.f.Write(p)
	l.str += int64(n)
	return n, err
}
