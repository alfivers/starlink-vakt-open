package main

// Hjemmenettet: ruteren og selve Starlink-antennen.
//
// Ruteren pinges hvert 2. sekund med den samme innebygde pingen som resten. Svarer ruteren mens
// internett er borte, ligger feilen utenfor huset. Svarer ikke ruteren heller, ligger den i hjemmenettet
// (Wi-Fi, kabel eller ruter).
//
// Antennen har et eget lokalt grensesnitt på den faste adressen 192.168.100.1 (gRPC, uten innlogging).
// Programmet stiller tre faste spørsmål som kun leser: status («get_status») hvert 10. sekund, og
// historikk og hindringskart hvert 5. minutt (se antenne.go). Det sender aldri kommandoer som
// omstart, parkering eller innstillinger. Svarene tolkes for hånd (protobuf), med grenser på alt.
// Posisjonen leses ikke ut. ID-en til antennen brukes bare til et lokalt avtrykk (se antenner.go) og lagres ikke.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	dishIP        = "192.168.100.1" // fast adresse på alle Starlink-antenner. Kan ikke endres av brukeren
	lokalHver     = 2 * time.Second
	lokalBehold   = 20 * 60 // sekunder med prøver i minnet
	ruterTimeout  = time.Second
	dishTimeout   = 1500 * time.Millisecond
	dishMaksSvar  = 256 << 10
	standardRuter = "192.168.1.1" // Starlink-ruterens vanlige adresse, prøves hvis ingen annen finnes
)

// DishStatus er det programmet leser fra antennen.
type DishStatus struct {
	Tid        int64    `json:"tid"`
	Hw         string   `json:"hw,omitempty"`       // maskinvareversjon (f.eks. rev4_prod3)
	Sw         string   `json:"sw,omitempty"`       // programvareversjon
	Oppe       uint64   `json:"oppe,omitempty"`     // sekunder siden antennen startet
	PopPing    float32  `json:"pop_ping,omitempty"` // antennens egen ping til Starlink-punktet, ms
	PopTap     float32  `json:"pop_tap"`            // andel tapte pinger til Starlink-punktet, prosent
	Ned        float32  `json:"ned,omitempty"`      // trafikk akkurat nå, Mbit/s
	Opp        float32  `json:"opp,omitempty"`      // trafikk akkurat nå, Mbit/s
	Hindring   float32  `json:"hindring"`           // andel av tiden sikten er hindret, prosent
	HindretNaa bool     `json:"hindret_naa"`        // sikten er hindret akkurat nå
	Aarsak     string   `json:"aarsak,omitempty"`   // antennens egen årsak til pågående brudd (f.eks. OBSTRUCTED)
	Varsler    []string `json:"varsler,omitempty"`  // varsler antennen selv melder
	Sperre     string   `json:"sperre,omitempty"`   // hvis abonnementet er sperret (f.eks. NO_ACTIVE_ACCOUNT)

	// Nyere felt (se antenne.go). Tomme når antennen ikke oppgir dem. Ingen av dem sendes fra maskinen.
	Signal       float32      `json:"signal,omitempty"`        // antennens eget mål på signalet, 0 til 100
	SignalOk     bool         `json:"signal_ok,omitempty"`     // signalet er over støygulvet
	SignalLavt   bool         `json:"signal_lavt,omitempty"`   // signalet har vært lavt lenge
	Kabel        int          `json:"kabel,omitempty"`         // farten på kabelen til ruteren, Mbit/s
	Oppstart     string       `json:"oppstart,omitempty"`      // hvorfor antennen sist startet
	Oppd         string       `json:"oppd,omitempty"`          // programvareoppdatering som pågår
	OppdPst      float32      `json:"oppd_pst,omitempty"`      // hvor langt den er kommet, prosent
	OppdOmstart  int64        `json:"oppd_omstart,omitempty"`  // planlagt omstart, unix
	StrupNed     string       `json:"strup_ned,omitempty"`     // hvorfor farten ned er begrenset
	StrupOpp     string       `json:"strup_opp,omitempty"`     // hvorfor farten opp er begrenset
	HindrSek     float32      `json:"hindr_sek,omitempty"`     // typisk lengde på en hindring, sekunder
	HindrMellom  float32      `json:"hindr_mellom,omitempty"`  // typisk tid mellom hindringene, sekunder
	HindrMaalt   float32      `json:"hindr_maalt,omitempty"`   // hvor lenge antennen har målt sikten, sekunder
	Retning      bool         `json:"retning,omitempty"`       // retningen under er kjent
	Asimut       float32      `json:"asimut,omitempty"`        // kompassretning, grader
	Hoyde        float32      `json:"hoyde,omitempty"`         // vinkel over horisonten, grader
	OnsketAsimut float32      `json:"onsket_asimut,omitempty"` // retningen antennen helst vil ha
	OnsketHoyde  float32      `json:"onsket_hoyde,omitempty"`
	Helning      float32      `json:"helning,omitempty"`
	GpsOk        bool         `json:"gps_ok,omitempty"`
	GpsSat       int          `json:"gps_sat,omitempty"`
	Smelting     string       `json:"smelting,omitempty"`  // snøsmelting: auto, paa, av
	Stromspar    bool         `json:"stromspar,omitempty"` // strømsparing om natta er slått på
	Batteri      *DishBatteri `json:"batteri,omitempty"`
	Luke         float32      `json:"luke,omitempty"` // sekunder til første ledige sendeluke

	// 0.8.7: når antennen oppdaterer seg selv, og strøm til hver del. Bare noen modeller oppgir det.
	OppdKl   int     `json:"oppd_kl,omitempty"`   // timen antennen er satt til å starte på nytt, 1 til 23
	OppdVent bool    `json:"oppd_vent,omitempty"` // eieren har valgt å vente tre dager med oppdateringer
	WattAnt  float32 `json:"watt_ant,omitempty"`
	WattRut  float32 `json:"watt_rut,omitempty"`

	Trykk string `json:"-"` // avtrykket av antennen, se antenner.go. Forlater aldri maskinen

	// Selvsjekken (0.8.6)
	Land    string     `json:"land,omitempty"`    // landkoden antennen er satt opp med
	Api     int        `json:"api,omitempty"`     // versjonen av grensesnittet i antennen
	Starter int        `json:"starter,omitempty"` // hvor mange ganger antennen har startet
	Klar    *DishKlar  `json:"klar,omitempty"`    // hvilke deler antennen melder klare
	Start   *DishStart `json:"start,omitempty"`   // sekunder fra oppstart til hvert steg var klart
}

