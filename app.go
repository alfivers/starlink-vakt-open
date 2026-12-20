package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Innstillinger. Lagres i data/innstillinger.json. Nøkkelen er enhetens hemmelige nøkkel mot serveren
// (tilfeldig, laget her). Serveren lagrer bare et avtrykk (hash) av den.
type Config struct {
	Godtatt        string  `json:"godtatt,omitempty"`  // tidspunkt brukeren godtok vilkårene
	IkkeDel        bool    `json:"ikke_del,omitempty"` // brukeren har valgt «bare lokalt»: ingenting sendes til starlink.iversenonline.no
	DelMer         int     `json:"del_mer,omitempty"`  // del GPS-antall, avvik i retning og snøsmelting: 0 = ikke spurt, 1 = ja, 2 = nei
	VilkarNr       int     `json:"vilkar_nr,omitempty"`
	ID             string  `json:"id"`
	Nokkel         string  `json:"nokkel"`
	Postnr         string  `json:"postnr,omitempty"`
	Nett           string  `json:"nett,omitempty"`             // sl (Starlink), fiber, mobil, kabel eller annet. Velges i veiviseren
	Plan           string  `json:"plan,omitempty"`             // 100, 200, max, roam, lite
	Kit            string  `json:"kit,omitempty"`              // Standard, Mini, Performance
	FartHver       int     `json:"fart_hver"`                  // timer mellom fartstester: 0 = av, 1, 3, 6 eller 24 (om natten). 8 = tre faste tider
	Fart3          bool    `json:"fart3,omitempty"`            // flyttet fra én til tre tester i døgnet (0.7.7), gjøres bare én gang
	AutoOppdater   bool    `json:"auto_oppdater"`              // installer signerte versjoner automatisk. Brukeren velger ved oppstart, standard på
	HarSendt       bool    `json:"har_sendt,omitempty"`        // noe er sendt til starlink.iversenonline.no fra denne installasjonen
	LAN            bool    `json:"lan,omitempty"`              // vis oversikten for andre på hjemmenettet (bare lesing)
	PingHver       int     `json:"ping_hver,omitempty"`        // sekunder mellom pingene: 2, 5 (standard), 10, 30 eller 60
	Ping5          bool    `json:"ping5,omitempty"`            // flyttet fra gammel standard (10 s) til ny (5 s), gjøres bare én gang
	Ruter          string  `json:"ruter,omitempty"`            // ruterens adresse hvis brukeren har skrevet den selv. Tom = finn selv
	Tilkobling     string  `json:"tilkobling,omitempty"`       // kabel eller wifi hvis brukeren har valgt selv. Tom = finn selv
	ForbrukGrense  int     `json:"forbruk_grense,omitempty"`   // GB i måneden før det varsles. 0 = ikke noe varsel
	EnhetVakt      bool    `json:"enhet_vakt,omitempty"`       // se etter nye enheter hver time
	FartTak        int     `json:"fart_tak,omitempty"`         // GB i måneden til planlagte fartstester. 0 = ikke noe tak
	VarselAv       bool    `json:"varsel_av,omitempty"`        // ikke vis varsler ved klokka i det hele tatt
	VarselKvalAv   bool    `json:"varsel_kval_av,omitempty"`   // ikke varsle om pakketap, høy ping og høy jitter
	VarselAntAv    bool    `json:"varsel_ant_av,omitempty"`    // ikke varsle om det antennen melder
	VarselMorgenAv bool    `json:"varsel_morgen_av,omitempty"` // ingen oppsummering om morgenen
	VarselVaerAv   bool    `json:"varsel_vaer_av,omitempty"`   // ingen varsler om storm, snø og solstorm
	StromSone      string  `json:"strom_sone,omitempty"`       // prisområde for strøm, NO1 til NO5. Tom = gjett ut fra postnummeret
	StromNett      *int    `json:"strom_nett,omitempty"`       // nettleie i øre/kWh. Ikke satt = 45
	LokalAv        bool    `json:"lokal_av,omitempty"`         // ikke mål hjemmenettet (ruter og antenne)
	Lat            float64 `json:"lat,omitempty"`              // sted brukeren har valgt på kartet, avrundet til en rute på noen km. 0 = ikke valgt
	Lon            float64 `json:"lon,omitempty"`
	Port           int     `json:"port,omitempty"`
}

var (
	rePostnr = regexp.MustCompile(`^[0-9]{4}$`)
	reSym    = regexp.MustCompile(`^[a-z_]{1,40}$`) // værsymbolene fra Meteorologisk institutt
	planer   = map[string]bool{"100": true, "200": true, "max": true, "roam": true, "lite": true, "": true}
	kits     = map[string]bool{"Standard": true, "Mini": true, "Performance": true, "": true}
	fartValg = map[int]bool{0: true, 1: true, 3: true, 6: true, 8: true, 24: true}
	nettValg = map[string]bool{"sl": true, "fiber": true, "mobil": true, "kabel": true, "annet": true}
)

