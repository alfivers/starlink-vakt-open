package main

// Mer fra Starlink-antennen: flere felt i statusen, og fire ting som hentes sjelden (hvert 5. minutt):
// antennens egen bruddlogg, strømforbruket, trafikken og kartet over hvor sikten er hindret.
//
// Alt her er lesing. Programmet stiller tre faste spørsmål til antennen (status, historikk og
// hindringskart). Ingen av dem endrer noe, og programmet inneholder ingen kommandoer som omstart,
// parkering eller innstillinger. Posisjon og listen over rutere leses ikke. ID-en brukes bare til avtrykket i antenner.go.
// Ingenting i denne fila sendes fra maskinen.

import (
	"context"
	"encoding/binary"
	"math"
	"slices"
	"sort"
	"time"
)

const (
	histHver     = 5 * time.Minute
	histBehold   = 24 * 3600 // sekunder med antennens brudd som huskes
	histMaksAnt  = 500
	himmelMaks   = 200 // største side i hindringskartet som godtas
	gpsTilUnix   = 315964800
	antBruddSek  = 3 // sekunder: vår egen grense for et brudd
	bruddSlingre = 6 // sekunder klokkene kan avvike når to brudd sammenlignes
)

// Request{get_history: {}} (felt 1007) og Request{dish_get_obstruction_map: {}} (felt 2008), pakket
// som gRPC-meldinger. Sammen med dishSporsmal er dette alt programmet noen gang sender til antennen.
var (
	dishSporHist = []byte{0, 0, 0, 0, 3, 0xFA, 0x3E, 0x00}
	dishSporKart = []byte{0, 0, 0, 0, 3, 0xC2, 0x7D, 0x00}
)

var dishOppstart = map[uint64]string{2: "strømmen ble slått av og på", 3: "omstart bestilt fra appen eller Starlink", 4: "programvareoppdatering",
	5: "nye innstillinger", 6: "antennen startet seg selv på nytt etter en feil", 9: "programvaren krasjet", 13: "programvaren hang seg", 14: "antennen startet seg selv på nytt etter en feil",
	15: "antennen hang seg"}

var dishOppd = map[uint64]string{2: "laster ned", 3: "kontrollerer", 4: "installerer", 5: "kontrollerer", 6: "venter på omstart", 8: "feilet"}

var dishStrup = map[uint64]string{2: "begrenset av abonnementet", 3: "begrenset av en grense du har satt selv", 5: "begrenset fordi datakvoten er brukt opp",
	6: "begrenset til lav fart av abonnementet"}