var dishAarsaker = map[uint64]string{0: "UNKNOWN", 1: "BOOTING", 2: "STOWED", 3: "THERMAL_SHUTDOWN", 4: "NO_SCHEDULE", 5: "NO_SATS",
	6: "OBSTRUCTED", 7: "NO_DOWNLINK", 8: "NO_PINGS", 9: "ACTUATOR_ACTIVITY", 10: "CABLE_TEST", 11: "SLEEPING", 13: "SKY_SEARCH", 14: "INHIBIT_RF"}

// aarsakGruppe oversetter antennens årsak til en av gruppene som lagres og deles.
func aarsakGruppe(a string) string {
	switch a {
	case "OBSTRUCTED":
		return "hindring"
	case "NO_SCHEDULE", "NO_SATS", "NO_DOWNLINK", "NO_PINGS", "SKY_SEARCH":
		return "nett"
	case "BOOTING", "STOWED", "THERMAL_SHUTDOWN", "ACTUATOR_ACTIVITY", "CABLE_TEST", "SLEEPING", "INHIBIT_RF":
		return "antenne"
	}
	return ""
}

var dishVarsler = map[int]string{1: "motors_stuck", 2: "thermal_shutdown", 3: "thermal_throttle", 4: "unexpected_location", 5: "mast_not_near_vertical",
	6: "slow_ethernet_speeds", 8: "install_pending", 9: "is_heating", 10: "power_supply_thermal_throttle", 11: "is_power_save_idle",
	16: "low_motor_current", 17: "lower_signal_than_predicted", 18: "slow_ethernet_speeds_100", 19: "obstruction_map_reset",
	20: "dish_water_detected", 21: "router_water_detected", 22: "upsu_router_port_slow", 23: "no_ethernet_link"}

var dishSperrer = map[uint64]string{2: "NO_ACTIVE_ACCOUNT", 3: "TOO_FAR_FROM_SERVICE_ADDRESS", 4: "IN_OCEAN", 6: "BLOCKED_COUNTRY", 7: "DATA_OVERAGE_SANDBOX_POLICY",
	8: "CELL_IS_DISABLED", 10: "ROAM_RESTRICTED", 11: "UNKNOWN_LOCATION", 12: "ACCOUNT_DISABLED", 13: "UNSUPPORTED_VERSION", 14: "MOVING_TOO_FAST_FOR_POLICY",
	16: "BLOCKED_AREA", 17: "OUTSIDE_HOME_REGION"}

// ---------- protobuf, lest for hånd ----------

