// Forbruk: hvor mye husstanden laster ned og opp, regnet ut av antennens egen historikk (ett tall per
// sekund). Krever ingen innlogging. Tallene blir på maskinen.
package main

import (
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	forbrukDager = 400
	forbrukTimer = 31 * 24 // en måned, til statistikken over farten
)

// ForbrukTid er trafikken i ett døgn (D) eller én time (T), i byte.
type ForbrukTid struct {
	D   string  `json:"d,omitempty"`
	T   int64   `json:"t,omitempty"`
	Ned float64 `json:"ned"`
	Opp float64 `json:"opp"`
	// Farten (0.8.3): det høyeste sekundet i Mbit/s, og hvor mange sekunder som er målt. S er 0 for tider fra før
	// 0.8.3, og de er ikke med i statistikken over farten.
	TN float32 `json:"tn,omitempty"`
	TO float32 `json:"to,omitempty"`
	S  int     `json:"s,omitempty"`
}

func (t *ForbrukTid) legg(ned, opp float64) {
	if t.S > 0 || t.Ned+t.Opp == 0 {
		t.S++
		t.TN, t.TO = max(t.TN, enDes(ned*8/1e6)), max(t.TO, enDes(opp*8/1e6))
	}
	t.Ned, t.Opp = t.Ned+ned, t.Opp+opp
}

func enDes(x float64) float32 { return float32(math.Round(x*10) / 10) }

type Forbruk struct {
	mu      sync.Mutex
	fil     string
	Sist    uint64       `json:"sist"` // antennens teller sist vi leste
	Dager   []ForbrukTid `json:"dager"`
	Timer   []ForbrukTid `json:"timer"`
	Varslet string       `json:"varslet,omitempty"` // perioden det er varslet om at kvoten er brukt opp
	Tidlig  string       `json:"tidlig,omitempty"`  // og perioden det er varslet om at det er lite igjen (0.9.7)
	tid     int64        // når det sist ble talt opp
	lagret  int64        // når fila sist ble skrevet
}

// FartTall er farten gjennom antennen i en periode, i Mbit/s.
type FartTall struct {
	Navn     string  `json:"navn"`
	SnittNed float32 `json:"snitt_ned"`
	SnittOpp float32 `json:"snitt_opp"`
	ToppNed  float32 `json:"topp_ned"`
	ToppOpp  float32 `json:"topp_opp"`
	Timer    float32 `json:"timer"` // så mange timer er målt
}

func fartTall(navn string, tt []ForbrukTid) (FartTall, bool) {
	ut := FartTall{Navn: navn}
	var ned, opp float64
	var s int
	for _, t := range tt {
		if t.S == 0 {
			continue
		}
		ned, opp, s = ned+t.Ned, opp+t.Opp, s+t.S
		ut.ToppNed, ut.ToppOpp = max(ut.ToppNed, t.TN), max(ut.ToppOpp, t.TO)
	}
	if s > 0 {
		ut.SnittNed, ut.SnittOpp = enDes(ned*8/1e6/float64(s)), enDes(opp*8/1e6/float64(s))
		ut.Timer = enDes(float64(s) / 3600)
	}
	return ut, s > 0
}

// fart gir statistikken over farten: i dag, siste døgn, uke og måned. Perioder uten tall utelates. f.mu er låst.
func (f *Forbruk) fart(na time.Time) []FartTall {
	midnatt := time.Date(na.Year(), na.Month(), na.Day(), 0, 0, 0, 0, na.Location()).Unix()
	ut := []FartTall{}
	for _, p := range []struct {
		navn string
		fra  int64
	}{{"I dag", midnatt}, {"Siste 24 timer", na.Unix() - 86400}, {"Siste 7 dager", na.Unix() - 7*86400}, {"Siste 30 dager", na.Unix() - 30*86400}} {
		var tt []ForbrukTid
		for _, t := range f.Timer {
			if t.T >= p.fra {
				tt = append(tt, t)
			}
		}
		if x, ok := fartTall(p.navn, tt); ok {
			ut = append(ut, x)
		}
	}
	return ut
}