// tolkEkstra leser de nyere feltene i statusen. Ukjente og urimelige verdier blir stående tomme.
func tolkEkstra(s *DishStatus, nr, wt int, v uint64, d []byte) {
	hel := func(x float32) float32 { return float32(math.Round(float64(x))) }
	en := func(x float32) float32 { return float32(math.Round(float64(x)*10) / 10) }
	switch nr {
	case 1002:
		// Nyere programvare (sett i 2026.12.09) gir et klokkeslett her i stedet for sekunder. Da finnes det ikke noe å vise.
		if x := pbFloat(wt, v, 0, math.MaxFloat32); x <= 3600 {
			s.Luke = en(x)
		}
	case 1011:
		if !s.Retning {
			s.Asimut = en(pbFloat(wt, v, -360, 360))
		}
	case 1012:
		if !s.Retning {
			s.Hoyde = en(pbFloat(wt, v, 0, 90))
		}
	case 1015: // gps_stats
		if wt == 2 {
			pbLes(d, func(nr, wt int, v uint64, _ []byte) {
				if nr == 1 && wt == 0 {
					s.GpsOk = v != 0
				} else if nr == 2 && wt == 0 && v <= 100 {
					s.GpsSat = int(v)
				}
			})
		}
	case 1016:
		if wt == 0 && v <= 100000 {
			s.Kabel = int(v)
		}
	case 1018:
		s.SignalOk = wt == 0 && v != 0
	case 1019: // ready_states: bare det som er klart, sendes
		if wt == 2 {
			k := &DishKlar{}
			pbLes(d, func(nr, wt int, v uint64, _ []byte) {
				if wt != 0 {
					return
				}
				switch nr {
				case 2:
					k.Scp = v != 0
				case 4:
					k.Xphy = v != 0
				case 5:
					k.Aap = v != 0
				case 6:
					k.Rf = v != 0
				}
			})
			s.Klar = k
		}
	case 1028: // initialization_duration_seconds
		if wt == 2 {
			var t DishStart
			pbLes(d, func(nr, wt int, v uint64, _ []byte) {
				if wt != 0 || v > 86400 {
					return
				}
				switch nr {
				case 5:
					t.Svar = int(v)
				case 6:
					t.Gps = int(v)
				case 7:
					t.Nett = int(v)
				case 9:
					t.Rf = int(v)
				case 10:
					t.Stabil = int(v)
				}
			})
			if t != (DishStart{}) {
				s.Start = &t
			}
		}
	case 1021:
		if wt == 0 && s.Oppd == "" {
			s.Oppd = dishOppd[v]
		}
	case 1022:
		s.SignalLavt = wt == 0 && v != 0
	case 1026: // software_update_stats
		if wt == 2 {
			pbLes(d, func(nr, wt int, v uint64, _ []byte) {
				switch nr {
				case 1:
					if wt == 0 {
						s.Oppd = dishOppd[v]
					}
				case 2:
					s.OppdPst = hel(pbFloat(wt, v, 0, 1) * 100)
				case 4:
					if na := time.Now().Unix(); wt == 0 && int64(v) > na && int64(v) < na+14*86400 {
						s.OppdOmstart = int64(v)
					}
				}
			})
		}
	case 1027: // alignment_stats
		if wt == 2 {
			pbLes(d, func(nr, wt int, v uint64, _ []byte) {
				switch nr {
				case 3:
					s.Helning = en(pbFloat(wt, v, -90, 90))
				case 4:
					s.Asimut = en(pbFloat(wt, v, -360, 360))
				case 5:
					s.Hoyde = en(pbFloat(wt, v, 0, 90))
				case 8:
					s.OnsketAsimut = en(pbFloat(wt, v, -360, 360))
				case 9:
					s.OnsketHoyde = en(pbFloat(wt, v, 0, 90))
				}
			})
			s.Retning = s.Hoyde > 0
		}
	case 1044:
		if wt == 0 {
			s.StrupNed = dishStrup[v]
		}
	case 1045:
		if wt == 0 {
			s.StrupOpp = dishStrup[v]
		}
	case 1057:
		s.Signal = hel(pbFloat(wt, v, 0, 1) * 100)
	case 1059: // power_source_stats
		if wt == 2 {
			pbLes(d, func(nr, wt int, v uint64, d []byte) {
				if nr != 2 || wt != 2 { // battery_stats
					return
				}
				var pst, tom uint64
				var paa, lader bool
				pbLes(d, func(nr, wt int, v uint64, _ []byte) {
					if wt != 0 {
						return
					}
					switch nr {
					case 1:
						pst = v
					case 2:
						lader = v != 0
					case 4:
						paa = v != 0
					case 7:
						tom = v
					}
				})
				if paa && pst <= 100 {
					s.Batteri = &DishBatteri{Pst: int(pst), Lader: lader}
					if tom > 0 && tom < 10000 {
						s.Batteri.Min = int(tom)
					}
				}
			})
		}
	case 1043, 1048: // strømforsyningen: bare effekten. Serienummeret i samme del leses ikke
		if wt == 2 {
			pbLes(d, func(felt, wt int, v uint64, _ []byte) {
				if felt == 6 {
					s.WattAnt = enDes32(pbFloat(wt, v, 0, 1000))
				} else if felt == 7 && nr == 1043 {
					s.WattRut = enDes32(pbFloat(wt, v, 0, 1000))
				}
			})
		}
	case 2000: // config: bare det som er valgt, ingenting endres
		if wt == 2 {
			s.Smelting = "auto"
			pbLes(d, func(nr, wt int, v uint64, _ []byte) {
				if wt != 0 {
					return
				}
				switch nr {
				case 1:
					if v == 1 {
						s.Smelting = "paa"
					} else if v == 2 {
						s.Smelting = "av"
					}
				case 6:
					s.Stromspar = v != 0
				case 7:
					s.OppdVent = v != 0
				case 9: // står feltet ikke i svaret, er klokkeslettet ukjent (eller midnatt), og da vises ingenting
					if v > 0 && v < 24 {
						s.OppdKl = int(v)
					}
				}
			})
		}
	}
}