// pbLes går gjennom feltene i en melding. Returnerer false hvis meldingen er ødelagt.
// wt 0: v er tallet. wt 1/5: v er de rå bitene. wt 2: d er innholdet.
func pbLes(b []byte, f func(nr int, wt int, v uint64, d []byte)) bool {
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 || tag>>3 == 0 || tag>>3 > 1<<28 {
			return false
		}
		b = b[n:]
		nr, wt := int(tag>>3), int(tag&7)
		switch wt {
		case 0:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return false
			}
			b = b[n:]
			f(nr, wt, v, nil)
		case 1:
			if len(b) < 8 {
				return false
			}
			f(nr, wt, binary.LittleEndian.Uint64(b), nil)
			b = b[8:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || l > uint64(len(b)-n) {
				return false
			}
			f(nr, wt, 0, b[n:n+int(l)])
			b = b[n+int(l):]
		case 5:
			if len(b) < 4 {
				return false
			}
			f(nr, wt, uint64(binary.LittleEndian.Uint32(b)), nil)
			b = b[4:]
		default:
			return false // grupper (wt 3 og 4) brukes ikke
		}
	}
	return true
}

// pbFloat gir et desimaltall fra et felt av typen float (eller double, om Starlink skulle bytte), og 0 for alt som ikke er et vanlig tall.
func pbFloat(wt int, v uint64, lo, hi float64) float32 {
	var x float64
	switch wt {
	case 5:
		x = float64(math.Float32frombits(uint32(v)))
	case 1:
		x = math.Float64frombits(v)
	default:
		return 0
	}
	if math.IsNaN(x) || math.IsInf(x, 0) || x < lo {
		return 0
	}
	if x > hi {
		x = hi
	}
	return float32(x)
}

// renTekst slipper bare gjennom ufarlige tegn fra antennen (versjonsnavn), høyst 40.
func renTekst(d []byte) string {
	var ut []byte
	for _, c := range d {
		if len(ut) >= 40 {
			break
		}
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-' {
			ut = append(ut, c)
		}
	}
	return string(ut)
}

// tolkDishSvar leser svaret på get_status. ok er false hvis det ikke er et statussvar fra en antenne.
func tolkDishSvar(b []byte) (s DishStatus, ok bool) {
	var status []byte
	if !pbLes(b, func(nr, wt int, v uint64, d []byte) {
		if nr == 2004 && wt == 2 { // Response.dish_get_status
			status = d
		} else if nr == 3 && wt == 0 && v < 1e6 {
			s.Api = int(v)
		}
	}) || status == nil {
		return s, false
	}
	r1 := func(x float32) float32 { return float32(math.Round(float64(x)*10) / 10) }
	heltOK := pbLes(status, func(nr, wt int, v uint64, d []byte) {
		switch nr {
		case 1: // device_info. Felt 1 er ID-en (serienummeret): bare avtrykket tas vare på, se antenner.go
			if wt == 2 {
				pbLes(d, func(nr, wt int, v uint64, d []byte) {
					if nr == 8 && wt == 0 && v < 1e6 {
						s.Starter = int(v)
					}
					if wt != 2 {
						return
					}
					if nr == 1 {
						s.Trykk = antennetrykk(d)
					} else if nr == 2 {
						s.Hw = renTekst(d)
					} else if nr == 3 {
						s.Sw = renTekst(d)
					} else if nr == 4 && len(d) == 2 {
						s.Land = renTekst(d)
					} else if nr == 1001 {
						s.Oppstart = tolkOppstart(d)
					}
				})
			}
		case 2: // device_state
			if wt == 2 {
				pbLes(d, func(nr, wt int, v uint64, d []byte) {
					if nr == 1 && wt == 0 && v < 1<<40 {
						s.Oppe = v
					}
				})
			}
		case 1003:
			s.PopTap = r1(pbFloat(wt, v, 0, 1) * 100)
		case 1004: // obstruction_stats
			if wt == 2 {
				var varer, mellom float32
				var gyldig bool
				pbLes(d, func(nr, wt int, v uint64, d []byte) {
					if nr == 1 {
						s.Hindring = float32(math.Round(float64(pbFloat(wt, v, 0, 1))*10000) / 100)
					} else if nr == 5 && wt == 0 {
						s.HindretNaa = v != 0
					} else if nr == 4 {
						s.HindrMaalt = pbFloat(wt, v, 0, 1e7)
					} else if nr == 6 {
						varer = r1(pbFloat(wt, v, 0, 3600))
					} else if nr == 7 {
						mellom = float32(math.Round(float64(pbFloat(wt, v, 0, 1e6))))
					} else if nr == 8 && wt == 0 {
						gyldig = v != 0
					}
				})
				if gyldig {
					s.HindrSek, s.HindrMellom = varer, mellom
				}
			}
		case 1005: // alerts: bare sanne verdier sendes
			if wt == 2 {
				pbLes(d, func(nr, wt int, v uint64, d []byte) {
					if navn, finnes := dishVarsler[nr]; finnes && wt == 0 && v != 0 && len(s.Varsler) < 20 {
						s.Varsler = append(s.Varsler, navn)
					}
				})
			}
		case 1007:
			s.Ned = r1(pbFloat(wt, v, 0, 1e10) / 1e6)
		case 1008:
			s.Opp = r1(pbFloat(wt, v, 0, 1e10) / 1e6)
		case 1009:
			s.PopPing = r1(pbFloat(wt, v, 0, 10000))
		case 1014: // outage: finnes bare mens antennen selv mener linja er nede
			if wt == 2 {
				s.Aarsak = "UNKNOWN"
				pbLes(d, func(nr, wt int, v uint64, d []byte) {
					if nr == 1 && wt == 0 {
						if navn, finnes := dishAarsaker[v]; finnes {
							s.Aarsak = navn
						}
					}
				})
			}
		case 1024:
			if wt == 0 {
				s.Sperre = dishSperrer[v]
			}
		default:
			tolkEkstra(&s, nr, wt, v, d)
		}
	})
	sort.Strings(s.Varsler)
	return s, heltOK
}