type App struct {
	dir     string
	port    int
	token   string // tilfeldig for hver kjøring: må følge med alle endringer fra oversikten
	avslutt context.CancelFunc

	mu           sync.Mutex
	cfg          Config
	maal         *Maaler
	lokal        *Lokal
	lager        *Lager
	status       Status
	sammen       json.RawMessage // sammenligning fra serveren (ferdig regnet ut der)
	sistDiagnose string          // diagnosen brukeren sist fikk se, i tilfelle den legges ved en feilmelding
	prisNytt     *PrisNytt
	varsletVer   int // versjonen Mac-brukeren sist fikk varsel om
	fartNa       chan struct{}
	sendNa       chan struct{} // ber om sending med en gang
	oppdNa       chan bool
	hintetNr     int           // siste versjonsnummer serveren har hintet om (bare brukt av sendeløkka)
	installerNa  chan int      // versjonsnummeret brukeren har godkjent
	fartEndret   chan struct{} // brukeren har endret hvor ofte farten skal testes
	punkt        *Punkt        // et punkt i kommunen (fra serveren), for satellittkartet
	slettet      bool          // alt er slettet: ikke lagre innstillingene på nytt ved avslutning
}

// Status vises i oversikten.
type Status struct {
	Starlink   *bool  `json:"starlink"`             // nil = ikke sjekket ennå
	SistSendt  int64  `json:"sist_sendt,omitempty"` // unix
	SendFeil   string `json:"send_feil,omitempty"`
	FartKjorer bool   `json:"fart_kjorer"`
	OppdTekst  string `json:"oppd_tekst,omitempty"`
	OppdFeil   bool   `json:"oppd_feil,omitempty"`
	NyVersjon  string `json:"ny_versjon,omitempty"`
	NyNr       int    `json:"ny_nr,omitempty"`
	Nytt       string `json:"nytt,omitempty"` // hva som er nytt i versjonen som venter på godkjenning
	PingMetode string `json:"ping_metode"`
	Nett       string `json:"nett,omitempty"` // slik serveren har registrert nettet (sl bare når adressen er Starlink)
	Pop        *Pop   `json:"pop,omitempty"`  // Starlink-punktet linja går gjennom (fra serveren)
}

func tilfeldigHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func nyApp(dir string) (*App, error) {
	a := &App{dir: dir, port: standardPort, token: tilfeldigHex(16), fartNa: make(chan struct{}, 1), sendNa: make(chan struct{}, 1), oppdNa: make(chan bool, 1), installerNa: make(chan int, 1), fartEndret: make(chan struct{}, 1)}
	a.cfg = Config{FartHver: fartTre, AutoOppdater: true}
	if c, ok := lesInnstillinger(dir); ok {
		a.cfg = c
	}
	if len(a.cfg.ID) != 32 || len(a.cfg.Nokkel) != 64 {
		a.cfg.ID = tilfeldigHex(16)
		a.cfg.Nokkel = tilfeldigHex(32)
	}
	if !fartValg[a.cfg.FartHver] {
		a.cfg.FartHver = fartTre
	}
	// 0.7.7: én test om natten ble til tre i døgnet. Den som vil ha én, velger det på nytt, og da blir det stående.
	if !a.cfg.Fart3 {
		if a.cfg.FartHver == 24 {
			a.cfg.FartHver = fartTre
		}
		a.cfg.Fart3 = true
	}
	a.lager = nyttLager(dir)
	manifestFil = filepath.Join(dir, "manifest-sett.txt")
	a.maal = nyMaaler(a.lager)
	a.lokal = &Lokal{vedBrudd: a.lager.merkFraAntennen}
	if !pingValg[a.cfg.PingHver] {
		a.cfg.PingHver = standardPingHver
	}
	// 0.5.0: standarden gikk fra 10 til 5 sekunder. De som sto på den gamle standarden flyttes over én gang.
	// Den som vil ha 10 sekunder, velger det på nytt under Innstillinger, og da blir det stående.
	if !a.cfg.Ping5 {
		if a.cfg.PingHver == 10 {
			a.cfg.PingHver = standardPingHver
		}
		a.cfg.Ping5 = true
	}
	a.maal.intervall = func() int {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.cfg.PingHver
	}
	a.maal.lokal = a.lokal
	a.cfg.Lat, a.cfg.Lon = rundSted(a.cfg.Lat, a.cfg.Lon)
	if a.cfg.Ruter != "" && ruterAdresse(a.cfg.Ruter) == nil {
		a.cfg.Ruter = ""
	}
	if !tilkoblingValg[a.cfg.Tilkobling] {
		a.cfg.Tilkobling = ""
	}
	a.lokal.settTilkobling(a.cfg.Tilkobling)
	a.lagre()
	return a, nil
}