// tolkOppstart leser hvorfor antennen sist startet (device_info.boot.last_reason).
func tolkOppstart(d []byte) string {
	var ut string
	pbLes(d, func(nr, wt int, v uint64, _ []byte) {
		if nr == 2 && wt == 0 {
			ut = dishOppstart[v]
		}
	})
	return ut
}

// DishKlar er delene antennen selv melder klare. Starlink har ikke forklart hva SCP, XPHY og AAP står for.
type DishKlar struct {
	Rf   bool `json:"rf"`
	Scp  bool `json:"scp"`
	Xphy bool `json:"xphy"`
	Aap  bool `json:"aap"`
}

// DishStart er sekundene det tok fra antennen startet til hvert steg var klart, sist gang den startet.
type DishStart struct {
	Rf     int `json:"rf,omitempty"`
	Gps    int `json:"gps,omitempty"`
	Nett   int `json:"nett,omitempty"`   // kom inn på Starlink-nettet
	Svar   int `json:"svar,omitempty"`   // første svar fra Starlink-punktet
	Stabil int `json:"stabil,omitempty"` // stabil forbindelse
}

// DishBatteri finnes bare på antenner med batteri.
type DishBatteri struct {
	Pst   int  `json:"pst"`
	Lader bool `json:"lader,omitempty"`
	Min   int  `json:"min,omitempty"` // minutter til tomt
}

// DishBrudd er ett brudd slik antennen selv har loggført det.
type DishBrudd struct {
	S  int64   `json:"s"`
	D  float32 `json:"d"` // sekunder
	KD string  `json:"kd,omitempty"`
	SW bool    `json:"sw,omitempty"` // antennen byttet satellitt under bruddet
}

// BruddSml sammenligner antennens bruddlogg med programmets egen i samme tidsrom.
type BruddSml struct {
	Fra      int64 `json:"fra"`
	Antenne  int   `json:"antenne"`   // antennens brudd på minst 3 sekunder
	Egne     int   `json:"egne"`      // programmets brudd
	Felles   int   `json:"felles"`    // sett av begge
	BareAnt  int   `json:"bare_ant"`  // bare antennen så dem
	BareEgne int   `json:"bare_egne"` // bare programmet så dem: feilen lå trolig utenfor antennen
	Korte    int   `json:"korte"`     // antennens brudd under 3 sekunder
}

// DishHist er det som hentes sjelden. Vises bare i oversikten.
type DishHist struct {
	Tid      int64       `json:"tid"`
	Fra      int64       `json:"fra"` // første gang historikken ble lest
	Watt     float32     `json:"watt,omitempty"`
	WattMaks float32     `json:"watt_maks,omitempty"`
	Brudd    []DishBrudd `json:"brudd,omitempty"`
	Himmel   bool        `json:"himmel,omitempty"`
	Sml      *BruddSml   `json:"sml,omitempty"`
}

// Himmel er hindringskartet: 0 = ikke målt, 1 til 101 = 0 til 100 % fri sikt.
type Himmel struct {
	R int     `json:"r"`
	C int     `json:"c"`
	D []uint8 `json:"d"`
	// Nord: antennen sier at kartet står etter himmelretningene (nord øverst, øst til høyre). Det gjelder faste
	// abonnement. På abonnement for bruk i fart følger kartet antennen selv, og da vet vi ikke hvor nord er.
	Nord bool `json:"n,omitempty"`
}

// pbFloater leser en liste med desimaltall (pakket eller ett og ett).
func pbFloater(ut []float32, wt int, v uint64, d []byte, maks int) []float32 {
	if wt == 5 && len(ut) < maks {
		return append(ut, math.Float32frombits(uint32(v)))
	}
	if wt == 2 {
		for i := 0; i+4 <= len(d) && len(ut) < maks; i += 4 {
			ut = append(ut, math.Float32frombits(binary.LittleEndian.Uint32(d[i:])))
		}
	}
	return ut
}

