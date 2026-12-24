package main

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Strømkostnad for antennen. Forbruket leses fra antennen (hvert kvarter), og prisen per time hentes
// fra starlink.iversenonline.no én gang i døgnet (spotpris fra Hva koster strømmen.no). Utregningen
// skjer på maskinen, og ingenting av dette sendes noe sted.

const (
	stotteAndel     = 0.90
	stromNettStd    = 45 // øre/kWh nettleie når brukeren ikke har oppgitt noe
	stromMaksDager  = 400
	stromMaksGlippe = 20 * 60 // sekunder: lengre opphold enn dette regnes ikke som forbruk
)

// stromSats er statens satser for et år, i kr/kWh uten mva. Nye satser fastsettes i forskrift hver desember.
// Et år som mangler i lista, bruker det siste vi kjenner.
type stromSats struct {
	norge  float64 // Norgespris (med 25 % mva. utenom NO4)
	grense float64 // strømstøtten dekker 90 % av timeprisen over dette
}

var stromSatser = map[int]stromSats{
	2026: {0.40, 0.77},
	2027: {0.45, 0.79},
}

const stromSisteAar = 2027

func satsFor(aar int) stromSats {
	return stromSatser[min(max(aar, 2026), stromSisteAar)]
}

// StromDag er ett døgn: målt forbruk, og hva det kostet til spotpris (uten mva. og nettleie).
type StromDag struct {
	D    string  `json:"d"`              // 2026-12-19
	Wh   float64 `json:"wh"`             // målt forbruk
	Sek  int64   `json:"sek"`            // hvor lenge det er målt
	WhP  float64 `json:"whp,omitempty"`  // den delen av forbruket vi hadde timepris for
	Spot float64 `json:"spot,omitempty"` // kroner for WhP, spotpris uten mva. og nettleie
	Stot float64 `json:"stot,omitempty"` // kroner strømstøtte for WhP, uten mva.
	WhV  float64 `json:"whv,omitempty"`  // forbruket mens antennen varmet
	SekV int64   `json:"sekv,omitempty"` // hvor lenge den varmet
}

// stotte er strømstøtten per kWh (uten mva.) for en time med denne spotprisen.
func stotte(pris float64, aar int) float64 {
	return max(0, pris-satsFor(aar).grense) * stotteAndel
}

type stromPris struct {
	Dato string               `json:"dato"`
	Omr  map[string][]float64 `json:"omr"` // prisområde -> kr/kWh per time
}

type Strom struct {
	mu    sync.Mutex
	fil   string
	Dager []StromDag `json:"dager"`
	Pris  stromPris  `json:"pris"`
	sist  int64      // forrige måling

	lagret int64 // når fila sist ble skrevet
	sone   string
}

var stromen = &Strom{}

func (s *Strom) last(fil string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fil = fil
	if b, err := os.ReadFile(fil); err == nil && len(b) < 1<<20 {
		json.Unmarshal(b, s)
	}
}

func (s *Strom) lagre() {
	if s.fil == "" {
		return
	}
	if b, err := json.Marshal(s); err == nil {
		skrivTrygt(s.fil, b)
	}
}

