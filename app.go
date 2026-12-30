package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Innstillinger. Lagres i data/innstillinger.json. Nøkkelen er enhetens hemmelige nøkkel mot serveren
// (tilfeldig, laget her). Serveren lagrer bare et avtrykk (hash) av den.
type Config struct {
	Godtatt        string           `json:"godtatt,omitempty"`    // tidspunkt brukeren godtok vilkårene
	IkkeDel        bool             `json:"ikke_del,omitempty"`   // brukeren har valgt «bare lokalt»: ingenting sendes til starlink.iversenonline.no
	DelMer         int              `json:"del_mer,omitempty"`    // del GPS-antall, avvik i retning og snøsmelting: 0 = ikke spurt, 1 = ja, 2 = nei
	DelHjem        int              `json:"del_hjem,omitempty"`   // del kabel eller Wi-Fi, bånd, signal og «Ping jorda rundt» (0.9.1), et eget ja: 0 = ikke spurt, 1 = ja, 2 = nei
	HjemSpurt      bool             `json:"hjem_spurt,omitempty"` // satt opp fra 0.9.12: ikke spør om DelHjem på forsiden. Spørsmålet står under Norge Rundt og i innstillingene
	DelFW          int              `json:"del_fw,omitempty"`     // del programvareversjonen til antennen (0.8.6), et eget ja: 0 = ikke spurt, 1 = ja, 2 = nei
	KrasjSend      int              `json:"krasj_send,omitempty"` // send krasjrapporter av seg selv (0.9.12): 0 = ikke spurt, 1 = ja, 2 = nei
	NettSpurt      int              `json:"nett_spurt,omitempty"` // spørsmålet om riktig nett, se nettvalg.go: 0 = ikke spurt, 1 = spurt, 2 = besvart
	VilkarNr       int              `json:"vilkar_nr,omitempty"`
	ID             string           `json:"id"`
	Nokkel         string           `json:"nokkel"`             // tom i fila når nøkkelen ligger i nøkkellageret, se nokkel.go
	NokkelK        string           `json:"nokkel_k,omitempty"` // den krypterte nøkkelen (Windows) eller «nokkelring» (Mac)
	Postnr         string           `json:"postnr,omitempty"`
	Nett           string           `json:"nett,omitempty"`             // sl (Starlink), fiber, mobil, kabel eller annet. Velges i veiviseren
	Plan           string           `json:"plan,omitempty"`             // 100, 200, max, roam, lite
	Kit            string           `json:"kit,omitempty"`              // Standard, Mini, Performance
	FartHver       int              `json:"fart_hver"`                  // timer mellom fartstester: 0 = av, 1, 3, 6 eller 24 (om natten). 8 = natt, dag og kveld
	Fart3          bool             `json:"fart3,omitempty"`            // flyttet fra én til tre tester i døgnet (0.7.7), gjøres bare én gang
	AutoOppdater   bool             `json:"auto_oppdater"`              // installer signerte versjoner automatisk. Brukeren velger ved oppstart, standard på
	HarSendt       bool             `json:"har_sendt,omitempty"`        // noe er sendt til starlink.iversenonline.no fra denne installasjonen
	LAN            bool             `json:"lan,omitempty"`              // vis oversikten for andre på hjemmenettet (bare lesing)
	LANSkjulBruk   bool             `json:"lan_skjul_bruk,omitempty"`   // skjul forbruket for andre enheter når oversikten vises på hjemmenettet (0.9.14). Vises fra start
	PingHver       int              `json:"ping_hver,omitempty"`        // sekunder mellom pingene: 2, 5 (standard), 10, 30 eller 60
	Ping5          bool             `json:"ping5,omitempty"`            // flyttet fra gammel standard (10 s) til ny (5 s), gjøres bare én gang
	Ruter          string           `json:"ruter,omitempty"`            // ruterens adresse hvis brukeren har skrevet den selv. Tom = finn selv
	Tilkobling     string           `json:"tilkobling,omitempty"`       // kabel eller wifi hvis brukeren har valgt selv. Tom = finn selv
	ForbrukGrense  int              `json:"forbruk_grense,omitempty"`   // datakvoten i GB per periode. 0 = ingen
	ForbrukDag     int              `json:"forbruk_dag,omitempty"`      // dagen i måneden perioden begynner (1 til 28). 0 = den 1.
	EnhetVakt      bool             `json:"enhet_vakt,omitempty"`       // se etter nye enheter hver time
	AntHver        int              `json:"ant_hver,omitempty"`         // sekunder mellom hver lesing av antennen, 0 = standard
	WifiHver       int              `json:"wifi_hver,omitempty"`        // minutter mellom hver lesing av Wi-Fi, 0 = standard
	FartTak        int              `json:"fart_tak,omitempty"`         // GB i måneden til planlagte fartstester. 0 = ikke noe tak
	VarselAv       bool             `json:"varsel_av,omitempty"`        // ikke vis varsler ved klokka i det hele tatt
	VarselKvalAv   bool             `json:"varsel_kval_av,omitempty"`   // ikke varsle om pakketap, høy ping og høy jitter
	VarselAntAv    bool             `json:"varsel_ant_av,omitempty"`    // ikke varsle om det antennen melder
	VarselMorgenAv bool             `json:"varsel_morgen_av,omitempty"` // ingen oppsummering om morgenen
	VarselNatt     bool             `json:"varsel_natt,omitempty"`      // stille mellom kl. 23 og 07, se nattstille.go
	VarselVaerAv   bool             `json:"varsel_vaer_av,omitempty"`   // ingen varsler om storm, snø og solstorm
	StromSone      string           `json:"strom_sone,omitempty"`       // prisområde for strøm, NO1 til NO5. Tom = gjett ut fra postnummeret
	StromNett      *int             `json:"strom_nett,omitempty"`       // nettleie i øre/kWh. Ikke satt = 45
	LokalAv        bool             `json:"lokal_av,omitempty"`         // ikke mål hjemmenettet (ruter og antenne)
	Lat            float64          `json:"lat,omitempty"`              // sted brukeren har valgt på kartet, avrundet til en rute på noen km. 0 = ikke valgt
	Lon            float64          `json:"lon,omitempty"`
	Port           int              `json:"port,omitempty"`
	Behold         int              `json:"behold,omitempty"`         // dager målingene lagres. 0 = standard (400)
	FartSmartAv    bool             `json:"fart_smart_av,omitempty"`  // test farten selv om noen bruker linja mye
	BatteriAv      bool             `json:"batteri_av,omitempty"`     // mål like ofte på batteri
	MinimerKlokke  bool             `json:"minimer_klokke,omitempty"` // minimerer man vinduet, forsvinner det fra oppgavelinja (Windows)
	SkjultAnt      int              `json:"skjult_ant,omitempty"`     // så mange ganger vi har sagt at programmet kjører videre ved klokka
	SkjultSist     int64            `json:"skjult_sist,omitempty"`    // og når sist (unix)
	MiniAv         bool             `json:"mini_av,omitempty"`        // ikke vis minivinduet når oversikten minimeres (Windows)
	LoggTomt       int64            `json:"logg_tomt,omitempty"`      // når brukeren sist tømte «Alt som har skjedd» (unix)
	SakLukket      map[string]int64 `json:"sak_lukket,omitempty"`     // saker brukeren har lukket selv, og når (se saker.go). Byttes ut, endres aldri
	SakSlettet     map[string]int64 `json:"sak_slettet,omitempty"`    // saker brukeren har slettet, og når. Byttes ut, endres aldri
	SakSlettTil    int64            `json:"sak_slett_til,omitempty"`  // «Slett alle»: saker som begynte til og med da, er slettet
	UndersokSendt  int64            `json:"undersok_sendt,omitempty"` // når en undersøkelse sist ble sendt (unix): høyst én i døgnet, se undersok.go
	JordaDagligAv  bool             `json:"jorda_av,omitempty"`       // ikke ta «Ping jorda rundt» av seg selv hver dag (0.9.4)
	JordaAuto      int64            `json:"jorda_auto,omitempty"`     // når den daglige runden sist startet (unix): høyst én i døgnet, se jordadaglig.go
	Hook           string           `json:"hook,omitempty"`           // lenken til Discord eller Slack. Vises og logges aldri, se hook.go
	HookPaa        bool             `json:"hook_paa,omitempty"`       // brukeren har slått den på

	MiniRute [4]int32 `json:"mini_rute,omitzero"` // hvor minivinduet lå sist: venstre, topp, høyre, bunn

	OppdVarsel OppdVarsel `json:"oppd_varsel,omitzero"` // påminnelser om ny versjon, se oppdvarsel.go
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

	huskMu   sync.Mutex // mellomlager for tunge tall oversikten spør om ofte (se iKo og langvarig)
	koMin    int64
	koSist   int
	langMin  int64
	langSist string

	mu           sync.Mutex
	cfg          Config
	maal         *Maaler
	lokal        *Lokal
	lager        *Lager
	status       Status
	sammen       json.RawMessage // sammenligning fra serveren (ferdig regnet ut der)
	sistDiagnose string          // diagnosen brukeren sist fikk se, i tilfelle den legges ved en feilmelding
	sistUndersok *undersokSak    // undersøkelsen brukeren sist fikk se: det er nøyaktig den som sendes, se undersok.go
	prisNytt     *PrisNytt
	fartNa       chan struct{}
	sendNa       chan struct{} // ber om sending med en gang
	oppdNa       chan bool
	butikkNa     chan struct{} // serveren sier at en ny versjon er godkjent i Microsoft Store (0.9.13)
	hintetNr     int           // siste versjonsnummer serveren har hintet om (bare brukt av sendeløkka)
	nettTreff    int           // sendinger på rad der serveren kjente igjen Starlink, se nettvalg.go
	installerNa  chan int      // versjonsnummeret brukeren har godkjent
	fartEndret   chan struct{} // brukeren har endret hvor ofte farten skal testes
	punkt        *Punkt        // et punkt i kommunen (fra serveren), for satellittkartet
	slettet      bool          // alt er slettet: ikke lagre innstillingene på nytt ved avslutning
	startLogg    []Hendelse    // det som skjedde før loggen var lest inn
}

