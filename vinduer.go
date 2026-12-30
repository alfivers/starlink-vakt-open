package main

// 0.8.10: vinduene under målingene på forsiden. Alt regnes ut på maskinen fra det programmet alt har målt.
// Ingenting herfra sendes, og ingenting hentes.

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
)

// BruddTall er bruddene i et tidsrom. Brudd som begynte før, teller med den delen som er innenfor.
type BruddTall struct {
	Antall   int        `json:"antall"`
	Ute      int64      `json:"ute"`
	Lengste  int64      `json:"lengste"`
	Naar     [][2]int64 `json:"naar"`               // start og lengde
	Planlagt int        `json:"planlagt,omitempty"` // brudd der antennen oppdaterte seg: vises, men telles ikke (0.9.5)
	Siste    int64      `json:"siste"`              // når det siste bruddet som telles, begynte, slik det står i Naar. 0 = ingen
}

func bruddTall(bb []Brudd, fra, til int64) BruddTall {
	u := BruddTall{Naar: [][2]int64{}}
	for _, b := range bb {
		s, e := max(b.S, fra), min(b.S+int64(b.D), til)
		if e <= s {
			continue
		}
		u.Naar = append(u.Naar, [2]int64{s, e - s})
		if b.Plan { // antennen oppdaterte seg: vises, men teller ikke som brudd på linja
			u.Planlagt++
			continue
		}
		u.Antall++
		u.Ute += e - s
		u.Lengste = max(u.Lengste, e-s)
		u.Siste = max(u.Siste, s)
	}
	return u
}

// oppetid er prosent av de målte minuttene uten brudd, rundet ned. Gir -1 når ingenting er målt.
func oppetid(mm []Minutt) float64 {
	n, ute := 0, 0
	for _, m := range mm {
		if m.N > 0 {
			n, ute = n+1, ute+m.O
		}
	}
	if n == 0 {
		return -1
	}
	return math.Floor(max(0, 1-float64(ute)/float64(n*60))*100000) / 1000
}

// roligNaa er hvor lenge linja har vært uten brudd fram til nå, og det lengste strekket i hele perioden. Bare tid
// programmet målte, teller: et opphold i målingene begynner på nytt, slik som i historikken.
func roligNaa(mm []Minutt, bb []Brudd, fra, na int64) (naa, rekord int64) {
	var tid maalt
	for _, m := range mm {
		if m.N > 0 {
			tid.legg(m.T, m.T+60, roligGlippe)
		}
	}
	if len(tid) == 0 {
		return 0, 0
	}
	siste := &tid[len(tid)-1]
	if na-siste[1] <= roligGlippe {
		siste[1] = na // minuttet vi er i, er ikke lagret ennå
		start := siste[0]
		for _, b := range bb {
			start = max(start, b.S+int64(b.D))
		}
		naa = max(0, na-start)
	}
	return naa, max(naa, lengsteRolig(tid, bb, fra, na))
}

// Klar sier hva linja holder til akkurat nå: ja, greit, nei, eller tomt når det ikke er målt nok.
type Klar struct {
	Samtale string `json:"samtale"`
	Film    string `json:"film"`
	Spill   string `json:"spill"`
}

func trinn(ja, greit bool) string {
	switch {
	case ja:
		return "ja"
	case greit:
		return "greit"
	}
	return "nei"
}