// travlest er timen på døgnet med høyest snittfart ned, over minst tre dager. Gir -1 når det er målt for lite.
func (f *Forbruk) travlest() (time0 int, snitt float32) {
	var b, s [24]float64
	dager := map[string]bool{}
	for _, t := range f.Timer {
		if t.S < 600 {
			continue
		}
		x := time.Unix(t.T, 0)
		dager[x.Format("2006-01-02")] = true
		b[x.Hour()] += t.Ned
		s[x.Hour()] += float64(t.S)
	}
	time0 = -1
	if len(dager) < 3 {
		return
	}
	for h := range b {
		if s[h] > 0 {
			if v := enDes(b[h] * 8 / 1e6 / s[h]); v > snitt {
				time0, snitt = h, v
			}
		}
	}
	return
}

// bruktAvLinja er hvor stor del av linja som ble brukt på det meste: det høyeste sekundet i timene fra og med fra,
// mot farten linja har vist i fartstestene (kapNed og kapOpp, Mbit/s). Hele prosent, høyst 100. Gir false når det
// ikke finnes fartstester eller ingen sekunder er målt.
func bruktAvLinja(timer []ForbrukTid, fra int64, kapNed, kapOpp float64) (ned, opp int, ok bool) {
	var tn, to float32
	s := 0
	for _, t := range timer {
		if t.T >= fra && t.S > 0 {
			tn, to, s = max(tn, t.TN), max(to, t.TO), s+t.S
		}
	}
	if s == 0 || !(kapNed > 0) || !(kapOpp > 0) {
		return 0, 0, false
	}
	pst := func(topp float32, kap float64) int { return int(min(100, math.Round(float64(topp)/kap*100))) }
	return pst(tn, kapNed), pst(to, kapOpp), true
}

// linjeKap er farten linja har vist: medianen av fartstestene siste 7 dager, det samme tallet som i flisen
// «Fart, median 7 dager». n er antall tester, 0 når det ikke finnes noen.
func (a *App) linjeKap(t int64) (ned, opp float64, n int) {
	if a.lager == nil {
		return 0, 0, 0
	}
	f := a.lager.snittene(t).fart7
	if f == nil {
		return 0, 0, 0
	}
	return f["ned"], f["opp"], int(f["n"])
}

// idag er dagens tall til forsiden, talt helt fram til nå. kapNed og kapOpp er farten linja har vist (0 = ukjent).
// Gir nil før antennen er lest.
func (f *Forbruk) idag(na time.Time, kapNed, kapOpp float64) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.Dager) == 0 || f.tid == 0 {
		return nil
	}
	var d ForbrukTid
	if x := f.Dager[len(f.Dager)-1]; x.D == na.Format("2006-01-02") {
		d = x
	}
	mn, mo := f.maaned(na)
	// Det som er kommet etter siste opptelling, men ikke fra før midnatt eller forrige måned.
	midnatt := time.Date(na.Year(), na.Month(), na.Day(), 0, 0, 0, 0, na.Location()).Unix()
	forste := time.Date(na.Year(), na.Month(), 1, 0, 0, 0, 0, na.Location()).Unix()
	pn, po := levende.byteSiden(max(f.tid, midnatt-1), na.Unix())
	qn, qo := levende.byteSiden(max(f.tid, forste-1), na.Unix())
	// Farten regnes fra timene, som i forbrukskortet: døgnet kan ha startet før 0.8.3 og mangler da sekunder.
	var tt []ForbrukTid
	for _, t := range f.Timer {
		if t.T >= midnatt {
			tt = append(tt, t)
		}
	}
	x, _ := fartTall("", tt)
	bn, bo := -1, -1
	if n, o, ok := bruktAvLinja(f.Timer, na.Unix()-86400, kapNed, kapOpp); ok {
		bn, bo = n, o
	}
	return map[string]any{"ned": d.Ned + pn, "opp": d.Opp + po, "mnd_ned": mn + qn, "mnd_opp": mo + qo,
		"topp_ned": x.ToppNed, "topp_opp": x.ToppOpp, "snitt_ned": x.SnittNed, "snitt_opp": x.SnittOpp,
		"brukt_ned": bn, "brukt_opp": bo}
}

