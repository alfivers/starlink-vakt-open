// Test av kabel mot Wi-Fi, enkle tall til Home Assistant og tak for datamengden fartstestene bruker.
package main

import (
	"encoding/json"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// KobleMaaling er resultatet av én test. Tider i millisekunder, tap i prosent. 0 betyr ingen svar.
type KobleMaaling struct {
	T     int64   `json:"t"`
	Ruter float64 `json:"ruter"`
	Nett  float64 `json:"nett"`
	Jit   float64 `json:"jit"`
	Tap   float64 `json:"tap"`
}

type kobleStatus struct {
	Kjorer string                  `json:"kjorer"` // kabel, wifi eller tom
	Pct    int                     `json:"pct"`
	Res    map[string]KobleMaaling `json:"res"`
}

var koble struct {
	sync.Mutex
	kjorer string
	pct    int
}

var kobleTyper = map[string]bool{"kabel": true, "wifi": true}

const koblePinger = 60 // to i sekundet: en halv minutts test

// regnKoble regner ut testen av svartidene. Et tapt svar er 0.
func regnKoble(ruter, nett []float64) KobleMaaling {
	var r, n, hopp []float64
	forrige, tapt := 0.0, 0
	for _, v := range ruter {
		if v > 0 {
			r = append(r, v)
		}
	}
	for _, v := range nett {
		if v <= 0 {
			tapt++
			continue
		}
		n = append(n, v)
		if forrige > 0 {
			hopp = append(hopp, math.Abs(v-forrige))
		}
		forrige = v
	}
	en := func(v float64) float64 { return math.Round(v*10) / 10 }
	k := KobleMaaling{}
	if len(r) > 0 {
		k.Ruter = en(median(r))
	}
	if len(n) > 0 {
		k.Nett = en(median(n))
	}
	if len(hopp) > 0 {
		sum := 0.0
		for _, v := range hopp {
			sum += v
		}
		k.Jit = en(sum / float64(len(hopp)))
	}
	if len(nett) > 0 {
		k.Tap = en(100 * float64(tapt) / float64(len(nett)))
	}
	return k
}

func (a *App) kobleFil() string { return filepath.Join(a.dir, "kobletest.json") }

func (a *App) kobleStatus() kobleStatus {
	s := kobleStatus{Res: map[string]KobleMaaling{}}
	if b, err := os.ReadFile(a.kobleFil()); err == nil {
		json.Unmarshal(b, &s.Res)
	}
	koble.Lock()
	s.Kjorer, s.Pct = koble.kjorer, koble.pct
	koble.Unlock()
	return s
}

// apiKobletest måler i et halvt minutt mot ruteren og 1.1.1.1 og lagrer tallene under typen brukeren har valgt.
func (a *App) apiKobletest(w http.ResponseWriter, _ *http.Request, b []byte) {
	var in struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(b, &in) != nil || !kobleTyper[in.Type] {
		svarJSON(w, map[string]any{"ok": false})
		return
	}
	koble.Lock()
	if koble.kjorer != "" {
		koble.Unlock()
		svarJSON(w, map[string]any{"ok": false, "why": "En test går allerede."})
		return
	}
	koble.kjorer, koble.pct = in.Type, 0
	koble.Unlock()
	go a.kjorKobletest(in.Type)
	svarJSON(w, map[string]any{"ok": true})
}

func (a *App) kjorKobletest(type_ string) {
	defer func() {
		koble.Lock()
		koble.kjorer, koble.pct = "", 0
		koble.Unlock()
	}()
	p, _ := nyPinger()
	a.lokal.mu.Lock()
	ruter, maate := a.lokal.ruter, a.lokal.rsvar.maate
	a.lokal.mu.Unlock()
	var rr, nn []float64
	ms := func(d time.Duration, err error) float64 {
		if err != nil {
			return 0
		}
		return float64(d.Microseconds()) / 1000
	}
	for i := 0; i < koblePinger; i++ {
		t0 := time.Now()
		if ruter != nil && maate != maateStum {
			rr = append(rr, ms(ruterEtter(maate, p, ruter, uint16(40000+2*i))))
		}
		nn = append(nn, ms(p.ping(net.IPv4(1, 1, 1, 1), uint16(40001+2*i), time.Second)))
		koble.Lock()
		koble.pct = 100 * (i + 1) / koblePinger
		koble.Unlock()
		time.Sleep(time.Until(t0.Add(500 * time.Millisecond)))
	}
	k := regnKoble(rr, nn)
	k.T = time.Now().Unix()
	res := a.kobleStatus().Res
	res[type_] = k
	if b, err := json.Marshal(res); err == nil {
		skrivTrygt(a.kobleFil(), b)
	}
}

var takValg = map[int]bool{0: true, 5: true, 10: true, 20: true, 50: true, 100: true} // GB i måneden, 0 = ikke noe tak

func maanedStart(t time.Time) int64 {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()).Unix()
}

// bruktMB summerer datamengden fartstestene har brukt.
func bruktMB(ff []Fart) float64 {
	s := 0.0
	for _, f := range ff {
		s += float64(f.MB)
	}
	return s
}

// overTak er sant når neste planlagte fartstest ville sprenge taket. Tester brukeren starter selv, går uansett.
// feilet er data brukt av tester som ikke ble ferdige.
func overTak(takGB int, ff []Fart, feilet float64) bool {
	if takGB <= 0 {
		return false
	}
	neste := 0.0 // omtrent det forrige test brukte. Har ingen lyktes denne måneden, teller bare det som er brukt
	if n := len(ff); n > 0 {
		neste = float64(ff[n-1].MB)
	}
	return bruktMB(ff)+feilet+neste > float64(takGB)*1000
}

// apiEnkel gir noen få tall som flat JSON, til Home Assistant og lignende. Bare lesing.
func (a *App) apiEnkel(w http.ResponseWriter, _ *http.Request) {
	t := time.Now().Unix()
	ut := map[string]any{"versjon": versjon, "ping": nil, "jitter": nil, "tap": nil, "brudd": nil, "ned": nil, "opp": nil, "oppetid_dogn": nil}
	if mm := a.lager.minutter(t - 300); len(mm) > 0 {
		m := mm[len(mm)-1]
		if m.A > 0 {
			ut["ping"] = m.A
		}
		ut["jitter"], ut["tap"], ut["brudd"] = m.J, m.L, m.O > 0
	}
	for _, f := range slices.Backward(a.lager.alleFart(0)) {
		if !f.AL { // en test gjennom en VPN eller reservelinje sier ikke hva Starlink-linja klarer
			ut["ned"], ut["opp"] = f.Ned, f.Opp
			break
		}
	}
	if mm := a.lager.minutter(t - 86400); len(mm) > 0 {
		o := 0.0
		for _, m := range mm {
			o += float64(m.O)
		}
		ut["oppetid_dogn"] = oppetidPst(o, float64(60*len(mm)))
	}
	svarJSON(w, ut)
}