// klarFor bygger på de siste minuttene og farten i fartstestene (Mbit/s, 0 = ukjent). Grensene står i
// web/grensetall.js.
func klarFor(mm []Minutt, ned, opp float64) Klar {
	var ping, jit, tap []float64
	for _, m := range mm {
		if m.N == 0 || m.F {
			continue
		}
		tap = append(tap, float64(m.L))
		if p := max(m.A, m.B); p > 0 {
			ping, jit = append(ping, float64(p)), append(jit, float64(m.J))
		}
	}
	if len(tap) < grenseTall.Nok { // ett urolig minutt rett etter start skal ikke avgjøre
		return Klar{}
	}
	var sum float64
	for _, x := range tap {
		sum += x
	}
	l := sum / float64(len(tap))
	if len(ping) == 0 {
		return Klar{"nei", "nei", "nei"}
	}
	p, j := median(ping), median(jit)
	sa, sp, fi := grenseTall.Klar.Samtale, grenseTall.Klar.Spill, grenseTall.Klar.Film
	samtale := func(i int) bool {
		return p <= sa.Ping[i] && j <= sa.Jitter[i] && l <= sa.Tap[i] && (opp <= 0 || opp >= sa.Opp[i])
	}
	spill := func(i int) bool { return p <= sp.Ping[i] && j <= sp.Jitter[i] && l <= sp.Tap[i] }
	k := Klar{Samtale: trinn(samtale(0), samtale(1)), Spill: trinn(spill(0), spill(1))}
	if ned > 0 { // 4K trenger rundt 25 Mbit/s, og vanlig HD klarer seg med mye mindre
		k.Film = trinn(ned >= fi.Ned[0] && l <= fi.Tap[0], ned >= fi.Ned[1] && l <= fi.Tap[1])
	}
	return k
}

// Utsikt er været de neste tolv timene, og om det kan merkes på linja.
type Utsikt struct {
	Tittel string `json:"tittel"`
	Tekst  string `json:"tekst"`
	Merkes bool   `json:"merkes"`
}

func vaerUtsikt(tt []VaerTime, na int64) *Utsikt {
	tall := func(p *float64) float64 {
		if p == nil {
			return 0
		}
		return *p
	}
	slag := []struct {
		navn, tekst string
		merkes      bool
		slik        func(VaerTime) bool
	}{
		{"Torden", "Kan gi korte brudd", true, func(v VaerTime) bool { return strings.Contains(v.Sym, "thunder") }},
		{"Sterk vind", "Kan gi korte hakk", true, func(v VaerTime) bool { return tall(v.Kast) >= 20 || tall(v.Vind) >= 14 }},
		{"Kraftig regn", "Kan gi korte hakk", true, func(v VaerTime) bool { return tall(v.Nedbor) >= 4 && !erSno(v.Sym) }},
		{"Snø", "Kan gi korte hakk", true, func(v VaerTime) bool { return erSno(v.Sym) && tall(v.Nedbor) > 0 }},
		{"Regn", "Merkes som regel ikke på linja", false, func(v VaerTime) bool { return tall(v.Nedbor) >= 0.2 }},
	}
	var frem []VaerTime
	for _, v := range tt {
		if v.T > na-3600 && v.T <= na+12*3600 {
			frem = append(frem, v)
		}
	}
	if len(frem) == 0 {
		return nil
	}
	for _, s := range slag {
		for _, v := range frem {
			if !s.slik(v) {
				continue
			}
			naar := " nå"
			if v.T > na {
				naar = " fra kl. " + time.Unix(v.T, 0).Format("15")
			}
			return &Utsikt{s.navn + naar, s.tekst, s.merkes}
		}
	}
	return &Utsikt{"Rolig vær", fmt.Sprintf("De neste %d timene. Skal ikke merkes på linja", max(1, len(frem))), false}
}

// Dogn er pingen time for time de siste fire ukene, og timene linja er raskest og tregest.
type Dogn struct {
	Ping []float32 `json:"ping"` // 0 = målt for lite
	Best int       `json:"best"`
	Treg int       `json:"treg"`
	// Timer er hvor mange av døgnets timer som er målt. Norge er sant når tallene er for hele landet, til dine egne er klare.
	Timer int  `json:"timer"`
	Norge bool `json:"norge,omitempty"`
}

func dognet(mm []Minutt) *Dogn {
	d := &Dogn{Best: -1, Treg: -1}
	for h, x := range dogntimer(mm) {
		if x.N < 45 || x.Ping <= 0 {
			d.Ping = append(d.Ping, 0)
			continue
		}
		d.Timer++
		d.Ping = append(d.Ping, x.Ping)
		if d.Best < 0 || x.Ping < d.Ping[d.Best] {
			d.Best = h
		}
		if d.Treg < 0 || x.Ping > d.Ping[d.Treg] {
			d.Treg = h
		}
	}
	if d.Timer < 3 {
		return nil
	}
	return d
}