func (s *Strom) settSone(sone string) {
	if sone == "" {
		sone = "NO1"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sone != "" && s.sone != sone { // prisene så langt i måneden gjelder det gamle området
		mnd := time.Now().Format("2006-01")
		for i := range s.Dager {
			if strings.HasPrefix(s.Dager[i].D, mnd) {
				s.Dager[i].WhP, s.Dager[i].Spot, s.Dager[i].Stot = 0, 0, 0
			}
		}
	}
	s.sone = sone
}

// toem sletter strømtallene (brukes når brukeren sletter alt).
func (s *Strom) toem() {
	s.mu.Lock()
	s.Dager, s.sist = nil, 0
	s.lagre()
	s.mu.Unlock()
}

// leggTil fører forbruket siden forrige måling. watt er snittet antennen oppgir for den siste tiden.
func (s *Strom) leggTil(na int64, watt float64, varmer bool) {
	if watt <= 0 || watt > 500 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	forrige := s.sist
	s.sist = na
	sek := na - forrige
	if forrige == 0 || sek <= 0 {
		return // første måling etter start: vi vet ikke hvor lenge den gjelder
	}
	if sek > stromMaksGlippe {
		sek = stromMaksGlippe
	}
	t := time.Unix(na, 0)
	dato := t.Format("2006-01-02")
	if n := len(s.Dager); n == 0 || s.Dager[n-1].D != dato {
		s.Dager = append(s.Dager, StromDag{D: dato})
		if len(s.Dager) > stromMaksDager {
			s.Dager = append([]StromDag(nil), s.Dager[len(s.Dager)-stromMaksDager:]...)
		}
	}
	d := &s.Dager[len(s.Dager)-1]
	wh := watt * float64(sek) / 3600
	d.Wh += wh
	d.Sek += sek
	if varmer {
		d.WhV += wh
		d.SekV += sek
	}
	if pris, ok := prisNaa(s.Pris.Omr[s.sone], t); ok && s.Pris.Dato == dato {
		d.WhP += wh
		d.Spot += wh / 1000 * pris
		d.Stot += wh / 1000 * stotte(pris, t.Year())
	}
	if skrivesNaa(s.lagret, na) {
		s.lagret = na
		s.lagre()
	}
}

// StromStatus er det oversikten viser. Kroner er med mva. (unntatt i NO4) og nettleie.
type StromStatus struct {
	Sone       string      `json:"sone"`
	Gjettet    bool        `json:"gjettet,omitempty"`  // prisområdet er gjettet ut fra postnummeret
	Nett       int         `json:"nett"`               // øre/kWh
	Watt       float64     `json:"watt"`               // snitt så langt denne måneden
	KwhHittil  float64     `json:"kwh_hittil"`         // målt denne måneden
	Timer      float64     `json:"timer"`              // hvor mange timer som er målt
	KwhMnd     float64     `json:"kwh_mnd"`            // anslag for hele måneden
	SpotSnitt  float64     `json:"spot_snitt"`         // kr/kWh uten mva. og nettleie, slik antennen faktisk brukte strømmen
	SpotDag    bool        `json:"spot_dag,omitempty"` // spotprisen er dagens snitt, fordi vi mangler timepriser for måneden
	HarSpot    bool        `json:"har_spot,omitempty"` // spotprisen er kjent. Den kan være null eller under
	KrSpot     float64     `json:"kr_spot"`            // anslag for måneden med spotpris
	KrNorge    float64     `json:"kr_norge"`           // anslag for måneden med Norgespris
	KrSpotKwh  float64     `json:"kr_spot_kwh"`
	KrNorgeKwh float64     `json:"kr_norge_kwh"`
	KrStotte   float64     `json:"kr_stotte"`            // strømstøtten som er trukket fra i kr_spot (anslag for måneden)
	VarmeTimer float64     `json:"varme_timer"`          // timer med varme på antennen denne måneden
	WattVarme  float64     `json:"watt_varme,omitempty"` // snitt mens den varmet
	WattUten   float64     `json:"watt_uten,omitempty"`  // snitt ellers
	Mnd        string      `json:"mnd"`                  // 2026-12
	Dager      []StromKort `json:"dager,omitempty"`      // de siste to ukene, dag for dag, til grafen på forsiden (0.9.5)
}

// StromKort er én dag i grafen: snittet i watt og hvor mange timer antennen varmet.
type StromKort struct {
	D     string  `json:"d"`
	Watt  float64 `json:"watt"`
	Varme float64 `json:"varme,omitempty"` // timer med snøsmelting
}

func (s *Strom) status(na time.Time, sone string, gjettet bool, nettOre int, wattNa float64) *StromStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	mnd := na.Format("2006-01")
	var wh, whp, spot, stot, whv float64
	var sek, sekv int64
	for _, d := range s.Dager {
		if len(d.D) >= 7 && d.D[:7] == mnd {
			wh, whp, spot, sek = wh+d.Wh, whp+d.WhP, spot+d.Spot, sek+d.Sek
			stot, whv, sekv = stot+d.Stot, whv+d.WhV, sekv+d.SekV
		}
	}
	ut := &StromStatus{Sone: sone, Gjettet: gjettet, Nett: nettOre, Mnd: mnd, KwhHittil: wh / 1000, Timer: float64(sek) / 3600}
	for _, d := range s.Dager[max(0, len(s.Dager)-14):] {
		if d.Sek >= 3600 { // en dag med under en time målt sier lite
			ut.Dager = append(ut.Dager, StromKort{D: d.D, Watt: math.Round(d.Wh / (float64(d.Sek) / 3600)), Varme: math.Round(float64(d.SekV)/360) / 10})
		}
	}
	switch {
	case sek >= 3600:
		ut.Watt = wh / (float64(sek) / 3600)
	case wattNa > 0:
		ut.Watt = wattNa // for lite målt ennå: bruk det antennen trekker nå
	default:
		return nil
	}
	dagerIMnd := time.Date(na.Year(), na.Month()+1, 0, 0, 0, 0, 0, na.Location()).Day()
	ut.KwhMnd = ut.Watt * 24 * float64(dagerIMnd) / 1000
	mva := 1.25
	if sone == "NO4" { // husholdninger i nord betaler ikke mva. på strøm
		mva = 1
	}
	norge := satsFor(na.Year()).norge * mva
	nett := float64(nettOre) / 100
	ut.KrNorgeKwh = norge + nett
	ut.KrNorge = ut.KwhMnd * ut.KrNorgeKwh
	ut.VarmeTimer = float64(sekv) / 3600
	if sekv >= 1800 {
		ut.WattVarme = whv / (float64(sekv) / 3600)
	}
	if sek-sekv >= 1800 {
		ut.WattUten = (wh - whv) / (float64(sek-sekv) / 3600)
	}
	var stKwh float64 // støtte per kWh uten mva.
	if whp >= 100 {
		ut.HarSpot = true
		ut.SpotSnitt = spot / (whp / 1000)
		stKwh = stot / (whp / 1000)
	} else if tt := s.Pris.Omr[sone]; len(tt) > 0 && s.Pris.Dato == na.Format("2006-01-02") {
		var sum float64
		for _, p := range tt {
			sum += p
			stKwh += stotte(p, na.Year()) / float64(len(tt))
		}
		ut.SpotSnitt, ut.SpotDag, ut.HarSpot = sum/float64(len(tt)), true, true
	}
	if ut.HarSpot {
		ut.KrSpotKwh = (ut.SpotSnitt-stKwh)*mva + nett
		ut.KrSpot = ut.KwhMnd * ut.KrSpotKwh
		ut.KrStotte = ut.KwhMnd * stKwh * mva
	}
	return ut
}