// Status vises i oversikten.
type Status struct {
	Starlink   *bool         `json:"starlink"`             // nil = ikke sjekket ennå
	SistSendt  int64         `json:"sist_sendt,omitempty"` // unix
	SendFeil   string        `json:"send_feil,omitempty"`
	FartKjorer bool          `json:"fart_kjorer"`
	FartVenter string        `json:"fart_venter,omitempty"` // hvorfor en planlagt fartstest venter
	OppdTekst  string        `json:"oppd_tekst,omitempty"`
	OppdFeil   bool          `json:"oppd_feil,omitempty"`
	OppdServer bool          `json:"oppd_server,omitempty"` // feilen lå i fila fra serveren, ikke på maskinen
	NyVersjon  string        `json:"ny_versjon,omitempty"`
	NyNr       int           `json:"ny_nr,omitempty"`
	Nytt       string        `json:"nytt,omitempty"` // hva som er nytt i versjonen som venter på godkjenning
	PingMetode string        `json:"ping_metode"`
	Nett       string        `json:"nett,omitempty"`  // slik serveren har registrert nettet (sl bare når adressen er Starlink)
	Helse      []maalerHelse `json:"helse,omitempty"` // målinger som har stoppet, se helse.go
	Pop        *Pop          `json:"pop,omitempty"`   // Starlink-punktet linja går gjennom (fra serveren)
}

func tilfeldigHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func nyApp(dir string) (*App, error) {
	a := &App{dir: dir, port: standardPort, token: tilfeldigHex(16), fartNa: make(chan struct{}, 1), sendNa: make(chan struct{}, 1), oppdNa: make(chan bool, 1), butikkNa: make(chan struct{}, 1), installerNa: make(chan int, 1), fartEndret: make(chan struct{}, 1)}
	a.cfg = Config{FartHver: fartTre, AutoOppdater: true}
	if c, ok := lesInnstillinger(dir); ok {
		a.cfg = c
	}
	if len(a.cfg.ID) == 32 && a.cfg.NokkelK != "" {
		err := a.aapneNokkelen()
		if errors.Is(err, errNokkelBorte) {
			log.Println("Nøkkelen kunne ikke åpnes på denne maskinen. Enheten får en ny ID.")
			a.cfg.ID, a.cfg.NokkelK = "", ""
			a.startLogg = append(a.startLogg, Hendelse{T: time.Now().Unix(), Gruppe: "program", Tittel: "Programmet fikk en ny enhets-ID", Tekst: "Nøkkelen hører til en annen maskin eller brukerkonto og kunne ikke åpnes. Målingene her er beholdt. Det som er delt fra før, ligger under den gamle ID-en."})
		} else if err != nil {
			log.Println("Nøkkellageret svarte ikke. Ingenting sendes før det gjør det:", err)
		}
	}
	if len(a.cfg.ID) != 32 || a.cfg.NokkelK == "" && len(a.cfg.Nokkel) != 64 {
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
	paaKort.Store(erMinnekort(dir))
	a.lager = nyttLager(dir)
	a.lager.settBehold(a.cfg.Behold)
	a.lager.ryddTrygt()
	merkene.last(merkeFil(dir))
	manifestFil = filepath.Join(dir, "manifest-sett.txt")
	a.maal = nyMaaler(a.lager)
	a.lokal = &Lokal{vedBrudd: a.lager.merkFraAntennen, vedLogg: hendelser.fraStarlink, vedAntenne: a.settAntenne}
	antenner.last(dir)
	a.cfg.settIntervall()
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
		if batteriSpar.Load() {
			return max(a.cfg.PingHver, batteriPing)
		}
		return a.cfg.PingHver
	}
	a.maal.reserve = a.ikkeStarlinkNaa
	a.maal.slNede = a.reserveNede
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

// lagre skriver innstillingene. Feilen betyr at de ikke kom på disken, så den som endrer et valg, må si fra.
func (a *App) lagre() error {
	lagreLaas.Lock()
	defer lagreLaas.Unlock()
	a.mu.Lock()
	if a.slettet {
		a.mu.Unlock()
		return nil
	}
	c := a.cfg
	if c.NokkelK != "" {
		c.Nokkel = "" // ligger i nøkkellageret, aldri i klartekst på disken
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	a.mu.Unlock()
	p := filepath.Join(a.dir, "innstillinger.json")
	if err := skrivTrygt(p, b); err != nil {
		log.Println("Innstillingene ble ikke lagret:", err)
		return err
	}
	skrivTrygt(p+".bak", b)
	return nil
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
	settMetode := func(metode string) {
		a.mu.Lock()
		a.status.PingMetode = metode
		a.mu.Unlock()
	}
	metode := a.maal.velgMetode()
	settMetode(metode)
	a.maal.vedMetode = settMetode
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
			return a.lesAntennen()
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
	a.start087()
	go a.innsiktLokke(ctx)
	go a.hookLokke(ctx)
	fullFart()
	go a.batteriLokke(ctx)
	go a.helseLokke(ctx)
	go a.jordaDagligLokke(ctx)
	go func() { // etter en time, når den forrige programfila også er ryddet bort (se oppdaterLokke)
		select {
		case <-ctx.Done():
		case <-time.After(time.Hour + time.Minute):
			a.skjulNokkelen()
		}
	}()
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

// stansTekst sier hvorfor det ikke måles akkurat nå, til ikonet. Tom når målingene går som de skal.
func (a *App) stansTekst() string {
	switch {
	case maalPause.Load():
		return "Målingene står på pause"
	case a.maal.utenNett.Load():
		return "Maskinen er uten nett"
	}
	return ""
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
	ut := strings.Replace(fmt.Sprintf("Oppe i dag: %.2f %%", ned2(oppetidPst(o, float64(len(mm)*60)))), ".", ",", 1)
	for _, b := range slices.Backward(a.lager.alleBrudd(naa.Unix() - 7*86400)) {
		if !b.Plan {
			return ut + "\nSiste brudd: " + time.Unix(b.S, 0).Format("02.01. 15:04")
		}
	}
	return ut
}