// Natt er timene fra midnatt til klokka sju.
type Natt struct {
	Paagaar bool    `json:"paagaar"`
	Maalt   int     `json:"maalt"` // minutter
	Antall  int     `json:"antall"`
	Ute     int64   `json:"ute"`
	Ping    float64 `json:"ping"`
	Oppd    bool    `json:"oppd"` // antennen fikk ny programvare
	Antenne bool    `json:"antenne"`
}

func natta(mm []Minutt, bb []Brudd, sw []int64, na time.Time) Natt {
	fra := midnatt(na).Unix()
	til := time.Date(na.Year(), na.Month(), na.Day(), 7, 0, 0, 0, na.Location()).Unix()
	n := Natt{Paagaar: na.Unix() < til}
	til = min(til, na.Unix())
	var ping []float64
	for _, m := range mm {
		if !innenfor(m.T, fra, til) || m.N == 0 {
			continue
		}
		n.Maalt++
		if m.A > 0 && !m.F {
			ping = append(ping, float64(m.A))
		}
	}
	if len(ping) > 0 {
		n.Ping = math.Round(median(ping))
	}
	b := bruddTall(bb, fra, til)
	n.Antall, n.Ute = b.Antall, b.Ute
	for _, t := range sw {
		n.Oppd = n.Oppd || innenfor(t, fra, til)
	}
	return n
}

// DelMnd er noen hele dager i en måned.
type DelMnd struct {
	Min   int     `json:"min"` // minutter målt
	Brudd int     `json:"brudd"`
	Data  float64 `json:"data"` // byte
}

// MotFor sammenligner de hele dagene som er gått denne måneden, med like mange i forrige.
type MotFor struct {
	Navn  string `json:"navn"`
	Dager int    `json:"dager"`
	Naa   DelMnd `json:"naa"`
	For   DelMnd `json:"for"`
}

func (l *Lager) delMnd(na, fra time.Time, dager int, trafikk []ForbrukTid) (d DelMnd) {
	til := fra.AddDate(0, 0, dager)
	l.hverMinutt(na, fra.Unix(), til.Unix(), func(m Minutt) {
		if m.N > 0 {
			d.Min++
		}
	})
	for _, b := range l.alleBrudd(fra.Unix()) {
		if b.S < til.Unix() && !b.Plan {
			d.Brudd++
		}
	}
	a, b := fra.Format("2006-01-02"), til.Format("2006-01-02")
	for _, t := range trafikk {
		if t.D >= a && t.D < b {
			d.Data += t.Ned + t.Opp
		}
	}
	return d
}

func (l *Lager) motFor(na time.Time, trafikk []ForbrukTid) *MotFor {
	fra := time.Date(na.Year(), na.Month(), 1, 0, 0, 0, 0, na.Location())
	forr := fra.AddDate(0, -1, 0)
	n := min(na.Day()-1, fra.AddDate(0, 0, -1).Day())
	if n < 1 {
		return nil
	}
	x := &MotFor{Navn: maanednvn[forr.Month()-1], Dager: n, Naa: l.delMnd(na, fra, n, trafikk), For: l.delMnd(na, forr, n, trafikk)}
	if x.For.Min == 0 {
		return nil
	}
	return x
}

// kronerIdag er det antennen har kostet i dag, med spotpris (støtten trukket fra) og nettleie. Gir -1 når det ikke er målt.
func (s *Strom) kronerIdag(na time.Time, st *StromStatus) float64 {
	if st == nil {
		return -1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.Dager)
	if n == 0 || s.Dager[n-1].D != na.Format("2006-01-02") {
		return -1
	}
	d := s.Dager[n-1]
	pris, har := st.KrSpotKwh, st.HarSpot
	if d.WhP > 0 {
		har = true
		mva := 1.25
		if st.Sone == "NO4" {
			mva = 1
		}
		pris = (d.Spot-d.Stot)/(d.WhP/1000)*mva + float64(st.Nett)/100
	}
	if !har { // spotprisen er ikke hentet. Er den hentet, kan den være null eller under
		pris = st.KrNorgeKwh
	}
	return d.Wh / 1000 * pris
}