// ---------- spørringen mot antennen ----------

// Ingen mellomtjener (proxy), ingen videresending, bare den faste adressen.
var dishKlient = func() *http.Client {
	var p http.Protocols
	p.SetUnencryptedHTTP2(true) // gRPC går over HTTP/2 uten kryptering på lokalnettet
	return &http.Client{
		Timeout:       dishTimeout,
		Transport:     &http.Transport{Proxy: nil, Protocols: &p, MaxIdleConns: 1, IdleConnTimeout: 30 * time.Second, DisableCompression: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}()

// Reserve: samme spørsmål som gRPC-web over vanlig HTTP på port 9201.
var dishKlientWeb = &http.Client{
	Timeout:       dishTimeout,
	Transport:     &http.Transport{Proxy: nil, MaxIdleConns: 1, IdleConnTimeout: 30 * time.Second, DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// dishSporsmal er Request{get_status: {}} pakket som én gRPC-melding: flagg 0, lengde 3, felt 1004 (tomt).
// Programmet sender bare dette og de to spørsmålene i antenne.go til antennen.
var dishSporsmal = []byte{0, 0, 0, 0, 3, 0xE2, 0x3E, 0x00}

func hentDish(ctx context.Context, web bool) (DishStatus, error) {
	b, err := spoerDish(ctx, web, dishSporsmal)
	if err != nil {
		return DishStatus{}, err
	}
	s, ok := tolkDishSvar(b)
	if !ok {
		return s, errors.New("svaret var ikke en status fra en Starlink-antenne")
	}
	s.Tid = time.Now().Unix()
	return s, nil
}

// errDishNekter: antennen svarer, men gir ikke fra seg tallene. Det skjer hvis Starlink stenger for lesing i en ny programvare.
var errDishNekter = errors.New("antennen svarer, men gir ikke fra seg tallene")

// spoerDish sender ett av de faste spørsmålene og gir tilbake svaret uten gRPC-rammen.
func spoerDish(ctx context.Context, web bool, sporsmal []byte) ([]byte, error) {
	var s []byte
	adr, typ, kl := "http://"+dishIP+":9200/SpaceX.API.Device.Device/Handle", "application/grpc", dishKlient
	if web {
		adr, typ, kl = "http://"+dishIP+":9201/SpaceX.API.Device.Device/Handle", "application/grpc-web+proto", dishKlientWeb
	}
	req, err := http.NewRequestWithContext(ctx, "POST", adr, bytes.NewReader(sporsmal))
	if err != nil {
		return s, err
	}
	req.Header.Set("Content-Type", typ)
	if web {
		req.Header.Set("X-Grpc-Web", "1")
	} else {
		req.Header.Set("TE", "trailers")
	}
	res, err := kl.Do(req)
	if err != nil {
		return s, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return s, errDishNekter
	}
	if k := res.Header.Get("Grpc-Status"); k == "7" || k == "12" || k == "16" { // ikke lov, finnes ikke, ikke logget inn: et svar uten innhold
		return s, errDishNekter
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, dishMaksSvar))
	if len(b) < 5 || b[0]&0x81 != 0 { // første ramme må være en vanlig, ukomprimert melding
		if err == nil {
			err = errors.New("uventet svar fra antennen")
		}
		return s, err
	}
	l := int(binary.BigEndian.Uint32(b[1:5]))
	if l <= 0 || l > len(b)-5 {
		return s, errors.New("avkortet svar fra antennen")
	}
	return b[5 : 5+l], nil
}

// ---------- prøver og årsak ----------

type ruterProeve struct {
	t  int64
	ms float32 // 0 = ikke svar
}

type dishProeve struct {
	t      int64
	aarsak string // antennens årsak til brudd, tom = ingen
	hindr  bool
	pping  float32
	ptap   float32
	andel  float32
	ned    float32 // trafikk for hele huset, Mbit/s
	opp    float32
}

// LokalStatus vises i oversikten. Ingenting av dette sendes som det er.
type LokalStatus struct {
	Paa        bool        `json:"paa"`
	Ruter      string      `json:"ruter,omitempty"`       // adressen som pinges
	RuterKilde string      `json:"ruter_kilde,omitempty"` // valgt, funnet eller standard
	RuterMs    float32     `json:"ruter_ms"`              // siste svartid, 0 = ikke svar
	RuterTid   int64       `json:"ruter_tid,omitempty"`
	RuterMaate string      `json:"ruter_maate,omitempty"` // hvordan ruteren måles når den ikke svarer på ping (rutersvar.go)
	Dish       *DishStatus `json:"dish,omitempty"`
	DishFeil   string      `json:"dish_feil,omitempty"`
	DishKjent  bool        `json:"dish_kjent,omitempty"`  // antennen har svart på denne maskinen før
	DishNekter bool        `json:"dish_nekter,omitempty"` // antennen svarer, men gir ikke fra seg tallene
	Hist       *DishHist   `json:"hist,omitempty"`        // antennens bruddlogg og strømforbruk
	Vei        []Ledd      `json:"vei,omitempty"`         // leddene på veien ut, i rekkefølge
	Wifi       *Wifi       `json:"wifi,omitempty"`        // trådløs forbindelse, nil på kabel
	Srut       *Srut       `json:"srut,omitempty"`        // tallene fra Starlink-ruteren, nil uten en slik
}

type Lokal struct {
	vedBrudd   func([]DishBrudd) // får antennens bruddlogg hver gang den er lest
	vedLogg    func([]UXHendelse)
	vedAntenne func(trykk string, na int64) // får avtrykket av antennen etter hver avlesning
	srut       *Srut
	mu         sync.Mutex
	ruter      net.IP
	ruterKilde string
	rp         []ruterProeve
	rsvar      ruterSvar
	dp         []dishProeve
	dish       *DishStatus
	dishFeil   string
	dishNekter bool
	hist       *DishHist
	himmel     *Himmel
	paa        bool
	vei        []Ledd
	wifi       *Wifi
	tilkobling string // kabel eller wifi hvis brukeren har valgt selv. Tom = finn selv
	web        bool   // antennen svarer på den andre porten
}

// ruterAdresse godtar bare en privat IPv4-adresse (hjemmenett), så programmet aldri kan brukes til
// å pinge vilkårlige adresser på internett.
func ruterAdresse(s string) net.IP {
	ip := net.ParseIP(s).To4()
	if ip == nil || !ip.IsPrivate() {
		return nil
	}
	return ip
}

// kildeStarlink: maskinen står rett på antennen (bypass uten egen ruter), og default gateway er hos Starlink.
const kildeStarlink = "starlink"

// deltAdresse sier om adressen er i 100.64.0.0/10, som Starlink bruker mellom antennen og internett (CGNAT).
func deltAdresse(ip net.IP) bool {
	v4 := ip.To4()
	return v4 != nil && v4[0] == 100 && v4[1]&0xC0 == 64
}

// finnRuter velger adressen. Ruteren er alltid maskinens default gateway, også med Starlink-ruteren i bypass. Den
// lagrede adressen er fra da programmet ble satt opp og kan være gammel, så den brukes bare når ingen gateway finnes.
func finnRuter(valgt string, p pinger) (net.IP, string) {
	return velgRuter(standardGateway(), valgt, p)
}

func velgRuter(gw net.IP, valgt string, p pinger) (net.IP, string) {
	if gw != nil {
		if ip := ruterAdresse(gw.String()); ip != nil && ip.String() != dishIP {
			return ip, "funnet"
		}
		if deltAdresse(gw) {
			return gw.To4(), kildeStarlink
		}
	}
	if ip := ruterAdresse(valgt); ip != nil {
		return ip, "valgt"
	}
	if ip := ruterAdresse(standardRuter); ip != nil {
		if _, err := pingLokal(p, ip, 1); err == nil {
			return ip, "standard"
		}
	}
	return nil, ""
}

// pingLokal pinger en adresse på hjemmenettet. Er vanlig ping ikke tillatt på maskinen, måles tiden til
// en tilkobling i stedet. Et «avvist» svar teller også: da er det noen hjemme på adressen.
func pingLokal(p pinger, ip net.IP, seq uint16) (time.Duration, error) {
	if _, erTCP := p.(tcpPinger); !erTCP && p != nil {
		return p.ping(ip, seq, ruterTimeout)
	}
	// Port 80 er ruterens egen innstillingsside. Det sendes ingenting, forbindelsen bare åpnes og lukkes.
	t0 := time.Now()
	c, err := net.DialTimeout("tcp4", net.JoinHostPort(ip.String(), "80"), ruterTimeout)
	if err == nil {
		c.Close()
		return time.Since(t0), nil
	}
	if errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(err.Error(), "refused") {
		return time.Since(t0), nil
	}
	return 0, err
}

// tempo gir pingtakten brukeren har valgt, og om det akkurat nå mangler svar (da måles det tett).
func (l *Lokal) kjor(ctx context.Context, p pinger, valgt func() (adresse string, paa bool), tempo func() (hver int, hurtig bool), harAntenne func() bool) {
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		l.srutLokke(ctx, func() (string, bool) {
			a, paa := valgt()
			return a, paa && harAntenne()
		})
	}()
	go func() { defer wg.Done(); l.ruterLokke(ctx, p, valgt, tempo) }()
	go func() { defer wg.Done(); l.veiLokke(ctx, p, valgt, tempo, harAntenne) }()
	go func() {
		defer wg.Done()
		// På andre nett enn Starlink finnes ingen antenne å lese, så den løkken står stille.
		l.dishLokke(ctx, func() (string, bool) {
			a, paa := valgt()
			return a, paa && harAntenne()
		}, tempo)
	}()
	wg.Wait()
}

func (l *Lokal) ruterLokke(ctx context.Context, p pinger, valgt func() (string, bool), tempo func() (int, bool)) {
	// Ruteren pinges 660 ms etter hele sekundet, så den aldri går samtidig med de andre pingene.
	// Tidspunktet regnes ut fra klokka for hver runde, så rekkefølgen holder seg også etter dvale og klokkejustering.
	var seq uint16
	var ip net.IP
	var forrigeValg, egen string
	sistFunnet := time.Time{}
	for {
		if !ventTilFase(ctx, fasePingRuter, time.Second) {
			return
		}
		sek := time.Now().Unix()
		adr, paa := valgt()
		l.mu.Lock()
		l.paa = paa
		l.mu.Unlock()
		if !paa {
			ip, sistFunnet = nil, time.Time{} // let på nytt med en gang målingen slås på igjen
			l.settRuter(nil, "")
			continue
		}
		if maalPause.Load() {
			continue
		}
		if e := egenAdr(); e != egen { // et annet nett: ruteren herfra er kanskje en annen
			egen, ip, sistFunnet = e, nil, time.Time{}
		}
		if ip == nil && time.Since(sistFunnet) > time.Minute || adr != forrigeValg || time.Since(sistFunnet) > 10*time.Minute {
			var kilde string
			ip, kilde = finnRuter(adr, p)
			forrigeValg, sistFunnet = adr, time.Now()
			l.settRuter(ip, kilde)
		}
		if ip == nil {
			continue
		}
		// Samme takt som pingene ut på internett. Mangler det svar der, pinges ruteren annethvert sekund.
		if hver, hurtig := tempo(); !ruterTur(sek, hver, hurtig) {
			continue
		}
		seq++
		_, mangler := tempo()
		d, svarte, maalt := l.maalRuter(p, ip, seq+0x4000, !mangler)
		if !maalt {
			continue
		}
		pr := ruterProeve{t: time.Now().Unix()}
		if svarte {
			pr.ms = float32(math.Max(d.Seconds()*1000, 0.01))
		}
		levende.legg(levRut, pr.t, pr.ms)
		l.mu.Lock()
		l.rp = append(l.rp, pr)
		if len(l.rp) > lokalBehold {
			l.rp = append([]ruterProeve(nil), l.rp[len(l.rp)-lokalBehold/2:]...)
		}
		l.mu.Unlock()
	}
}

// ruterTur sier om ruteren pinges av den vanlige målingen i dette sekundet: i samme takt som pingene ut på
// internett, og annethvert sekund når det mangler svar der. Den tette målingen bruker samme regel for å stå over.
func ruterTur(sek int64, hver int, hurtig bool) bool {
	if hurtig {
		return sek%2 == 0
	}
	return sek%int64(max(hver, 1)) == 0
}

func (l *Lokal) settRuter(ip net.IP, kilde string) {
	l.mu.Lock()
	if !ip.Equal(l.ruter) {
		l.rp, l.rsvar = nil, ruterSvar{} // ny adresse: gamle prøver gjelder ikke
	}
	l.ruter, l.ruterKilde = ip, kilde
	l.mu.Unlock()
}

func (l *Lokal) settTilkobling(valg string) {
	l.mu.Lock()
	l.tilkobling = valg
	l.mu.Unlock()
}

func (l *Lokal) dishLokke(ctx context.Context, valgt func() (string, bool), tempo func() (int, bool)) {
	web, trykk := false, antenner.naa() // antennen fra sist: maskinen kan være slått på et annet sted enn der den ble slått av
	feilRad := 0
	vent := lokalHver
	nesteHist := time.Now().Add(20 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(vent):
		}
		if _, paa := valgt(); !paa {
			l.mu.Lock()
			l.dish, l.dishFeil, l.dp, l.hist, l.himmel = nil, "", nil, nil, nil
			l.mu.Unlock()
			vent = 10 * time.Second
			continue
		}
		if maalPause.Load() {
			vent = 5 * time.Second
			continue
		}
		s, err := hentDish(ctx, web)
		if err != nil {
			feilRad++
			if feilRad == 3 {
				log.Println("Antennen svarer ikke:", kortFeil(err))
			}
			if feilRad%3 == 0 {
				web = !web // prøv den andre porten
			}
			l.mu.Lock()
			if feilRad >= 3 {
				l.dish = nil
				l.dishFeil = "Fant ikke antennen på " + dishIP
				if l.dishNekter = errors.Is(err, errDishNekter); l.dishNekter {
					l.dishFeil = "Antennen svarer, men gir ikke fra seg tallene"
				}
			}
			l.mu.Unlock()
			// Finnes ikke antennen (annen ruter uten rute dit, eller ikke Starlink), spørres det sjelden.
			// Har antennen svart på denne maskinen før, er den trolig snart tilbake (VPN, nettbytte): da prøves det oftere.
			if feilRad > 30 && !antenneKjent() {
				vent = 5 * time.Minute
			} else if feilRad > 6 {
				vent = 30 * time.Second
			} else {
				vent = lokalHver
			}
			continue
		}
		if feilRad >= 3 {
			log.Println("Antennen svarer igjen.")
		}
		feilRad = 0
		// Antennen leses hvert 10. sekund (sjeldnere hvis brukeren har valgt det), og annethvert sekund når det mangler svar.
		if hver, hurtig := tempo(); hurtig {
			vent = lokalHver
		} else {
			vent = time.Duration(dishHver(int(antHver.Load()), hver)) * time.Second
		}
		levende.fraStatus(s)
		if s.Trykk != "" && trykk != "" && s.Trykk != trykk { // en annen antenne: ikke bland tallene med den forrige
			forbruket.nyAntenne()
			l.mu.Lock()
			l.dp, l.hist, l.himmel = nil, nil, nil
			l.mu.Unlock()
			nesteHist = time.Now()
		}
		if s.Trykk != "" {
			trykk = s.Trykk
		}
		if l.vedAntenne != nil {
			l.vedAntenne(s.Trykk, s.Tid)
		}
		l.mu.Lock()
		l.dish, l.dishFeil, l.dishNekter, l.web = &s, "", false, web
		l.dp = append(l.dp, dishProeve{t: s.Tid, aarsak: s.Aarsak, hindr: s.HindretNaa, pping: s.PopPing, ptap: s.PopTap, andel: s.Hindring, ned: s.Ned, opp: s.Opp})
		if len(l.dp) > lokalBehold {
			l.dp = append([]dishProeve(nil), l.dp[len(l.dp)-lokalBehold/2:]...)
		}
		l.mu.Unlock()
		if time.Now().After(nesteHist) { // bruddlogg, strøm og hindringskart: hentes sjelden
			nesteHist = time.Now().Add(histHver)
			l.hentHistorikk(ctx, web)
		}
	}
}

func (l *Lokal) status() LokalStatus {
	l.mu.Lock()
	spoer := l.tilkobling == "" && l.wifi != nil
	l.mu.Unlock()
	kabel := spoer && gaarPaaKabel() // kan starte et annet program på Mac: aldri med låsen holdt
	l.mu.Lock()
	defer l.mu.Unlock()
	s := LokalStatus{Paa: l.paa, RuterKilde: l.ruterKilde, RuterMaate: l.rsvar.maate, DishFeil: l.dishFeil, DishNekter: l.dishFeil != "" && l.dishNekter, DishKjent: l.dishFeil != "" && antenneKjent()}
	if l.ruter != nil {
		s.Ruter = l.ruter.String()
	}
	if n := len(l.rp); n > 0 {
		s.RuterMs, s.RuterTid = l.rp[n-1].ms, l.rp[n-1].t
	}
	if l.dish != nil {
		d := *l.dish
		s.Dish = &d
		if l.hist != nil {
			h := *l.hist
			h.Brudd = append([]DishBrudd(nil), h.Brudd...)
			s.Hist = &h
		}
	}
	if l.srut != nil {
		r := *l.srut
		s.Srut = &r
	}
	s.Vei = append([]Ledd(nil), l.vei...)
	if len(s.Vei) > 0 && s.Vei[0].Adr == s.Ruter { // første ledd er ruteren, som måles i ruterLokke
		s.Vei[0].Ms, s.Vei[0].Tid, s.Vei[0].Sett = s.RuterMs, s.RuterTid, true
		var h []float32
		for _, p := range l.rp[max(0, len(l.rp)-leddHistorikk):] {
			h = append(h, p.ms)
		}
		s.Vei[0].Tap, s.Vei[0].Jit, s.Vei[0].N = leddTall(h)
	}
	lest := l.wifi
	if l.tilkobling == "" && kabel {
		lest = nil // trafikken går i kabelen, så Wi-Fi-signalet er uten betydning
	}
	if v := medTilkobling(l.tilkobling, lest); v != nil {
		w := *v
		s.Wifi = &w
	}
	return s
}

// aarsak forklarer et brudd mellom to tidspunkter. k er gruppen som lagres:
//
//	hindring, nett, antenne: antennen har selv sagt hvorfor
//	lokal: ruteren svarte heller ikke, altså hjemmenettet
//	ute:   ruteren svarte hele tiden, så feilen ligger etter den
//	tom:   vet ikke
//
// kd er antennens egen kode (f.eks. OBSTRUCTED) når den finnes.
func (l *Lokal) aarsak(fra, til int64) (k, kd string) {
	if l == nil {
		return "", ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	teller := map[string]int{}
	hindret := 0
	for _, p := range l.dp {
		if p.t < fra-3 || p.t > til+2 {
			continue
		}
		if p.aarsak != "" && p.aarsak != "UNKNOWN" {
			teller[p.aarsak]++
		} else if p.hindr {
			hindret++
		}
	}
	best, bestN := "", 0
	for a, n := range teller {
		if n > bestN || n == bestN && a < best {
			best, bestN = a, n
		}
	}
	if g := aarsakGruppe(best); g != "" {
		return g, best
	}
	if hindret > 0 {
		return "hindring", "OBSTRUCTED"
	}
	n, tapt := 0, 0
	for _, p := range l.rp {
		if p.t < fra-1 || p.t > til {
			continue
		}
		n++
		if p.ms == 0 {
			tapt++
		}
	}
	switch {
	case n == 0, n == 1 && tapt == 1: // ett tapt svar fra ruteren er ikke nok til å gi hjemmenettet skylda
		return "", ""
	case tapt*2 > n && l.ruterKilde == kildeStarlink:
		return "nett", "" // gatewayen er på den andre siden av satellitten, ikke hjemme
	case tapt*2 > n:
		return "lokal", ""
	default:
		return "ute", ""
	}
}

// minuttTall gir tallene for ett minutt: ruterens ping (median) og tap, og antennens hindring og egen ping.
func (l *Lokal) minuttTall(start int64) (r, rl, h, pp, pd float32, harR, harD bool) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var ms []float64
	n, tapt := 0, 0
	for _, p := range l.rp {
		if l.ruterKilde == kildeStarlink { // turen om satellitten skal ikke regnes som hjemmenettet
			break
		}
		if p.t < start || p.t >= start+60 {
			continue
		}
		n++
		if p.ms == 0 {
			tapt++
		} else {
			ms = append(ms, float64(p.ms))
		}
	}
	if n >= 1 {
		harR = true
		r = float32(math.Round(median(ms)*10) / 10)
		rl = float32(math.Round(1000*float64(tapt)/float64(n)) / 10)
	}
	var pg []float64
	var tp, an float64
	dn := 0
	for _, p := range l.dp {
		if p.t < start || p.t >= start+60 {
			continue
		}
		dn++
		if p.pping > 0 {
			pg = append(pg, float64(p.pping))
		}
		tp += float64(p.ptap)
		an = float64(p.andel)
	}
	if dn >= 1 {
		harD = true
		h = float32(an)
		pp = float32(math.Round(median(pg)*10) / 10)
		pd = float32(math.Round(tp/float64(dn)*10) / 10)
	}
	return
}

// antenneKjent sier om antennen har svart på denne maskinen før (programvaren dens er sett og husket).
func antenneKjent() bool {
	innsikt.mu.Lock()
	defer innsikt.mu.Unlock()
	return len(innsikt.Sw) > 0
}

// kortFeil gir årsaken til at antennen ikke svarte, i få ord og uten adresser.
func kortFeil(err error) string {
	var ne net.Error
	switch {
	case errors.As(err, &ne) && ne.Timeout(), errors.Is(err, context.DeadlineExceeded):
		return "fikk ikke svar i tide"
	case strings.Contains(err.Error(), "refused"):
		return "forbindelsen ble avvist"
	case strings.Contains(err.Error(), "unreachable"), strings.Contains(err.Error(), "no route"):
		return "ingen vei dit fra denne maskinen"
	}
	return "uventet svar"
}