// dishTid gjør antennens tidsstempel om til vanlig klokkeslett. Antennen bruker GPS-tid, som ligger
// noen sekunder foran og teller fra 1980. Tidspunkter som ikke ligger nær nå, forkastes.
func dishTid(ns, na int64) int64 {
	s := ns / 1e9
	for _, k := range []int64{s + gpsTilUnix - 18, s} {
		if k > na-2*86400 && k <= na+120 {
			return k
		}
	}
	return 0
}

// tolkDishHist leser svaret på get_history: strømforbruket og antennens brudd.
func tolkDishHist(b []byte, na int64) (watt, maks float32, brudd []DishBrudd, ok bool) {
	var h []byte
	if !pbLes(b, func(nr, wt int, v uint64, d []byte) {
		if nr == 2006 && wt == 2 {
			h = d
		}
	}) || h == nil {
		return 0, 0, nil, false
	}
	var inn, forbruk []float32
	pbLes(h, func(nr, wt int, v uint64, d []byte) {
		switch nr {
		case 1010:
			inn = pbFloater(inn, wt, v, d, 4000)
		case 1012:
			forbruk = pbFloater(forbruk, wt, v, d, 4000)
		case 1009:
			if wt != 2 || len(brudd) >= histMaksAnt {
				return
			}
			var aarsak, start, varer, byttet uint64
			pbLes(d, func(nr, wt int, v uint64, _ []byte) {
				if wt != 0 {
					return
				}
				switch nr {
				case 1:
					aarsak = v
				case 2:
					start = v
				case 3:
					varer = v
				case 4:
					byttet = v
				}
			})
			s := dishTid(int64(start), na)
			sek := float64(varer) / 1e9
			if s == 0 || sek <= 0 || sek > 86400 {
				return
			}
			navn := dishAarsaker[aarsak]
			if navn == "" {
				navn = "UNKNOWN"
			}
			brudd = append(brudd, DishBrudd{S: s, D: float32(math.Round(sek*10) / 10), KD: navn, SW: byttet != 0})
		}
	})
	if len(forbruk) == 0 {
		forbruk = inn
	}
	var sum float64
	var n int
	for _, w := range forbruk { // tomme plasser i antennens buffer er 0 og telles ikke
		if w > 0.5 && w < 1000 {
			sum += float64(w)
			n++
			maks = max(maks, w)
		}
	}
	if n > 0 {
		watt = float32(math.Round(sum / float64(n)))
		maks = float32(math.Round(float64(maks)))
	}
	return watt, maks, brudd, true
}

// tolkHimmel leser hindringskartet. Antennen gir -1 for «ikke målt» og 0 til 1 for andel fri sikt.
func tolkHimmel(b []byte) *Himmel {
	var k []byte
	if !pbLes(b, func(nr, wt int, v uint64, d []byte) {
		if nr == 2008 && wt == 2 {
			k = d
		}
	}) || k == nil {
		return nil
	}
	var r, c, ramme uint64
	var snr []float32
	pbLes(k, func(nr, wt int, v uint64, d []byte) {
		switch nr {
		case 1:
			r = v
		case 2:
			c = v
		case 3:
			snr = pbFloater(snr, wt, v, d, himmelMaks*himmelMaks)
		case 6: // map_reference_frame: 1 = etter jorda (nord øverst), 2 = etter antennen
			if wt == 0 {
				ramme = v
			}
		}
	})
	if r < 8 || c < 8 || r > himmelMaks || c > himmelMaks || uint64(len(snr)) != r*c {
		return nil
	}
	h := &Himmel{R: int(r), C: int(c), D: make([]uint8, len(snr)), Nord: ramme == 1}
	for i, x := range snr {
		if x >= 0 && x <= 1 {
			h.D[i] = uint8(math.Round(float64(x)*100)) + 1
		}
	}
	return h
}