// Det som bygger på mange dager, regnes ut én gang i minuttet, og månedene bare når dagen er ny.
var vindu struct {
	sync.Mutex
	l       *Lager
	nr      int64
	svar    map[string]any
	dag     string
	maaned  *MotFor
	regnetM bool
	utgave  int64 // stedet tallene gjelder, se antUtgave
}

// Kval er kvaliteten i dag: midtverdien av ping og jitter, og snittet av pakketapet. Min er minutter målt.
type Kval struct {
	Ping float64 `json:"ping"`
	Jit  float64 `json:"jit"`
	Tap  float64 `json:"tap"`
	Min  int     `json:"min"`
}

func kvalitetFor(mm []Minutt) Kval {
	var ping, jit []float64
	var k Kval
	for _, m := range mm {
		if m.N == 0 || m.F { // fartstester sprenger linja, og sier ikke noe om hverdagen
			continue
		}
		k.Min++
		k.Tap += float64(m.L)
		if m.A > 0 {
			ping, jit = append(ping, float64(m.A)), append(jit, float64(m.J))
		}
	}
	if k.Min > 0 {
		k.Tap /= float64(k.Min)
	}
	k.Ping, k.Jit = median(ping), median(jit)
	return k
}

// Tester sammenligner fartstestene den siste måneden. Bare tester over samme linje som den siste er med, så VPN og
// reservelinje ikke blandes med Starlink.
type Tester struct {
	N    int     `json:"n"`
	Ned  float64 `json:"ned"` // midtverdi
	Opp  float64 `json:"opp"`
	Topp float64 `json:"topp"` // raskeste ned
	Ping float64 `json:"ping"` // midtverdi uten last
	Last float64 `json:"last"` // pingen mens linja var full, i den siste testen
}

func testeneFor(ff []Fart, na int64) *Tester {
	if len(ff) == 0 {
		return nil
	}
	siste := ff[len(ff)-1]
	var ned, opp, ping []float64
	t := &Tester{Last: float64(max(siste.PNed, siste.POpp))}
	for _, f := range ff {
		if f.AL != siste.AL || f.T > na || f.Ned <= 0 {
			continue
		}
		t.N++
		ned, opp, t.Topp = append(ned, float64(f.Ned)), append(opp, float64(f.Opp)), max(t.Topp, float64(f.Ned))
		if f.Ping > 0 {
			ping = append(ping, float64(f.Ping))
		}
	}
	t.Ned, t.Opp, t.Ping = median(ned), median(opp), median(ping)
	return t
}