var forbruket = &Forbruk{}

func (f *Forbruk) last(fil string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fil = fil
	lesJSON(fil, 32<<20, f)
}

func (f *Forbruk) toem() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Sist, f.tid, f.Dager, f.Timer, f.Varslet, f.Tidlig = 0, 0, nil, nil, "", ""
	if f.fil != "" {
		os.Remove(f.fil)
	}
}

// tolkDishTrafikk leser telleren og de to listene med bit per sekund fra svaret på get_history.
func tolkDishTrafikk(b []byte) (teller uint64, ned, opp []float32) {
	var h []byte
	if !pbLes(b, func(nr, wt int, v uint64, d []byte) {
		if nr == 2006 && wt == 2 {
			h = d
		}
	}) || h == nil {
		return 0, nil, nil
	}
	pbLes(h, func(nr, wt int, v uint64, d []byte) {
		switch nr {
		case 1:
			if wt == 0 {
				teller = v
			}
		case 1003:
			ned = pbFloater(ned, wt, v, d, 4000)
		case 1004:
			opp = pbFloater(opp, wt, v, d, 4000)
		}
	})
	return teller, ned, opp
}

// nyAntenne glemmer telleren: en annen antenne har sin egen.
func (f *Forbruk) nyAntenne() {
	f.mu.Lock()
	f.Sist = 0
	f.mu.Unlock()
}

// leggTil fører bare de sekundene som er nye siden sist. Listene er en ringbuffer der sekund nummer i
// ligger på plass i delt på lengden.
func (f *Forbruk) leggTil(na int64, teller uint64, ned, opp []float32) {
	if b := f.foer(na, teller, ned, opp); b != nil {
		skrivTrygt(f.fil, b) // uten låsen, så oversikten slipper å vente på disken
	}
}