// hentHistorikk stiller de to sjeldne spørsmålene. Feil her er ufarlige: neste forsøk kommer om et kvarter.
func (l *Lokal) hentHistorikk(ctx context.Context, web bool) {
	na := time.Now().Unix()
	b, err := spoerDish(ctx, web, dishSporHist)
	if err != nil {
		return
	}
	teller, ned, opp := tolkDishTrafikk(b)
	forbruket.leggTil(na, teller, ned, opp)
	levende.fraHistorikk(na, tolkDishSekunder(b))
	watt, maks, nye, ok := tolkDishHist(b, na)
	if !ok {
		return
	}
	if l.vedLogg != nil {
		l.vedLogg(tolkUXLogg(pbDel(pbDel(b, 2006), 1011), na))
	}
	var himmel *Himmel
	if k, err := spoerDish(ctx, web, dishSporKart); err == nil {
		himmel = tolkHimmel(k)
	}
	// Disken røres bare uten låsen. Den holdes av alt som viser tall fra antennen, og et tregt minnekort kan bruke sekunder.
	l.mu.Lock()
	varmer := l.dish != nil && slices.Contains(l.dish.Varsler, "is_heating")
	l.mu.Unlock()
	stromen.leggTil(na, float64(watt), varmer)
	brudd := l.settHistorikk(na, watt, maks, nye, himmel)
	if l.vedBrudd != nil {
		l.vedBrudd(brudd) // årsakene følger med til programmets egne brudd
	}
}

// settHistorikk tar vare på svaret, og gir en kopi av antennens bruddlogg.
func (l *Lokal) settHistorikk(na int64, watt, maks float32, nye []DishBrudd, himmel *Himmel) []DishBrudd {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hist == nil {
		l.hist = &DishHist{Fra: na}
	}
	h := l.hist
	h.Tid, h.Watt, h.WattMaks = na, watt, maks
	for _, n := range nye { // antennen gir de samme bruddene flere ganger: behold ett av hvert
		finnes := false
		for i := range h.Brudd {
			if d := h.Brudd[i].S - n.S; d >= -1 && d <= 1 {
				h.Brudd[i].D, finnes = max(h.Brudd[i].D, n.D), true
				h.Brudd[i].SW = h.Brudd[i].SW || n.SW
				break
			}
		}
		if !finnes {
			h.Brudd = append(h.Brudd, n)
		}
	}
	sort.Slice(h.Brudd, func(i, j int) bool { return h.Brudd[i].S < h.Brudd[j].S })
	fra := 0
	for fra < len(h.Brudd) && (h.Brudd[fra].S < na-histBehold || len(h.Brudd)-fra > histMaksAnt) {
		fra++
	}
	h.Brudd = append([]DishBrudd(nil), h.Brudd[fra:]...)
	h.Fra = max(h.Fra, na-histBehold)
	if himmel != nil {
		l.himmel = himmel
	}
	h.Himmel = l.himmel != nil
	return slices.Clone(h.Brudd)
}

// himmelKart gir det siste hindringskartet, eller nil.
func (l *Lokal) himmelKart() *Himmel {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.himmel
}

// sammenlignBrudd setter antennens brudd opp mot programmets egne fra samme tidsrom.
// Antennen loggfører også helt korte utfall. Programmet teller først etter 3 sekunder.
func sammenlignBrudd(egne []Brudd, ant []DishBrudd, fra int64) *BruddSml {
	s := &BruddSml{Fra: fra}
	sett := make([]bool, len(egne))
	for _, b := range ant {
		if b.S < fra {
			continue
		}
		if b.D < antBruddSek {
			s.Korte++
			continue
		}
		s.Antenne++
		felles := false
		for i, e := range egne {
			if e.S < fra {
				continue
			}
			if e.S <= b.S+int64(b.D)+bruddSlingre && b.S <= e.S+int64(e.D)+bruddSlingre {
				sett[i], felles = true, true
			}
		}
		if felles {
			s.Felles++
		} else {
			s.BareAnt++
		}
	}
	for i, e := range egne {
		if e.S < fra {
			continue
		}
		s.Egne++
		if !sett[i] {
			s.BareEgne++
		}
	}
	return s
}