var lagreLaas sync.Mutex // to lagringer samtidig skal ikke kunne legge en gammel utgave øverst

func (a *App) lagre() {
	lagreLaas.Lock()
	defer lagreLaas.Unlock()
	a.mu.Lock()
	if a.slettet {
		a.mu.Unlock()
		return
	}
	b, _ := json.MarshalIndent(a.cfg, "", "  ")
	a.mu.Unlock()
	p := filepath.Join(a.dir, "innstillinger.json")
	if err := skrivTrygt(p, b); err != nil {
		log.Println("Innstillingene ble ikke lagret:", err)
		return
	}
	skrivTrygt(p+".bak", b)
}

func (a *App) godtatt() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.Godtatt != "" && a.cfg.VilkarNr >= vilkarNr
}

// deler er sann når brukeren har valgt å dele anonyme sammendrag. Står det av, brukes alt lokalt og ingenting sendes.
func (a *App) deler() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.cfg.IkkeDel
}

// harSamtykke er sann når brukeren har godtatt vilkårene en gang, også en eldre versjon av dem.
func (a *App) harSamtykke() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.Godtatt != ""
}

// kjor venter til brukeren har godtatt, og starter så målingene. Ingenting måles eller sendes før det.
// Har vilkårene endret seg siden brukeren godtok (ny versjon av programmet), fortsetter det brukeren alt har
// sagt ja til: ping, fartstest og oppdateringer. Sendingen og de nye målingene av hjemmenettet venter til de
// nye vilkårene er godtatt. Slik kan en oppdatering aldri stenge et program ute fra senere oppdateringer.
func (a *App) kjor(ctx context.Context) {
	for !a.harSamtykke() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
	metode := a.maal.velgMetode()
	a.mu.Lock()
	a.status.PingMetode = metode
	a.mu.Unlock()
	log.Println("Starter målingene. Ping-metode:", metode)
	var wg sync.WaitGroup
	wg.Add(5)
	go func() {
		defer wg.Done()
		a.lokal.kjor(ctx, a.maal.p, func() (string, bool) {
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.cfg.Ruter, !a.cfg.LokalAv && a.cfg.VilkarNr >= vilkarNr
		}, a.maal.tempo, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.cfg.Nett == "" || a.cfg.Nett == "sl" // antennen leses bare på Starlink
		})
	}()
	go func() { defer wg.Done(); a.maal.kjor(ctx) }()
	go ekstraLokke(ctx, a.godtatt)
	go dnsLokke(ctx, a.godtatt)
	go a.varselLokke(ctx)
	go a.vakthold(ctx)
	go a.nettLokke(ctx)
	go a.stromLokke(ctx)
	go a.prisLokke(ctx)
	go a.vaerLokke(ctx)
	go a.vaerVarselLokke(ctx)
	go a.hjemmeLokke(ctx)
	go a.innsiktLokke(ctx)
	go func() { defer wg.Done(); a.fartLokke(ctx) }()
	go func() { defer wg.Done(); a.sendLokke(ctx) }()
	go func() { defer wg.Done(); a.oppdaterLokke(ctx) }()
	wg.Wait()
}

// Stedet brukeren velger på kartet rundes av til nærmeste 0,05 grad før det lagres eller sendes.
// Det gir en rute på omtrent 3 x 5 km: nok til riktig vær, for grovt til å peke ut et hus.
const stedRute = 0.05

func rundSted(lat, lon float64) (float64, float64) {
	if lat < 57 || lat > 81 || lon < 4 || lon > 32 {
		return 0, 0 // utenfor Norge (med Svalbard): regnes som ikke valgt
	}
	r := func(x float64) float64 { return math.Round(math.Round(x/stedRute)*stedRute*100) / 100 }
	return r(lat), r(lon)
}

// kurvOppetid gir linja «Oppe i dag: 99,98 %» og siste brudd, til hurtigvisningen på ikonet ved klokka.
func (a *App) kurvOppetid() string {
	naa := time.Now()
	midnatt := time.Date(naa.Year(), naa.Month(), naa.Day(), 0, 0, 0, 0, naa.Location()).Unix()
	mm := a.lager.minutter(midnatt)
	if len(mm) == 0 {
		return ""
	}
	var o float64
	for _, m := range mm {
		o += float64(m.O)
	}
	ut := strings.Replace(fmt.Sprintf("Oppe i dag: %.2f %%", 100*(1-o/float64(len(mm)*60))), ".", ",", 1)
	if bb := a.lager.alleBrudd(naa.Unix() - 7*86400); len(bb) > 0 {
		b := bb[len(bb)-1]
		ut += "\nSiste brudd: " + time.Unix(b.S, 0).Format("02.01. 15:04")
	}
	return ut
}