func (a *App) vinduTall(na time.Time) map[string]any {
	vindu.Lock()
	defer vindu.Unlock()
	t := na.Unix()
	if u := antUtgave.Load(); u != vindu.utgave { // brukeren er et annet sted nå
		vindu.svar, vindu.regnetM, vindu.utgave = nil, false, u
	}
	if vindu.l == a.lager && vindu.svar != nil && vindu.nr == t/60 {
		return vindu.svar
	}
	if dag := na.Format("2006-01-02"); vindu.l != a.lager || !vindu.regnetM || vindu.dag != dag {
		forbruket.mu.Lock()
		trafikk := append([]ForbrukTid(nil), forbruket.Dager...)
		forbruket.mu.Unlock()
		vindu.maaned, vindu.dag, vindu.regnetM = a.lager.motFor(na, trafikk), dag, true
	}
	fra30, idag := t-30*86400, midnatt(na).Unix()
	mm, bb := a.lager.minutter(fra30), a.lager.alleBrudd(fra30-86400)
	etter := func(fra int64) []Minutt {
		for i := range mm {
			if mm[i].T >= fra {
				return mm[i:]
			}
		}
		return nil
	}
	innsikt.mu.Lock()
	var sw []int64
	for _, x := range innsikt.Sw {
		sw = append(sw, x.Fra)
	}
	innsikt.mu.Unlock()
	naa, rekord := roligNaa(mm, bb, fra30, t)
	sn := a.lager.snittene(t)
	kf := fartForLinja(sn.fart7, sn.fartAL, a.ikkeStarlinkNaa()) // farten på linja som er i bruk nå
	forste := time.Date(na.Year(), na.Month(), 1, 0, 0, 0, 0, na.Location()).Unix()
	md := bruddTall(bb, forste, t)
	mndOppe := oppetid(etter(forste))
	d7, d30 := sn.oppetid["d7"], sn.oppetid["d30"]
	// Går trafikken en annen vei enn Starlink, viser vinduene linja som er i bruk, og sier fra om det.
	_, _, annen := a.lager.linjeNaa(idag, 30)
	if annen {
		mm, bb = a.lager.herMinutter(fra30), a.lager.herBrudd(fra30-86400)
		naa, rekord = roligNaa(mm, bb, fra30, t)
		d7, d30 = oppetid(etter(t-7*86400)), oppetid(mm)
	}
	natt := natta(etter(idag), bb, sw, na)
	natt.Antenne = len(sw) > 0
	dogn := dognet(etter(t - 28*86400))
	if dogn == nil {
		dogn = norgeLager.dogn()
	}
	ut := map[string]any{
		"kval": kvalitetFor(etter(idag)), "tester": testeneFor(a.lager.alleFart(fra30), t),
		"na": t, "midnatt": idag, "annen": annen, "brudd": bruddTall(bb, idag, t),
		"brudd7": bruddTall(bb, t-7*86400, t), "brudd30": bruddTall(bb, fra30, t),
		"rolig": map[string]int64{"naa": naa, "rekord": rekord},
		"oppe":  map[string]any{"idag": oppetid(etter(idag)), "d7": d7, "d30": d30},
		"klar":  klarFor(a.lager.alleMinutter(t-15*60), kf["ned"], kf["opp"]), // det du bruker nå, uansett linje
		"dogn":  dogn, "natt": natt,
		"mnd":  map[string]any{"oppe": mndOppe, "borte": borteFraStarlink(a.lager.herMinutter(forste)), "brudd": md.Antall, "ute": md.Ute, "mot": vindu.maaned, "dager": dageneFor(mm, bb, na)},
		"wifi": linjePunkter(etter(t-86400), "wifi", t-86400, 1800),
	}
	vindu.l, vindu.nr, vindu.svar = a.lager, t/60, ut
	return ut
}

func (a *App) apiVinduer(w http.ResponseWriter, r *http.Request) {
	na := time.Now()
	egen := fraMaskinen(r)
	ut := map[string]any{}
	for k, v := range a.vinduTall(na) {
		ut[k] = v
	}
	var timer []VaerTime
	if egen { // været der brukeren bor, vises bare på maskinen selv
		timer = egneTimer(na.Unix())
	}
	if len(timer) == 0 {
		for _, v := range hentVarsel(na.Unix()) {
			x := VaerTime{T: v.T, Temp: v.Temp, Nedbor: v.Nedbor, Vind: v.Vind}
			if v.Sym != nil {
				x.Sym = *v.Sym
			}
			timer = append(timer, x)
		}
	}
	ut["vaer"] = vaerUtsikt(timer, na.Unix())
	if a.serBruk(r) {
		igaar := midnatt(na).AddDate(0, 0, -1).Format("2006-01-02")
		forbruket.mu.Lock()
		for _, d := range forbruket.Dager {
			if d.D == igaar {
				ut["igaar"] = d.Ned + d.Opp
			}
		}
		forbruket.mu.Unlock()
		enheter.Lock()
		ut["enheter"] = len(enheter.liste)
		enheter.Unlock()
	}
	if m, ok := ut["mnd"].(map[string]any); ok && !a.serBruk(r) { // data mot forrige måned er forbruk
		ut["mnd"] = map[string]any{"oppe": m["oppe"], "brudd": m["brudd"], "ute": m["ute"], "dager": m["dager"]}
	}
	if !egen {
		delete(ut, "wifi")
	}
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()
	ut["kr"] = stromen.kronerIdag(na, a.stromStatus(cfg))
	svarJSON(w, ut)
}