// stromSone gjetter prisområdet ut fra postnummeret. Grensene følger ikke postnumrene helt,
// så brukeren kan velge selv under Innstillinger.
func stromSone(postnr string) string {
	if len(postnr) != 4 {
		return ""
	}
	n := int(postnr[0]-'0')*10 + int(postnr[1]-'0')
	switch {
	case n <= 35:
		return "NO1"
	case n <= 49:
		return "NO2"
	case n <= 59:
		return "NO5"
	case n <= 66:
		return "NO3"
	case n <= 69:
		return "NO5"
	case n <= 79:
		return "NO3"
	}
	return "NO4"
}

var stromSoner = map[string]bool{"": true, "NO1": true, "NO2": true, "NO3": true, "NO4": true, "NO5": true}

// tolkStromPris leser prisene fra serveren. Bare tall som ser ut som strømpriser slipper gjennom.
func tolkStromPris(b []byte) (stromPris, bool) {
	var svar struct {
		Ok   bool   `json:"ok"`
		Dato string `json:"dato"`
		Omr  map[string]struct {
			Timer []float64 `json:"timer"`
		} `json:"omr"`
	}
	p := stromPris{Omr: map[string][]float64{}}
	if json.Unmarshal(b, &svar) != nil || !svar.Ok {
		return p, false
	}
	if _, err := time.Parse("2006-01-02", svar.Dato); err != nil {
		return p, false
	}
	p.Dato = svar.Dato
	for sone, o := range svar.Omr {
		if !stromSoner[sone] || sone == "" || len(o.Timer) < 23 || len(o.Timer) > 25 {
			continue
		}
		ok := true
		for _, v := range o.Timer {
			if v < -5 || v > 100 {
				ok = false
			}
		}
		if ok {
			p.Omr[sone] = o.Timer
		}
	}
	return p, len(p.Omr) > 0
}

// stromLokke henter dagens timepriser: halvannet minutt etter start, og så når datoen har skiftet.
// Én forespørsel i døgnet når det går bra, høyst én i timen når det ikke gjør det.
func (a *App) stromLokke(ctx context.Context) {
	stromen.last(filepath.Join(a.dir, "strom.json"))
	stromen.settSone(a.stromStartSone())
	vent := 90 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(vent):
		}
		vent = time.Hour
		if !a.godtatt() {
			continue
		}
		t := time.Now()
		stromen.mu.Lock()
		har := stromen.Pris.Dato == t.Format("2006-01-02")
		stromen.mu.Unlock()
		if har || (t.Hour() == 0 && t.Minute() < 20) { // prisene for i dag er ikke alltid klare rett etter midnatt
			continue
		}
		c, avbryt := context.WithTimeout(ctx, 20*time.Second)
		b, err := hent(c, nettsted+"/api.php?strompris", 64<<10)
		avbryt()
		if err != nil {
			continue
		}
		if p, ok := tolkStromPris(b); ok {
			stromen.mu.Lock()
			stromen.Pris = p
			stromen.lagre()
			stromen.mu.Unlock()
		}
	}
}

func stromValgSone(cfg Config) string {
	if cfg.StromSone != "" {
		return cfg.StromSone
	}
	return stromSone(cfg.Postnr)
}

// stromStatus gir tallene til oversikten. Gir nil når antennen ikke oppgir strømforbruk.
func (a *App) stromStatus(cfg Config) *StromStatus {
	sone := stromValgSone(cfg)
	if sone == "" {
		sone = "NO1"
	}
	stromen.settSone(sone)
	nett := stromNettStd
	if cfg.StromNett != nil {
		nett = *cfg.StromNett
	}
	var watt float64
	if a.lokal != nil {
		a.lokal.mu.Lock()
		if h := a.lokal.hist; h != nil {
			watt = float64(h.Watt)
		}
		a.lokal.mu.Unlock()
	}
	return stromen.status(time.Now(), sone, cfg.StromSone == "", nett, watt)
}

func (a *App) stromStartSone() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s := stromValgSone(a.cfg); s != "" {
		return s
	}
	return "NO1"
}
