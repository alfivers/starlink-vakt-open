package main

// «Norge Rundt» (0.8.6): samletall fra alle som deler målinger, hentet fra nettsiden, sammen med
// hvor denne linja ligger i forhold til de andre. Bare lesing: ingenting om denne maskinen sendes for å hente tallene.

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"sync"
	"time"
)

const (
	norgeAlder = 30 * 60 // sekunder mellom hver henting
	norgeRo    = 2 * 60  // sekunder før det prøves igjen når nettsiden ikke svarte
)

// norgeTallene er svaret som ble hentet sist. Låsen holdes bare et øyeblikk, aldri mens det hentes.
type norgeTallene struct {
	mu     sync.Mutex
	raa    json.RawMessage
	tid    int64 // når tallene ble hentet
	feilet int64 // når hentingen sist gikk galt
	henter bool
}

var norgeLager norgeTallene

// les gir tallene, og henter nye når de er gamle. Er noen alt i gang med å hente, eller gikk det nettopp galt,
// gis det vi har (tomt hvis det ikke er noe).
func (n *norgeTallene) les(na int64, hent func() ([]byte, error)) json.RawMessage {
	n.mu.Lock()
	if n.henter || (n.raa != nil && na-n.tid < norgeAlder) || (n.feilet != 0 && na-n.feilet < norgeRo) {
		defer n.mu.Unlock()
		return n.raa
	}
	n.henter = true
	n.mu.Unlock()
	b, err := hent()
	n.mu.Lock()
	defer n.mu.Unlock()
	n.henter = false
	if err == nil && json.Valid(b) {
		n.raa, n.tid, n.feilet = b, na, 0
	} else {
		n.feilet = na
	}
	return n.raa
}

// norgeTall er den delen av svaret programmet selv regner på. Resten vises som det kommer.
type norgeTall struct {
	OK        bool `json:"ok"`
	Fordeling *struct {
		Ping    []float64            `json:"ping"`
		Oppetid []float64            `json:"oppetid"`
		Ned     map[string][]float64 `json:"ned"`
	} `json:"fordeling"`
}

// Plass sier hvor én verdi ligger blant de andre: hvor mange av ti den er bedre enn.
type Plass struct {
	Min    float64 `json:"min"`
	Bedre  int     `json:"bedre"`  // prosent av de andre som denne verdien er bedre enn
	Midt   float64 `json:"midt"`   // midtverdien blant de andre
	Antall int     `json:"antall"` // hvor mange tall sammenligningen bygger på
}

// plassering regner ut hvor stor andel av verdiene i alle som er dårligere enn min.
// lavtErBra er sant for ping (lavere er bedre) og usant for fart og oppetid. Like verdier teller halvt.
func plassering(min float64, alle []float64, lavtErBra bool) *Plass {
	if len(alle) < 3 || min <= 0 {
		return nil
	}
	s := append([]float64(nil), alle...)
	sort.Float64s(s)
	var daarligere, like float64
	for _, v := range s {
		switch {
		case v == min:
			like++
		case (v > min) == lavtErBra:
			daarligere++
		}
	}
	midt := s[len(s)/2]
	if len(s)%2 == 0 {
		midt = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	midt = float64(int64(midt*1000+0.5)) / 1000 // tre desimaler holder, og summen av to flyttall blir ikke 30,799999
	return &Plass{Min: min, Bedre: int(100*(daarligere+like/2)/float64(len(s)) + 0.5), Midt: midt, Antall: len(s)}
}

// delerFW: programvareversjonen sendes bare når brukeren har sagt ja til nettopp den. De som sa ja til å dele
// antennedata før 0.8.6, sa ikke ja til versjonen, og blir spurt.
func (c *Config) delerFW() bool { return c.DelMer == delMerJa && c.DelFW == delMerJa }

var fwMonster = regexp.MustCompile(`^[0-9A-Za-z._\-]{4,48}$`)

// sisteSw er programvaren antennen kjører nå, eller tom tekst når den ikke er kjent eller ser rar ut.
func (x *Innsikt) sisteSw() string {
	x.mu.Lock()
	defer x.mu.Unlock()
	if n := len(x.Sw); n > 0 && fwMonster.MatchString(x.Sw[n-1].Sw) {
		return x.Sw[n-1].Sw
	}
	return ""
}

// dogn er pingen i Norge time for time, fra tallene som alt er hentet. Henter ingenting selv.
func (n *norgeTallene) dogn() *Dogn {
	n.mu.Lock()
	raa := n.raa
	n.mu.Unlock()
	var t struct {
		Dogn []struct {
			T    int     `json:"t"`
			Ping float32 `json:"ping"`
		} `json:"dogn"`
	}
	if raa == nil || json.Unmarshal(raa, &t) != nil {
		return nil
	}
	d := &Dogn{Ping: make([]float32, 24), Best: -1, Treg: -1, Norge: true}
	for _, x := range t.Dogn {
		if x.T < 0 || x.T > 23 || x.Ping <= 0 {
			continue
		}
		d.Ping[x.T] = x.Ping
		d.Timer++
		if d.Best < 0 || x.Ping < d.Ping[d.Best] {
			d.Best = x.T
		}
		if d.Treg < 0 || x.Ping > d.Ping[d.Treg] {
			d.Treg = x.T
		}
	}
	if d.Timer < 12 {
		return nil
	}
	return d
}

func (a *App) apiNorge(ctx context.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if !a.godtatt() { // ingenting hentes fra nettsiden før vilkårene er godtatt
			svarJSON(w, map[string]any{"ok": false})
			return
		}
		na := time.Now()
		raa := norgeLager.les(na.Unix(), func() ([]byte, error) {
			c, avbryt := context.WithTimeout(ctx, 20*time.Second)
			defer avbryt()
			return hent(c, nettsted+"/vakt.php?norge=1", 256<<10)
		})
		if raa == nil {
			svarJSON(w, map[string]any{"ok": false})
			return
		}

		var t norgeTall
		_ = json.Unmarshal(raa, &t)
		a.mu.Lock()
		plan, nett := a.cfg.Plan, a.cfg.Nett
		a.mu.Unlock()
		svar := map[string]any{"ok": t.OK, "norge": raa, "starlink": nett == "" || nett == "sl"}
		if t.Fordeling != nil && len(t.Fordeling.Ping) >= 3 { // vises til din egen ping er målt lenge nok
			svar["midt"] = median(append([]float64(nil), t.Fordeling.Ping...))
		}
		if h := a.lager.historikk("30d", 0, na); h != nil && t.Fordeling != nil && (nett == "" || nett == "sl") && h.Sum.Min >= tidligMinst {
			svar["maalt"] = h.Sum.Min
			min := map[string]*Plass{}
			if p := plassering(h.Sum.Ping, t.Fordeling.Ping, true); p != nil {
				min["ping"] = p
			}
			if p := plassering(h.Sum.Oppe, t.Fordeling.Oppetid, false); p != nil {
				min["oppetid"] = p
			}
			if p := plassering(h.Sum.Ned, t.Fordeling.Ned[plan], false); p != nil {
				min["ned"] = p
			}
			svar["min"] = min
		}
		svarJSON(w, svar)
	}
}
