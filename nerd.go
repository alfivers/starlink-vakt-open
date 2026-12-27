// Nerdefunksjonene: pulsmåling (15-sekundersrytmen), «Jorda rundt» mot AWS-datasentre og snødetektiven.
// Alt startes av brukeren selv, og ingenting herfra sendes til starlink.iversenonline.no.
package main

import (
	"context"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"sort"
	"sync"
	"time"
)

// ---------- Puls: et minutt med tette pinger ----------

const (
	pulsAntall = 240 // fire i sekundet i ett minutt
	pulsMellom = 250 * time.Millisecond
)

var puls struct {
	sync.Mutex
	kjorer bool
	start  int64     // unix i millisekunder
	ms     []float64 // svartid per ping, 0 = tapt
}

func (a *App) apiPuls(w http.ResponseWriter, _ *http.Request) {
	puls.Lock()
	defer puls.Unlock()
	svarJSON(w, map[string]any{"kjorer": puls.kjorer, "start": puls.start, "mellom": pulsMellom.Milliseconds(), "antall": pulsAntall, "ms": append([]float64{}, puls.ms...)})
}

func (a *App) apiPulsStart(w http.ResponseWriter, _ *http.Request, _ []byte) {
	puls.Lock()
	if !puls.kjorer {
		puls.kjorer, puls.start, puls.ms = true, time.Now().UnixMilli(), nil
		go kjorPuls()
	}
	puls.Unlock()
	svarJSON(w, map[string]any{"ok": true})
}

func kjorPuls() {
	p, _ := nyPinger()
	start := time.Now()
	for i := 0; i < pulsAntall; i++ {
		d, err := p.ping(net.IPv4(1, 1, 1, 1), uint16(50000+i), time.Second)
		v := 0.0
		if err == nil {
			v = math.Round(float64(d.Microseconds())/100) / 10
		}
		puls.Lock()
		puls.ms = append(puls.ms, v)
		puls.Unlock()
		time.Sleep(time.Until(start.Add(time.Duration(i+1) * pulsMellom)))
	}
	puls.Lock()
	puls.kjorer = false
	puls.Unlock()
}

// ---------- Jorda rundt: tiden til AWS-datasentre brukeren selv velger ----------