// foer regner inn de nye sekundene, og gir innholdet til fila når den skal skrives.
func (f *Forbruk) foer(na int64, teller uint64, ned, opp []float32) []byte {
	n := uint64(len(ned))
	if n == 0 || len(opp) != len(ned) || teller == 0 {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	nye := min(teller, n)
	if f.Sist > 0 && teller >= f.Sist { // lavere teller betyr at antennen har startet på nytt
		nye = min(teller-f.Sist, n)
	}
	f.Sist, f.tid = teller, na
	trygg := func(x float32) float64 {
		if x > 0 && x < 1e10 {
			return float64(x) / 8
		}
		return 0
	}
	for k := uint64(0); k < nye; k++ {
		i := teller - nye + k
		t := time.Unix(na-int64(nye-1-k), 0)
		nb, ob := trygg(ned[i%n]), trygg(opp[i%n])
		dato, time0 := t.Format("2006-01-02"), t.Unix()-int64(t.Minute()*60+t.Second())
		// Bare nyere poster legges til. Et sekund som havner før den siste posten (svaret fra antennen drøyde, eller
		// klokka er stilt litt tilbake), føres på den siste, så rekkefølgen holder.
		if l := len(f.Dager); l == 0 || f.Dager[l-1].D < dato {
			f.Dager = append(f.Dager, ForbrukTid{D: dato})
		}
		if l := len(f.Timer); l == 0 || f.Timer[l-1].T < time0 {
			f.Timer = append(f.Timer, ForbrukTid{T: time0})
		}
		d, h := &f.Dager[len(f.Dager)-1], &f.Timer[len(f.Timer)-1]
		d.legg(nb, ob)
		h.legg(nb, ob)
	}
	if len(f.Dager) > forbrukDager {
		f.Dager = append([]ForbrukTid(nil), f.Dager[len(f.Dager)-forbrukDager:]...)
	}
	if len(f.Timer) > forbrukTimer {
		f.Timer = append([]ForbrukTid(nil), f.Timer[len(f.Timer)-forbrukTimer:]...)
	}
	return f.tilFil(na)
}

// maaned gir summen for måneden t ligger i.
func (f *Forbruk) maaned(t time.Time) (ned, opp float64) {
	m := t.Format("2006-01")
	for _, d := range f.Dager {
		if len(d.D) >= 7 && d.D[:7] == m {
			ned, opp = ned+d.Ned, opp+d.Opp
		}
	}
	return ned, opp
}

// sjekkGrense varsler to ganger i hver periode: når det er lite igjen av brukerens egen kvote, og når den er brukt opp.
func (a *App) sjekkGrense() {
	a.mu.Lock()
	grense, dag, av := a.cfg.ForbrukGrense, a.cfg.ForbrukDag, a.cfg.VarselAv
	a.mu.Unlock()
	if grense <= 0 {
		return
	}
	na := time.Now()
	fra, _ := kvotePeriode(na, dag)
	m := kvoteNokkel(fra)
	forbruket.mu.Lock()
	v := kvoteVarsel(regnKvote(forbruket.Dager, na, grense, dag))
	sagt := v == nil || forbruket.Varslet == m || v.Type == "kvote" && forbruket.Tidlig == m
	forbruket.mu.Unlock()
	if sagt {
		return
	}
	// Ble varselet ikke vist («ikke forstyrr» eller nok varsler i dag), prøves det igjen senere, ikke først neste periode.
	if a.meld(*v) || av {
		forbruket.mu.Lock()
		forbruket.Tidlig = m
		if v.Type == "forbruk" {
			forbruket.Varslet = m
		}
		forbruket.lagret = 0 // skrives neste gang, så varselet ikke kommer på nytt etter en omstart
		forbruket.mu.Unlock()
	}
}

func (a *App) apiForbruk(w http.ResponseWriter, r *http.Request) {
	if !a.serBruk(r) {
		http.Error(w, "", http.StatusForbidden)
		return
	}
	a.mu.Lock()
	grense, dag := a.cfg.ForbrukGrense, max(a.cfg.ForbrukDag, 1)
	a.mu.Unlock()
	kn, ko, tester := a.linjeKap(time.Now().Unix())
	forbruket.mu.Lock()
	defer forbruket.mu.Unlock()
	ned, opp := forbruket.maaned(time.Now())
	travel, snitt := forbruket.travlest()
	ut := map[string]any{"grense": grense, "dag": dag, "hvem": hvemStatus(), "maaned_ned": ned, "maaned_opp": opp,
		"fart": forbruket.fart(time.Now()), "travel_time": travel, "travel_snitt": snitt,
		"dager": append([]ForbrukTid{}, forbruket.Dager[max(0, len(forbruket.Dager)-30):]...),
		"timer": append([]ForbrukTid{}, forbruket.Timer[max(0, len(forbruket.Timer)-48):]...),
		"mappe": filepath.Base(forbruket.fil) != "."}
	if grense > 0 && len(forbruket.Dager) > 0 {
		ut["kvote"] = regnKvote(forbruket.Dager, time.Now(), grense, dag)
	}
	if n, o, ok := bruktAvLinja(forbruket.Timer, time.Now().Unix()-86400, kn, ko); ok {
		ut["brukt"] = map[string]any{"ned": n, "opp": o, "kap_ned": enDes(kn), "kap_opp": enDes(ko), "tester": tester}
	}
	svarJSON(w, ut)
}

func (a *App) apiForbrukGrense(w http.ResponseWriter, _ *http.Request, b []byte) {
	var in struct {
		GB  int `json:"gb"`
		Dag int `json:"dag"`
	}
	if json.Unmarshal(b, &in) != nil || in.GB < 0 || in.GB > 100000 || in.Dag < 0 || in.Dag > 28 {
		svarJSON(w, map[string]any{"ok": false, "why": "Skriv kvoten i hele GB, og en dag fra 1 til 28."})
		return
	}
	a.mu.Lock()
	a.cfg.ForbrukGrense = in.GB
	if in.Dag > 0 {
		a.cfg.ForbrukDag = in.Dag
	}
	a.mu.Unlock()
	if a.lagre() != nil {
		svarJSON(w, map[string]any{"ok": false, "why": "Valget ble ikke lagret på disken. Er den full?"})
		return
	}
	forbruket.mu.Lock()
	forbruket.Varslet, forbruket.Tidlig = "", ""
	forbruket.mu.Unlock()
	a.sjekkGrense()
	svarJSON(w, map[string]any{"ok": true})
}