// Region er et datasenter. Adressen settes sammen her og bare av kjente koder, så oversikten aldri kan
// få programmet til å koble til noe annet.
type Region struct {
	ID   string  `json:"id"`
	Navn string  `json:"navn"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

var regioner = []Region{
	{"eu-north-1", "Stockholm", 59.33, 18.07},
	{"eu-central-1", "Frankfurt", 50.11, 8.68},
	{"eu-west-2", "London", 51.51, -0.13},
	{"eu-west-1", "Irland", 53.35, -6.26},
	{"us-east-1", "Virginia, USA", 38.95, -77.45},
	{"us-west-2", "Oregon, USA", 45.84, -119.70},
	{"ca-central-1", "Montreal", 45.50, -73.57},
	{"sa-east-1", "São Paulo", -23.55, -46.63},
	{"af-south-1", "Cape Town", -33.92, 18.42},
	{"me-central-1", "De forente arabiske emirater", 24.45, 54.38},
	{"ap-south-1", "Mumbai", 19.08, 72.88},
	{"ap-southeast-1", "Singapore", 1.35, 103.82},
	{"ap-northeast-1", "Tokyo", 35.68, 139.69},
	{"ap-southeast-2", "Sydney", -33.87, 151.21},
}

func finnRegion(id string) (Region, bool) {
	for _, r := range regioner {
		if r.ID == id {
			return r, true
		}
	}
	return Region{}, false
}

var jorda struct {
	sync.Mutex
	kjorer bool
	res    map[string]float64 // millisekunder, 0 = fikk ikke svar
	t      int64              // når den siste målingen var ferdig
}

func (a *App) apiJorda(w http.ResponseWriter, _ *http.Request) {
	jorda.Lock()
	defer jorda.Unlock()
	res := map[string]float64{}
	for k, v := range jorda.res {
		res[k] = v
	}
	_, antall, steder := jordaLogg.tall()
	svarJSON(w, map[string]any{"regioner": regioner, "kjorer": jorda.kjorer, "res": res, "t": jorda.t, "antall": antall, "steder": steder})
}

func (a *App) apiJordaStart(w http.ResponseWriter, _ *http.Request, b []byte) {
	var in struct {
		Regioner []string `json:"regioner"`
	}
	if json.Unmarshal(b, &in) != nil || len(in.Regioner) == 0 || len(in.Regioner) > len(regioner) {
		svarJSON(w, map[string]any{"ok": false, "why": "Velg minst ett datasenter."})
		return
	}
	valgt := []string{}
	for _, id := range in.Regioner {
		if _, ok := finnRegion(id); !ok {
			svarJSON(w, map[string]any{"ok": false, "why": "Ukjent datasenter."})
			return
		}
		valgt = append(valgt, id)
	}
	jorda.Lock()
	if !jorda.kjorer {
		jorda.kjorer, jorda.res = true, map[string]float64{}
		go a.kjorJorda(valgt, false)
	}
	jorda.Unlock()
	svarJSON(w, map[string]any{"ok": true})
}

// kjorJorda åpner og lukker en forbindelse tre ganger til hvert valgte senter. Ingenting sendes over den.
// auto er sant for den daglige runden (se jordadaglig.go).
func (a *App) kjorJorda(valgt []string, auto bool) {
	tung.vent(context.Background(), "jorda") // går en hastighetstest, venter vi til den er ferdig
	defer tung.slipp()
	r := JordaRunde{Res: map[string]float64{}, AL: a.annenLinje(), Auto: auto}
	for _, id := range valgt {
		v := tcpTid(id)
		r.Res[id] = v
		jorda.Lock()
		jorda.res[id] = v
		jorda.Unlock()
	}
	r.T = time.Now().Unix()
	jordaLogg.legg(r)
	jorda.Lock()
	jorda.kjorer, jorda.t = false, r.T
	jorda.Unlock()
}

// ---------- Snødetektiven: antennevarme, strøm og vær dag for dag ----------

// SnoDag er ett døgn. Snø er nedbør i timer med høyst én grad.
type SnoDag struct {
	D      string   `json:"d"`
	VarmeT float64  `json:"varme_t"` // timer med varme på antennen
	Ekstra float64  `json:"ekstra"`  // kWh ekstra på grunn av varmen
	Sno    float64  `json:"sno"`     // mm
	Temp   *float64 `json:"temp"`    // laveste temperatur
}

// snoDager setter sammen strømtallene og været for de siste døgnene. Eldste først.
func snoDager(strom []StromDag, vaer []Vaer, naa time.Time, antall int) []SnoDag {
	ut := make([]SnoDag, antall)
	plass := map[string]int{}
	for i := range ut {
		d := naa.AddDate(0, 0, i-antall+1).Format("2006-01-02")
		ut[i].D, plass[d] = d, i
	}
	// Vanlig forbruk uten varme, regnet over hele perioden, så «ekstra» blir det varmen la til.
	var wh, sek float64
	for _, s := range strom {
		if _, ok := plass[s.D]; ok {
			wh += s.Wh - s.WhV
			sek += float64(s.Sek - s.SekV)
		}
	}
	vanlig := 0.0
	if sek > 0 {
		vanlig = wh / (sek / 3600)
	}
	en := func(v float64) float64 { return math.Round(v*10) / 10 }
	for _, s := range strom {
		i, ok := plass[s.D]
		if !ok {
			continue
		}
		t := float64(s.SekV) / 3600
		ut[i].VarmeT = en(t)
		if vanlig > 0 && t > 0 {
			ut[i].Ekstra = math.Round(math.Max(0, s.WhV-vanlig*t)/10) / 100
		}
	}
	for _, v := range vaer {
		i, ok := plass[time.Unix(v.T, 0).Format("2006-01-02")]
		if !ok || v.Temp == nil {
			continue
		}
		if ut[i].Temp == nil || *v.Temp < *ut[i].Temp {
			t := *v.Temp
			ut[i].Temp = &t
		}
		if v.Nedbor != nil && *v.Temp <= 1 {
			ut[i].Sno = en(ut[i].Sno + *v.Nedbor)
		}
	}
	return ut
}

func (a *App) apiSno(w http.ResponseWriter, _ *http.Request) {
	stromen.mu.Lock()
	dager := append([]StromDag(nil), stromen.Dager...)
	stromen.mu.Unlock()
	naa := time.Now()
	svarJSON(w, map[string]any{"dager": snoDager(dager, a.lager.alleVaer(naa.Unix()-15*86400), naa, 14)})
}

// tcpTid gir medianen av tre tilkoblinger til et datasenter i millisekunder, eller 0 uten svar.
func tcpTid(id string) float64 {
	var t []float64
	ctx, avbryt := context.WithTimeout(context.Background(), 8*time.Second)
	defer avbryt()
	if ip, err := net.DefaultResolver.LookupIP(ctx, "ip4", "dynamodb."+id+".amazonaws.com"); err == nil && len(ip) > 0 {
		for i := 0; i < 3; i++ {
			t0 := time.Now()
			c, err := net.DialTimeout("tcp4", net.JoinHostPort(ip[0].String(), "443"), 2*time.Second)
			if err == nil {
				t = append(t, float64(time.Since(t0).Microseconds())/1000)
				c.Close()
			}
		}
	}
	if len(t) == 0 {
		return 0
	}
	sort.Float64s(t)
	return math.Round(t[len(t)/2]*10) / 10
}
