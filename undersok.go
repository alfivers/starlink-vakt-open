package main

// Undersøkelsen (0.8.5): «Finn ut hvorfor nettet er tregt». Brukeren svarer på fire spørsmål, og programmet setter
// sammen en rapport av det som alt er målt, pluss ett ferskt øyeblikk fra Wi-Fi og antennen. Dommen vises med en gang
// og bygger bare på tall. Ingenting sendes før brukeren har sett hele rapporten, skrevet e-postadressen sin og krysset
// av. Da sendes nøyaktig den rapporten som ble vist. Rapporten har aldri navn på nett, enhetsnavn, MAC- eller
// IP-adresser, posisjon, brukernavn eller maskinnavn: se rensUndersok. Programmet bare leser.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	undersokFersk       = 30 * 60 // sekunder: så lenge etter at rapporten ble vist, kan den sendes
	undersokKroppMaks   = 60000   // byte: hele sendingen må være mindre enn dette
	undersokRapportMaks = 45000   // tegn
	undersokDomMaks     = 2000    // tegn
	undersokEndretMaks  = 300     // tegn i fritekstsvaret
	undersokMinst       = 30      // målte minutter som må til før dommen sier hvor feilen ligger
	undersokKuttet      = "\n… (forkortet)"
	undersokIkkeMed     = "Dette er IKKE med: navn på trådløse nett, enhetsnavn, MAC- og IP-adresser, posisjon og adresse, nettsider, filer, passord, brukernavn og maskinnavn."
)

// undersokMottak er adressen rapporten sendes til. En variabel, så testene kan sette inn sin egen.
var undersokMottak = mottak

// Det som leses ferskt. Variabler, så testene ikke spør maskinen, antennen eller nettet.
var (
	undersokLesWifi  = lesWifi
	undersokLesDish  = hentDish
	undersokNabonett = wifiNett
	undersokLesPC    = lesUndersokPC
	undersokPaaKabel = gaarPaaKabel
	undersokVirtuelt = func() (virtuelt, funnet bool) {
		if k := utKortet(); k != nil {
			return virtueltKort(k.Name), true
		}
		return false, false
	}
)

var (
	undersokHva  = map[string]string{"alt": "alt", "video": "video og strømming", "spill": "spill", "jobb": "jobb og møter", "annet": "annet"}
	undersokHvem = map[string]string{"en": "denne maskinen", "flere": "flere enheter", "vet-ikke": "vet ikke"}
	undersokNaar = map[string]string{"idag": "i dag", "uke": "den siste uka", "lenge": "lenge siden", "vet-ikke": "vet ikke"}
	nettNorsk    = map[string]string{"": "Starlink (ikke valgt, antatt)", "sl": "Starlink", "fiber": "fiber", "mobil": "mobilt bredbånd eller 5G", "kabel": "kabel eller DSL", "annet": "annet nett"}
)

// undersokSvar er svarene på de fire spørsmålene.
type undersokSvar struct {
	Hva    string `json:"hva"`
	Hvem   string `json:"hvem"`
	Naar   string `json:"naar"`
	Endret string `json:"endret"`
}

// undersokDom er det brukeren får se med en gang.
type undersokDom struct {
	Konklusjon string   `json:"konklusjon"`
	Bra        []string `json:"bra"`
	Greit      []string `json:"greit"`
	IkkeBra    []string `json:"ikke_bra"`
	Tiltak     []string `json:"tiltak"` // høyst tre, viktigste først
}

// undersokSak er den siste undersøkelsen brukeren fikk se. Det er den, og ingen annen, som kan sendes.
type undersokSak struct {
	tid     int64
	svar    undersokSvar
	dom     undersokDom
	rapport string
}

// undersokTall er tallene dommen bygger på. Alt her er målt. Ingenting er gjettet.
type undersokTall struct {
	Svar     undersokSvar
	Starlink bool
	Nett     string // nettypen brukeren har valgt, til grensene
	Reserve  bool   // trafikken går en annen vei enn Starlink akkurat nå

	Minutter                     int // målte minutter det siste døgnet
	Ping, Jitter, Tap            float64
	Brudd, BruddSek              int
	HindringSek, LokalSek        int // av bruddtiden: hindring i sikten, og hjemmenettet
	RuterMin                     int // minutter uten brudd den siste timen der ruteren ble målt
	RuterMs, RuterTap, NettTap   float64
	PopMin                       int // minutter den siste timen der antennen ble lest
	PopTap                       float64
	Kabel                        bool
	Wifi                         *Wifi
	NaboSamme, NaboSterke        int // andre nett på samme kanal, og hvor mange av dem som er sterke
	MeshBytter                   int // bytter av tilgangspunkt det siste døgnet
	Dish                         *DishStatus
	BruktNed, BruktOpp           int // høyeste sekund det siste døgnet, i prosent av det fartstestene har vist
	BruktOk                      bool
	FartNed, FartOpp             float64 // median av fartstestene siste 7 dager
	FartN                        int
	Plan                         string
	DnsMs                        float64
	antenneIkkeLest, lokalSlaaAv bool
}

// fartNedre er den laveste farten ned Starlink oppgir for abonnementet, i Mbit/s (Starlink Specifications, desember 2026).
func fartNedre(plan string) float64 {
	if plan == "roam" {
		return 65
	}
	return 80
}

// ---------- Rensing ----------

var (
	undersokMac   = regexp.MustCompile(`\b[0-9a-fA-F]{2}(?:[:-][0-9a-fA-F]{2}){5}\b`)
	undersokEpost = regexp.MustCompile(`[\pL\pN._%+\-]+@[\pL\pN.\-]+\.\pL{2,}`)
)

// rensUndersok tar bort alt som kan peke ut en person eller en maskin: brukernavn, maskinnavn og hjemmemappe
// (personlig), MAC-adresser med kolon eller bindestrek, e-postadresser, IP-adresser, lange nøkler og styretegn.
// Klokkeslett (14:05), versjoner (2026.11.3) og programvarenavn fra antennen står igjen. Kjøres på hele rapporten
// og på fritekstsvaret, før noe vises eller sendes.
func rensUndersok(tekst string, personlig []string) string {
	pp := slices.Clone(personlig)
	sort.Slice(pp, func(i, j int) bool { return len(pp[i]) > len(pp[j]) }) // hjemmemappa før brukernavnet inni den
	for _, p := range pp {
		if len(p) > 2 {
			tekst = fjernOrd(tekst, p)
		}
	}
	tekst = undersokMac.ReplaceAllString(tekst, "[adresse]")
	tekst = undersokEpost.ReplaceAllString(tekst, "[e-post]")
	tekst = krasjHex.ReplaceAllString(krasjIP.ReplaceAllString(tekst, "[adresse]"), "[fjernet]")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError:
			return -1
		}
		return r
	}, tekst)
}

// fjernOrd bytter ut ordet der det står for seg selv, uansett store og små bokstaver. Heter brukeren «bruker»,
// skal ikke «brukernavn» bli ødelagt.
func fjernOrd(tekst, ord string) string {
	re, err := regexp.Compile(`(?i)` + regexp.QuoteMeta(ord))
	if err != nil {
		return tekst
	}
	iOrd := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	var ut strings.Builder
	fra := 0
	for _, m := range re.FindAllStringIndex(tekst, -1) {
		foran, _ := utf8.DecodeLastRuneInString(tekst[:m[0]])
		etter, _ := utf8.DecodeRuneInString(tekst[m[1]:])
		if (m[0] > 0 && iOrd(foran)) || (m[1] < len(tekst) && iOrd(etter)) {
			continue
		}
		ut.WriteString(tekst[fra:m[0]])
		ut.WriteString("[fjernet]")
		fra = m[1]
	}
	ut.WriteString(tekst[fra:])
	return ut.String()
}

// rensFritekst gjør brukerens egne ord klare: én linje, uten adresser og navn, høyst 300 tegn.
func rensFritekst(s string, personlig []string) string {
	s = strings.Join(strings.Fields(rensUndersok(strings.ReplaceAll(s, "\n", " "), personlig)), " ")
	if r := []rune(s); len(r) > undersokEndretMaks {
		s = string(r[:undersokEndretMaks])
	}
	return s
}

// ---------- PC-en ----------

// undersokDriver er det «netsh wlan show drivers» sier om det trådløse kortet. Bare disse feltene plukkes ut.
type undersokDriver struct {
	Kort       string // beskrivelsen av kortet
	Leverandor string
	Versjon    string
	Dato       string
	Radio      []string // 802.11n, 802.11ac …
}

// undersokPC er det rapporten sier om maskinen. Tomme felt betyr ukjent.
type undersokPC struct {
	OS         string
	Driver     *undersokDriver
	DriverMerk string // hvorfor driveren ikke er lest
}

var (
	uVersjon = regexp.MustCompile(`^\d+(?:\.\d+){1,4}$`)
	uDato    = regexp.MustCompile(`^(?:(?:19|20)\d{2}[-./]\d{1,2}[-./]\d{1,2}|\d{1,2}[-./]\d{1,2}[-./](?:19|20)\d{2})$`) // året har alltid fire sifre: 5.1.22 er en versjon
	uRadio   = regexp.MustCompile(`802\.11[a-z]{1,2}`)
	uWinVer  = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)(?:\.(\d+))?`)
)

// tolkNetshDrivere leser utdataene fra «netsh wlan show drivers». Ledetekstene følger språket i Windows, så de brukes
// ikke: versjonen kjennes på tallene, datoen på formen og radiotypene på «802.11». De to første linjene er kortet og
// leverandøren. Bare det første kortet leses. Gir nil når det ikke står noe kort der.
func tolkNetshDrivere(tekst string) *undersokDriver {
	d := &undersokDriver{}
	nr := 0
	for _, linje := range strings.Split(tekst, "\n") {
		i := strings.Index(linje, " : ")
		if i < 0 {
			continue
		}
		verdi := uRen(linje[i+3:], 80)
		if strings.TrimSpace(linje[:i]) == "" || verdi == "" {
			continue
		}
		switch {
		case erRadioliste(verdi):
			if d.Radio != nil {
				return d // neste kort: det første er lest ferdig
			}
			d.Radio = uRadio.FindAllString(verdi, 12)
		case uDato.MatchString(verdi):
			if d.Dato == "" {
				d.Dato = verdi
			}
		case uVersjon.MatchString(verdi):
			if d.Versjon == "" {
				d.Versjon = verdi
			}
		case nr == 0:
			d.Kort = verdi
		case nr == 1:
			d.Leverandor = verdi
		}
		nr++
	}
	if d.Versjon == "" && d.Radio == nil {
		return nil
	}
	return d
}

// wifiStandard er den nyeste standarden kortet støtter.
func wifiStandard(radio []string) string {
	for _, x := range [][2]string{{"802.11be", "Wi-Fi 7"}, {"802.11ax", "Wi-Fi 6"}, {"802.11ac", "Wi-Fi 5"}, {"802.11n", "Wi-Fi 4"}} {
		if slices.Contains(radio, x[0]) {
			return x[1]
		}
	}
	return ""
}

// tolkWinVer leser «Microsoft Windows [Version 10.0.26200.1234]» (teksten rundt følger språket).
func tolkWinVer(s string) string {
	m := uWinVer.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	hoved, _ := strconv.Atoi(m[1])
	bygg, _ := strconv.Atoi(m[3])
	navn := "Windows " + m[1] + "." + m[2]
	switch {
	case hoved == 10 && bygg >= 22000:
		navn = "Windows 11"
	case hoved == 10:
		navn = "Windows 10"
	}
	navn += ", bygg " + m[3]
	if m[4] != "" {
		navn += "." + m[4]
	}
	return navn
}

// uRen gjør en verdi fra systemet til ren tekst på én linje.
func uRen(s string, maks int) string {
	return rensTekst(strings.ToValidUTF8(s, ""), maks)
}

var pcHusket struct {
	sync.Mutex
	pc  undersokPC
	til time.Time
}

// pcInfo leser maskinen høyst én gang i timen: verken systemet eller driveren endrer seg oftere.
func pcInfo() undersokPC {
	pcHusket.Lock()
	defer pcHusket.Unlock()
	if time.Now().Before(pcHusket.til) {
		return pcHusket.pc
	}
	pcHusket.pc, pcHusket.til = undersokLesPC(), time.Now().Add(time.Hour)
	return pcHusket.pc
}

// ---------- Tall og tekst ----------

// uN skriver et tall med komma, slik rapporten ellers er på norsk.
func uN(v float64, des int) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', des, 64), ".", ",", 1)
}

func uTid(t int64) string { return time.Unix(t, 0).Format("02.01. 15:04") }

type undersokSkriver struct {
	b       strings.Builder
	mangler []string
}

func (s *undersokSkriver) hode(t string) { s.b.WriteString("\n== " + t + " ==\n") }

func (s *undersokSkriver) l(format string, a ...any) {
	if len(a) == 0 {
		s.b.WriteString(format + "\n")
		return
	}
	fmt.Fprintf(&s.b, format+"\n", a...)
}

func (s *undersokSkriver) mangl(t string) { s.mangler = append(s.mangler, t) }

// ---------- Rapporten ----------

// byggUndersok setter sammen rapporten og tallene dommen bygger på. Bruker det som alt er målt, og leser Wi-Fi,
// nabonett, maskinen og antennen én gang. Venter aldri lenge: alt som leses, har korte tidsgrenser.
func (a *App) byggUndersok(ctx context.Context, svar undersokSvar, naa time.Time) (undersokTall, string) {
	t := naa.Unix()
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()
	starlink := cfg.Nett == "" || cfg.Nett == "sl"
	tt := undersokTall{Svar: svar, Starlink: starlink, Nett: cfg.Nett, lokalSlaaAv: cfg.LokalAv, Plan: cfg.Plan}

	// Det som må leses nå, leses samtidig.
	var pc undersokPC
	var nabo string
	var wf *Wifi
	var wg sync.WaitGroup
	wg.Go(func() { pc = pcInfo() })
	wg.Go(func() { nabo = undersokNabonett() })
	wg.Go(func() { wf = undersokLesWifi() })
	lok := a.lokalMedSml()
	dish := lok.Dish
	if starlink && !cfg.LokalAv && cfg.VilkarNr >= vilkarNr && (dish == nil || t-dish.Tid > 30) {
		a.lokal.mu.Lock()
		web := a.lokal.web
		a.lokal.mu.Unlock()
		c, avbryt := context.WithTimeout(ctx, 3*time.Second)
		if d, err := undersokLesDish(c, web); err == nil {
			dish = &d
		}
		avbryt()
	}
	wg.Wait()
	tt.Kabel = cfg.Tilkobling == "kabel" || (cfg.Tilkobling == "" && undersokPaaKabel())
	if wf = medTilkobling(cfg.Tilkobling, wf); tt.Kabel {
		wf = nil
	}
	tt.Wifi = wf
	if !starlink {
		dish = nil
	}
	tt.Dish = dish

	var s undersokSkriver
	s.l("UNDERSØKELSE FRA STARLINK-VAKT")
	s.l("Versjon: %s (%s)", versjon, osNavn())
	s.l("Laget: %s", naa.Format("02.01.2006 15:04"))
	s.l("Nett: %s", nettNorsk[cfg.Nett])
	if cfg.Plan != "" {
		s.l("Abonnement: %s", cfg.Plan)
	}
	if cfg.Kit != "" {
		s.l("Utstyr: %s", cfg.Kit)
	}

	s.hode("SVARENE FRA BRUKEREN")
	s.l("Hva er tregt: %s", undersokHva[svar.Hva])
	s.l("Én enhet eller alle: %s", undersokHvem[svar.Hvem])
	s.l("Når startet det: %s", undersokNaar[svar.Naar])
	if svar.Endret != "" {
		s.l("Har noe endret seg nylig (brukerens egne ord): «%s»", svar.Endret)
	} else {
		s.l("Har noe endret seg nylig: ikke svart")
	}

	// ----- Linja -----
	mm := a.lager.minutter(t - 86400)
	bb := utenMerknad(a.lager.alleBrudd(t - 86400)) // brukerens egne merknader skal aldri med
	var ping []float64
	var jit, tap float64
	var rm []float64
	var rtap, ntap, ptap float64
	var nNett int
	for _, m := range mm {
		if m.A > 0 && !m.F {
			ping = append(ping, float64(m.A))
		}
		jit += float64(m.J)
		tap += float64(m.L)
		if m.T < t-3600 || m.O > 0 {
			continue // den siste timen, uten minuttene med brudd: der er alt borte uansett
		}
		ntap += float64(m.L)
		nNett++
		if m.RN {
			if m.R > 0 {
				rm = append(rm, float64(m.R))
			}
			rtap += float64(m.RL)
			tt.RuterMin++
		}
		if m.DN {
			ptap += float64(m.PD)
			tt.PopMin++
		}
	}
	tt.Minutter = len(mm)
	if tt.Minutter > 0 {
		tt.Ping, tt.Jitter, tt.Tap = median(ping), jit/float64(tt.Minutter), tap/float64(tt.Minutter)
	}
	if tt.RuterMin > 0 {
		tt.RuterMs, tt.RuterTap = median(rm), rtap/float64(tt.RuterMin)
	}
	if nNett > 0 {
		tt.NettTap = ntap / float64(nNett)
	}
	if tt.PopMin > 0 {
		tt.PopTap = ptap / float64(tt.PopMin)
	}
	for _, b := range bb {
		tt.Brudd++
		tt.BruddSek += b.D
		switch b.K {
		case "hindring":
			tt.HindringSek += b.D
		case "lokal":
			tt.LokalSek += b.D
		}
	}

	s.hode("LINJA, SISTE 24 TIMER")
	if tt.Minutter == 0 {
		s.l("Ingen målinger det siste døgnet.")
		s.mangl("målinger av linja det siste døgnet")
	} else {
		s.l("Målte minutter: %d. Ping (median): %s ms. Jitter (snitt): %s ms. Pakketap (snitt): %s %%. Brudd: %d, til sammen %s.",
			tt.Minutter, uN(tt.Ping, 0), uN(tt.Jitter, 1), uN(tt.Tap, 2), tt.Brudd, varselVarighet(tt.BruddSek))
		s.l("Time for time:")
		for _, x := range timer(mm) {
			linje := fmt.Sprintf("  %s kl. %02d: ping %s ms, jitter %s ms, tap %s %%, nede %d s", time.Unix(x.T, 0).Format("02.01."), time.Unix(x.T, 0).Hour(),
				uN(float64(x.A), 0), uN(float64(x.J), 1), uN(float64(x.L), 1), x.O)
			if x.O > 0 {
				oh, on, oa, ol, ou := aarsakSekunder(bb, x.T)
				var deler []string
				for _, y := range []struct {
					n   string
					sek int
				}{{"hindring", oh}, {"Starlink-nettet", on}, {"antennen selv", oa}, {"hjemmenettet", ol}, {"etter ruteren", ou}} {
					if y.sek > 0 {
						deler = append(deler, fmt.Sprintf("%s %d s", y.n, y.sek))
					}
				}
				if len(deler) > 0 {
					linje += " (" + strings.Join(deler, ", ") + ")"
				}
			}
			if x.R > 0 || x.RL > 0 {
				linje += fmt.Sprintf(", ruter %s ms og %s %% tap", uN(float64(x.R), 0), uN(float64(x.RL), 1))
			}
			if x.H != nil {
				linje += fmt.Sprintf(", hindring %s %%", uN(float64(*x.H), 2))
			}
			s.l(linje)
		}
	}
	if len(bb) > 0 {
		s.l("Brudd det siste døgnet:")
		for i, b := range bb {
			if i >= 40 {
				s.l("  … og %d til", len(bb)-i)
				break
			}
			linje := fmt.Sprintf("  %s, varte %s, årsak: %s", uTid(b.S), varselVarighet(b.D), aarsakNorsk(b.K))
			if b.KD != "" {
				linje += " (antennens kode " + uRen(b.KD, 30) + ")"
			}
			s.l(linje)
		}
	}

	s.hode("LINJA, SISTE 7 DAGER")
	mm7, bb7 := a.lager.minutter(t-7*86400), a.lager.alleBrudd(t-7*86400)
	if len(mm7) == 0 {
		s.l("Ingen målinger.")
	} else {
		lt := linjeTall(mm7, bb7, t-7*86400, t+1)
		s.l("Målte minutter: %d. Ping (median): %s ms. Jitter: %s ms. Pakketap: %s %%. Brudd utenfor hjemmenettet: %d, til sammen %s.",
			lt.Min, uN(lt.Ping, 0), uN(lt.Jitter, 1), uN(lt.Tap, 2), lt.Brudd, varselVarighet(lt.Ute))
		for _, d := range dager(mm7) {
			s.l("  %s: %d minutter målt, nede %d s, tap %s %%", d.D, d.Min, d.Brudd, uN(float64(d.Tap), 2))
		}
		sn := a.lager.snittene(t)
		for _, x := range [][2]string{{"d1", "siste døgn"}, {"d7", "7 dager"}, {"d30", "30 dager"}} {
			if v, ok := sn.oppetid[x[0]].(float64); ok {
				s.l("Oppetid %s: %s %%", x[1], uN(v, 3))
			}
		}
	}

	s.hode("FARTSTESTER, SISTE 7 DAGER")
	ff := a.lager.alleFart(t - 7*86400)
	if len(ff) == 0 {
		s.l("Ingen fartstester.")
		s.mangl("fartstester (ingen er kjørt siste 7 dager)")
	}
	for i, f := range ff {
		if n := len(ff); n > 30 && i < n-30 {
			continue
		}
		linje := fmt.Sprintf("  %s – %s Mbit/s ned, %s Mbit/s opp, ping %s ms", uTid(f.T), uN(float64(f.Ned), 0), uN(float64(f.Opp), 0), uN(float64(f.Ping), 0))
		if f.PNed > 0 {
			linje += fmt.Sprintf(", ping under nedlasting %s ms", uN(float64(f.PNed), 0))
		}
		if f.POpp > 0 {
			linje += fmt.Sprintf(", ping under opplasting %s ms", uN(float64(f.POpp), 0))
		}
		if f.AL {
			linje += ", gikk over en reservelinje"
		}
		s.l(linje)
	}
	tt.FartNed, tt.FartOpp, tt.FartN = a.linjeKap(t)
	if tt.FartN > 0 {
		s.l("Median: %s Mbit/s ned og %s Mbit/s opp (%d tester, uten dem over reservelinje).", uN(tt.FartNed, 0), uN(tt.FartOpp, 0), tt.FartN)
	}
	if starlink {
		forbruket.mu.Lock()
		tt.BruktNed, tt.BruktOpp, tt.BruktOk = bruktAvLinja(forbruket.Timer, t-86400, tt.FartNed, tt.FartOpp)
		forbruket.mu.Unlock()
		if tt.BruktOk {
			s.l("Brukt av linja: det høyeste sekundet siste døgn var %d %% av farten ned og %d %% av farten opp (mot medianen av fartstestene).", tt.BruktNed, tt.BruktOpp)
		} else {
			s.l("Brukt av linja: ikke målt.")
			s.mangl("hvor mye av linja huset bruker (krever antennen og minst én fartstest)")
		}
	}

	// ----- Hvert ledd -----
	s.hode("HVERT LEDD PÅ VEIEN UT")
	if cfg.LokalAv {
		s.l("Måling av hjemmenettet er slått av under Innstillinger.")
		s.mangl("ruteren og leddene i hjemmenettet (målingen er slått av)")
	} else {
		sett := 0
		for _, l := range lok.Vei {
			if !l.Sett {
				continue
			}
			sett++
			navn := l.Navn
			if l.Merke != "" {
				navn += " (ser ut som " + l.Merke + ")"
			}
			s.l("  %s: %s ms nå, tap %s %%, jitter %s ms (%d pinger)", navn, uN(float64(l.Ms), 1), uN(float64(l.Tap), 1), uN(float64(l.Jit), 1), l.N)
			if l.Adr == starlinkPunkt {
				s.l("  Linja går gjennom delt adresse hos Starlink (CGNAT).")
			}
		}
		if sett == 0 {
			s.l("Ingen ledd har svart ennå. Ruteren nå: %s ms.", uN(float64(lok.RuterMs), 1))
		}
		if tt.RuterMin > 0 {
			s.l("Ruteren den siste timen (%d minutter): %s ms (median), %s %% tap. Mot internett i de samme minuttene: %s %% tap.", tt.RuterMin, uN(tt.RuterMs, 1), uN(tt.RuterTap, 1), uN(tt.NettTap, 1))
		} else {
			s.mangl("ruterens svartid den siste timen")
		}
	}
	if dish != nil {
		s.l("Antennens egen ping til Starlink-punktet: %s ms nå, %s %% tap nå.", uN(float64(dish.PopPing), 0), uN(float64(dish.PopTap), 1))
		if tt.PopMin > 0 {
			s.l("Tap fra antennen til Starlink-punktet den siste timen: %s %% (%d minutter).", uN(tt.PopTap, 1), tt.PopMin)
		}
	}

	// ----- DNS og IPv6 -----
	s.hode("NAVNEOPPSLAG (DNS) OG IPV6")
	eks := ekstra.status()
	tt.DnsMs = tall(eks["dns_ms"])
	s.l("Navneoppslag sist: %s ms. Kryptert tilkobling til vg.no: %s ms. IPv6: %s.", uN(tt.DnsMs, 0), uN(tall(eks["tls_ms"]), 0), ellers(fmt.Sprint(eks["ipv6"]), "ukjent"))
	if d := dnsSist.status(); d != nil { // adressen til navnetjeneren tas aldri med
		hvem := ellers(d.Hvem, "ukjent")
		if d.Ruter {
			hvem += ", spurt gjennom ruteren"
		}
		s.l("Navnetjener: %s. Skadevarefilter: %s. Svartid: %s ms. Direkte hos Cloudflare: %s ms. Oppslag over IPv6: %s.", hvem, jaNei(d.Filter), uN(float64(d.Ms), 0), uN(float64(d.CfMs), 0), ellers(d.V6, "ikke prøvd"))
	} else {
		s.mangl("hvem som svarer på navneoppslag")
	}
	if v := toVeier(mm7); v != nil {
		s.l("IPv4 mot IPv6, 7 dager (%d minutter): IPv4 %s ms og %s %% uten svar, IPv6 %s ms og %s %% uten svar. %s", v.N, uN(v.V4, 1), uN(v.Tap4, 2), uN(v.V6, 1), uN(v.Tap6, 2), v.Dom)
	}

	// ----- Reservelinje og VPN -----
	s.hode("RESERVELINJE OG VPN")
	paa, fra := reserven.naa()
	tt.Reserve = starlink && (paa || a.annenLinje())
	switch {
	case !starlink:
		s.l("Ikke vurdert: gjelder bare Starlink.")
	case paa:
		s.l("Trafikken går en annen vei enn Starlink nå, siden %s.", uTid(fra))
	case tt.Reserve:
		s.l("Antennen er uten nett, men pingene svarer: trafikken går trolig en annen vei enn Starlink nå.")
	default:
		s.l("Trafikken går ut via Starlink.")
	}
	if virtuelt, funnet := undersokVirtuelt(); funnet {
		s.l("Trafikken går ut gjennom et virtuelt nettverkskort (VPN eller lignende): %s.", jaNei(virtuelt))
	} else {
		s.mangl("om trafikken går gjennom VPN")
	}

	// ----- Wi-Fi -----
	s.hode("WI-FI")
	switch {
	case tt.Kabel:
		s.l("Maskinen går på kabel. Wi-Fi-signalet er derfor ikke lest.")
	case wf == nil:
		s.l("Fant ingen trådløs forbindelse, og heller ikke sikkert kabel.")
		s.mangl("Wi-Fi-signalet (ikke funnet)")
	case wf.Ukjent || wf.Signal <= 0:
		s.l("Maskinen går trådløst, men signalet kunne ikke leses.")
		s.mangl("Wi-Fi-signalet (kunne ikke leses på denne maskinen)")
	default:
		linje := fmt.Sprintf("Signal: %d %%.", wf.Signal)
		if wf.Baand != "" {
			linje += " Bånd: " + wf.Baand + "."
		}
		if wf.Kanal > 0 {
			linje += fmt.Sprintf(" Kanal: %d.", wf.Kanal)
		}
		if wf.Fart > 0 {
			linje += fmt.Sprintf(" Koblingshastighet: %d Mbit/s.", wf.Fart)
		}
		s.l(linje)
	}
	if kk := tolkKanaler(nabo); len(kk) > 0 {
		alle := 0
		for _, k := range kk {
			alle += k.Antall
			if wf != nil && wf.Kanal > 0 && k.Kanal == wf.Kanal {
				// Maskinens eget tilgangspunkt står også i lista, så det trekkes fra.
				tt.NaboSamme, tt.NaboSterke = max(0, k.Antall-1), max(0, k.Sterke-1)
			}
		}
		s.l("Trådløse nett maskinen hører: %d (bare antall per kanal, ingen navn).", alle)
		if wf != nil && wf.Kanal > 0 {
			s.l("Andre nett på samme kanal (%d): %d, av dem %d sterke (over 50 %%).", wf.Kanal, tt.NaboSamme, tt.NaboSterke)
		}
		sort.SliceStable(kk, func(i, j int) bool { return kk[i].Antall > kk[j].Antall })
		for _, k := range kk[:min(3, len(kk))] {
			s.l("  Kanal %d: %d nett, %d sterke", k.Kanal, k.Antall, k.Sterke)
		}
	} else if !tt.Kabel {
		s.mangl("nabonett per kanal (lista kunne ikke leses)")
	}
	mesh.Lock()
	for i, b := range mesh.bytter {
		if i > 0 && b.T >= t-86400 {
			tt.MeshBytter++
		}
	}
	harMesh := len(mesh.bytter) > 0
	mesh.Unlock()
	if harMesh {
		s.l("Bytter mellom tilgangspunkter (mesh) det siste døgnet, mens oversikten har vært åpen: %d.", tt.MeshBytter)
	}
	if ks := a.kobleStatus().Res; len(ks) > 0 {
		for _, x := range [][2]string{{"kabel", "kabel"}, {"wifi", "Wi-Fi"}} {
			if k, ok := ks[x[0]]; ok && k.T > 0 {
				s.l("Brukerens egen test på %s (%s): ruter %s ms, internett %s ms, jitter %s ms, tap %s %%.", x[1], uTid(k.T), uN(k.Ruter, 1), uN(k.Nett, 1), uN(k.Jit, 1), uN(k.Tap, 1))
			}
		}
	}

	// ----- PC-en -----
	s.hode("MASKINEN")
	s.l("Operativsystem: %s (%s)", ellers(uRen(pc.OS, 80), "ukjent"), osNavn())
	if pc.OS == "" {
		s.mangl("versjonen av operativsystemet")
	}
	if d := pc.Driver; d != nil {
		s.l("Trådløst nettverkskort: %s. Leverandør: %s.", ellers(d.Kort, "ukjent"), ellers(d.Leverandor, "ukjent"))
		drv := "ukjent"
		if d.Versjon != "" {
			drv = "v" + d.Versjon
		}
		s.l("Driver: %s, datert %s.", drv, ellers(d.Dato, "ukjent"))
		if len(d.Radio) > 0 {
			s.l("Kortet støtter: %s. Nyeste standard: %s.", strings.Join(d.Radio, ", "), ellers(wifiStandard(d.Radio), "eldre enn Wi-Fi 4"))
		}
	} else {
		s.l("Trådløst nettverkskort og driver: %s.", ellers(pc.DriverMerk, "ukjent"))
		s.mangl("nettverkskort og driver (" + ellers(pc.DriverMerk, "ukjent") + ")")
	}
	s.mangl("prosessor, minne, pakkestørrelse (MTU), strømsparing på nettverkskortet, virusvern og brannmur (leses ikke i denne versjonen)")

	// ----- Antennen -----
	s.hode("ANTENNEN")
	switch {
	case !starlink:
		s.l("Hoppet over: brukeren har oppgitt at nettet ikke er Starlink.")
	case dish == nil:
		tt.antenneIkkeLest = true
		s.l("Antennen ble ikke lest (%s).", ellers(uRen(lok.DishFeil, 80), ellers(map[bool]string{true: "målingen av hjemmenettet er slått av"}[cfg.LokalAv], "den svarte ikke")))
		s.mangl("alt fra antennen: sikt, signal, programvare og bruddlogg")
	default:
		a.undersokAntenne(&s, dish, lok, t)
	}

	// ----- Ruteren og enhetene -----
	undersokMer(&s, mm, a.lager.minutter(t-28*86400), lok.Srut, hendelser.alle(), t, starlink)
	s.hode("ENHETENE")
	enheter.Lock()
	antall, lest := len(enheter.liste), enheter.tid
	enheter.Unlock()
	if lest > 0 {
		s.l("Enheter maskinen har sett på hjemmenettet (%s): %d. Bare antallet, ingen navn.", uTid(lest), antall)
	} else {
		s.l("Antall enheter på hjemmenettet: ikke talt.")
	}

	// ----- Vær -----
	s.hode("VÆRET I KOMMUNEN, SISTE DØGN")
	if vv := a.lager.alleVaer(t - 86400); len(vv) > 0 {
		var temp, vind, nedbor []float64
		var sum float64
		for _, v := range vv {
			if v.Temp != nil {
				temp = append(temp, *v.Temp)
			}
			if v.Vind != nil {
				vind = append(vind, *v.Vind)
			}
			if v.Nedbor != nil {
				nedbor = append(nedbor, *v.Nedbor)
				sum += *v.Nedbor
			}
		}
		if len(temp) > 0 {
			s.l("Temperatur: fra %s til %s grader.", uN(slices.Min(temp), 0), uN(slices.Max(temp), 0))
		}
		if len(vind) > 0 {
			s.l("Vind: fra %s til %s m/s.", uN(slices.Min(vind), 0), uN(slices.Max(vind), 0))
		}
		if len(nedbor) > 0 {
			s.l("Nedbør: %s mm til sammen, høyst %s mm på én time.", uN(sum, 1), uN(slices.Max(nedbor), 1))
		}
	} else {
		s.l("Ikke hentet.")
		s.mangl("været (hentes bare når målingene deles)")
	}

	s.hode("OM RAPPORTEN")
	s.l(undersokIkkeMed)
	s.l("Mangler i denne rapporten:")
	for _, m := range s.mangler {
		s.l("  - %s", m)
	}
	return tt, strings.TrimSpace(s.b.String())
}

// undersokAntenne skriver det antennen selv oppgir. Aldri posisjon, kompassretning, høydevinkel eller enhetens ID.
func (a *App) undersokAntenne(s *undersokSkriver, d *DishStatus, lok LokalStatus, t int64) {
	s.l("Maskinvare: %s. Programvare: %s.", ellers(uRen(d.Hw, 60), "ukjent"), ellers(uRen(d.Sw, 100), "ukjent"))
	if d.Oppe > 0 {
		linje := fmt.Sprintf("Oppetid: %s.", uLenge(int64(d.Oppe)))
		if d.Oppstart != "" {
			linje += " Årsak til siste omstart: " + d.Oppstart + "."
		}
		s.l(linje)
	}
	s.l("Hindring: sikten er hindret %s %% av tiden. Hindret akkurat nå: %s.", uN(float64(d.Hindring), 2), jaNei(d.HindretNaa))
	if d.HindrMaalt > 0 {
		s.l("Sikten er målt i %s. Typisk hindring varer %s s, med %s s mellom.", uLenge(int64(d.HindrMaalt)), uN(float64(d.HindrSek), 1), uN(float64(d.HindrMellom), 0))
	}
	if h := a.lokal.himmelKart(); h != nil && len(h.D) > 0 {
		var maalt, daarlig int
		for _, x := range h.D {
			if x == 0 {
				continue
			}
			maalt++
			if x-1 < 50 {
				daarlig++
			}
		}
		linje := fmt.Sprintf("Hindringskartet: %s %% av himmelen er målt.", uN(100*float64(maalt)/float64(len(h.D)), 0))
		if maalt > 0 {
			linje += fmt.Sprintf(" Av det som er målt, har %s %% dårlig sikt (under halvparten fri).", uN(100*float64(daarlig)/float64(maalt), 1))
		}
		s.l(linje)
	} else {
		s.mangl("hindringskartet fra antennen")
	}
	if d.Retning && d.OnsketHoyde > 0 {
		s.l("Retning: antennen peker %s grader fra den retningen den selv helst vil ha.", uN(vinkel(Pek{A: float64(d.Asimut), H: float64(d.Hoyde)}, Pek{A: float64(d.OnsketAsimut), H: float64(d.OnsketHoyde)}), 0))
	} else {
		s.mangl("avviket i retningen til antennen")
	}
	if d.Signal > 0 || d.SignalLavt {
		s.l("Signal: %s av 100. Over støygulvet: %s. Lavt over lengre tid: %s.", uN(float64(d.Signal), 0), jaNei(d.SignalOk), jaNei(d.SignalLavt))
	}
	if d.Kabel > 0 {
		s.l("Kabelen til ruteren er koblet opp på %d Mbit/s.", d.Kabel)
	}
	if d.StrupNed != "" || d.StrupOpp != "" {
		s.l("Fartsgrense fra Starlink: ned %s, opp %s.", ellers(d.StrupNed, "ingen"), ellers(d.StrupOpp, "ingen"))
	} else {
		s.l("Fartsgrense fra Starlink: ingen meldt.")
	}
	if d.Sperre != "" {
		s.l("Abonnementet er sperret hos Starlink (kode %s).", uRen(d.Sperre, 40))
	}
	if d.Oppd != "" {
		s.l("Programvareoppdatering: %s.", d.Oppd)
	}
	if d.Smelting != "" {
		s.l("Snøsmelting: %s. Varmer akkurat nå: %s.", map[string]string{"auto": "automatisk", "paa": "alltid på", "av": "av"}[d.Smelting], jaNei(slices.Contains(d.Varsler, "is_heating")))
	}
	if d.Stromspar {
		s.l("Strømsparing om natta er slått på.")
	}
	if h := lok.Hist; h != nil {
		if h.Watt > 0 {
			s.l("Strøm siste kvarter: %s W i snitt, %s W på det meste.", uN(float64(h.Watt), 0), uN(float64(h.WattMaks), 0))
		}
		if m := h.Sml; m != nil {
			s.l("Antennens egen bruddlogg siden %s: %d brudd på minst 3 sekunder (programmet målte %d, %d sett av begge, %d bare av antennen, %d bare av programmet), og %d kortere hakk.",
				uTid(m.Fra), m.Antenne, m.Egne, m.Felles, m.BareAnt, m.BareEgne, m.Korte)
		}
	} else {
		s.mangl("antennens egen bruddlogg og strømforbruk")
	}
	if len(d.Varsler) == 0 {
		s.l("Varsler fra antennen: ingen.")
	}
	for _, v := range d.Varsler {
		s.l("Varsel fra antennen: %s", ellers(varselNorsk[v], uRen(v, 60)))
	}
	for _, r := range antenneRaad(d) {
		if !slices.ContainsFunc(d.Varsler, func(v string) bool { return varselNorsk[v] == r }) {
			s.l("Merknad: %s", r)
		}
	}
	innsikt.mu.Lock()
	sw := slices.Clone(innsikt.Sw)
	innsikt.mu.Unlock()
	if len(sw) > 0 {
		s.l("Programvare i antennen, siste 30 dager:")
		for i, p := range sw {
			if p.Fra < t-30*86400 && i < len(sw)-1 {
				continue // eldre versjoner. Den som står der nå, tas alltid med
			}
			linje := "  " + ellers(uRen(p.Sw, 100), "ukjent")
			if p.Fra > 0 {
				linje += ", fra " + uTid(p.Fra)
			} else {
				linje += ", sto der da programmet begynte å følge med"
			}
			if p.Dom != "" {
				linje += ". " + uRen(p.Dom, 300)
			}
			s.l(linje)
		}
	}
}

func jaNei(b bool) string {
	if b {
		return "ja"
	}
	return "nei"
}

func ellers(s, std string) string {
	if strings.TrimSpace(s) == "" || s == "<nil>" {
		return std
	}
	return s
}

// uLenge skriver en varighet i døgn, timer og minutter.
func uLenge(sek int64) string {
	switch {
	case sek >= 2*86400:
		return fmt.Sprintf("%d døgn %d t", sek/86400, sek%86400/3600)
	case sek >= 3600:
		return fmt.Sprintf("%d t %d min", sek/3600, sek%3600/60)
	}
	return fmt.Sprintf("%d min", sek/60)
}

// ---------- Dommen ----------

// undersokDommen er regelbasert: hver setning har et tall bak seg, og tallet står i setningen. Tersklene er de samme
// som ellers i programmet (se vurdering, hjemmeVurdering og antenneRaad i diagnose.go). Er det målt for lite, sier
// dommen det i stedet for å konkludere.
func undersokDommen(t undersokTall) undersokDom {
	d := undersokDom{Bra: []string{}, Greit: []string{}, IkkeBra: []string{}, Tiltak: []string{}}
	type funn struct {
		rang          int
		tekst, tiltak string
	}
	var ff []funn
	bra := func(f string, a ...any) { d.Bra = append(d.Bra, fmt.Sprintf(f, a...)) }
	greit := func(f string, a ...any) { d.Greit = append(d.Greit, fmt.Sprintf(f, a...)) }
	ikke := func(f string, a ...any) { d.IkkeBra = append(d.IkkeBra, fmt.Sprintf(f, a...)) }
	nok := t.Minutter >= undersokMinst

	if t.Reserve {
		greit("Trafikken går ikke ut via Starlink akkurat nå, men over en reservelinje, mobildeling eller VPN.")
		ff = append(ff, funn{1, "Trafikken går ikke ut via Starlink nå, men over en reservelinje, mobildeling eller VPN. Da er det den linja du merker, ikke Starlink.",
			"Sjekk om VPN eller mobildeling står på, og slå det av hvis du vil bruke Starlink."})
	}

	// Wi-Fi
	switch w := t.Wifi; {
	case t.Kabel:
		bra("Maskinen går på kabel, så Wi-Fi er ikke årsaken på denne maskinen.")
	case w == nil || w.Ukjent || w.Signal <= 0:
	case w.Signal < 40:
		ikke("Wi-Fi-signalet er %d %%. Under 40 %% gir ofte hakking, selv når linja er i orden.", w.Signal)
		ff = append(ff, funn{3, fmt.Sprintf("Wi-Fi-signalet på denne maskinen er svakt: %d %%. Det gir ofte tregt og hakkete nett, selv når linja er i orden.", w.Signal),
			"Flytt maskinen nærmere ruteren, bruk kabel, eller sett opp et mesh-punkt nærmere der du sitter."})
	case w.Signal < 60:
		greit("Wi-Fi-signalet er %d %%. Det holder, men nærmere ruteren blir det bedre.", w.Signal)
	default:
		bra("Wi-Fi-signalet er %d %%.", w.Signal)
	}
	if t.NaboSterke >= 3 && t.Wifi != nil {
		greit("%d sterke nabonett ligger på samme Wi-Fi-kanal som deg (kanal %d). Det kan gi kø i lufta.", t.NaboSterke, t.Wifi.Kanal)
	}
	if t.MeshBytter >= 6 {
		greit("Maskinen byttet tilgangspunkt %d ganger det siste døgnet. Hvert bytte kan gi et kort hakk.", t.MeshBytter)
	}

	// Ruteren, den siste timen
	const kabelRaad = "Prøv med kabel rett i ruteren. Blir det bra da, er det Wi-Fi som svikter. Start ellers ruteren på nytt."
	if t.RuterMin >= 10 {
		switch {
		case t.RuterTap >= 2 && t.NettTap >= 1 && t.NettTap >= t.RuterTap/2:
			ikke("Ruteren tapte %s %% av pingene den siste timen, og mot internett tapte maskinen %s %%.", uN(t.RuterTap, 1), uN(t.NettTap, 1))
			ff = append(ff, funn{2, fmt.Sprintf("Hjemmenettet ser ut til å være det svake leddet: ruteren tapte %s %% av pingene den siste timen. Det peker på Wi-Fi, kabel eller ruter hjemme, ikke på linja.", uN(t.RuterTap, 1)), kabelRaad})
		case t.RuterMs > 20:
			ikke("Ruteren svarer på %s ms (vanlig er under 5 ms på kabel og under 15 ms på Wi-Fi).", uN(t.RuterMs, 0))
			ff = append(ff, funn{2, fmt.Sprintf("Hjemmenettet svarer tregt: ruteren bruker %s ms på å svare, mot under 15 ms til vanlig. Det tyder på Wi-Fi eller ruter, ikke linja.", uN(t.RuterMs, 0)), kabelRaad})
		case t.RuterTap >= 2:
			greit("Ruteren lot %s %% av pingene stå ubesvart den siste timen, men mot internett var tapet %s %%. Mange rutere nedprioriterer ping, så det trenger ikke bety noe.", uN(t.RuterTap, 1), uN(t.NettTap, 1))
		case t.RuterMs > 0:
			bra("Ruteren svarer på %s ms og tapte %s %% av pingene den siste timen.", uN(t.RuterMs, 0), uN(t.RuterTap, 1))
		}
	}

	// Linja, det siste døgnet
	urolig := false
	if nok {
		switch {
		case t.Brudd == 0:
			bra("Ingen brudd det siste døgnet (%d målte minutter).", t.Minutter)
		case t.BruddSek >= 120:
			ikke("%d brudd det siste døgnet, til sammen %s.", t.Brudd, varselVarighet(t.BruddSek))
			urolig = true
		default:
			greit("%d brudd det siste døgnet, til sammen %s.", t.Brudd, varselVarighet(t.BruddSek))
		}
		if t.HindringSek > 0 {
			ikke("%s av bruddtiden skyldtes hindring i sikten til antennen.", varselVarighet(t.HindringSek))
		}
		if t.LokalSek > 0 {
			ikke("%s av bruddtiden lå i hjemmenettet: ruteren svarte heller ikke.", varselVarighet(t.LokalSek))
			ff = append(ff, funn{2, fmt.Sprintf("Bruddene ligger hjemme: i %s det siste døgnet svarte heller ikke ruteren. Det peker på Wi-Fi, kabel eller ruter.", varselVarighet(t.LokalSek)), kabelRaad})
		}
		switch {
		case t.Tap >= 2:
			ikke("Pakketapet er %s %% i snitt det siste døgnet. Over 2 %% merkes i møter og spill.", uN(t.Tap, 1))
			urolig = true
		case t.Tap >= 1:
			greit("Pakketapet er %s %% i snitt det siste døgnet.", uN(t.Tap, 1))
		default:
			bra("Pakketapet er %s %% i snitt det siste døgnet.", uN(t.Tap, 2))
		}
		g := grenserFor(t.Nett) // de samme som i oversikten
		paa := nettNorsk[t.Nett]
		if t.Starlink || paa == "" {
			paa = "Starlink"
		}
		switch {
		case t.Jitter > g.Jitter[1]:
			ikke("Jitteren er %s ms i snitt. Så mye gir hakk i lyd og bilde.", uN(t.Jitter, 0))
			urolig = true
		case t.Jitter > g.Jitter[0]:
			greit("Jitteren er %s ms i snitt. Det er mer enn vanlig på %s (opp til %.0f ms) og kan gi hakk i lyd og bilde.", uN(t.Jitter, 0), paa, g.Jitter[0])
		default:
			bra("Jitteren er %s ms i snitt (opp til %.0f ms er vanlig på %s).", uN(t.Jitter, 1), g.Jitter[0], paa)
		}
		switch {
		case t.Ping <= 0:
		case t.Ping > g.Ping[1]:
			ikke("Pingen er %s ms (median). Over %.0f ms er mye på %s, og kan merkes i spill og møter.", uN(t.Ping, 0), g.Ping[1], paa)
			urolig = true
		case t.Ping > g.Ping[0]:
			greit("Pingen er %s ms (median). Vanlig på %s er under %.0f ms.", uN(t.Ping, 0), paa, g.Ping[0])
		default:
			bra("Pingen er %s ms (median).", uN(t.Ping, 0))
		}
	}

	// Antennen
	if d0 := t.Dish; t.Starlink && d0 != nil {
		hindringRaad := "Flytt antennen høyere eller bort fra trær og bygninger. Hindringskartet i Starlink-appen viser hvor det skygger."
		switch {
		case d0.Hindring > 2:
			ikke("Antennen melder at sikten er hindret %s %% av tiden.", uN(float64(d0.Hindring), 1))
			ff = append(ff, funn{4, fmt.Sprintf("Antennen har ikke fri sikt mot himmelen: sikten er hindret %s %% av tiden. Hver hindring gir et kort brudd.", uN(float64(d0.Hindring), 1)), hindringRaad})
		case nok && t.HindringSek > 0:
			ff = append(ff, funn{4, fmt.Sprintf("Antennen har ikke fri sikt mot himmelen: %s av bruddtiden det siste døgnet skyldtes hindring.", varselVarighet(t.HindringSek)), hindringRaad})
		case d0.Hindring > 1:
			greit("Antennen melder at sikten er hindret %s %% av tiden. Det er på grensen.", uN(float64(d0.Hindring), 1))
		default:
			bra("Antennen har fri sikt: hindret %s %% av tiden.", uN(float64(d0.Hindring), 2))
		}
		if d0.Sperre != "" {
			ikke("Antennen melder at abonnementet er sperret hos Starlink (kode %s).", uRen(d0.Sperre, 40))
			ff = append(ff, funn{1, "Antennen melder at abonnementet er sperret hos Starlink (kode " + uRen(d0.Sperre, 40) + ").", "Åpne Starlink-appen og se hva som står om abonnementet."})
		}
		if d0.Kabel > 0 && d0.Kabel < 1000 {
			ikke("Kabelen mellom antennen og ruteren er koblet opp på %d Mbit/s. Farten kan ikke bli høyere enn det.", d0.Kabel)
			ff = append(ff, funn{6, fmt.Sprintf("Kabelen mellom antennen og ruteren går bare i %d Mbit/s, og da kan ikke farten bli høyere.", d0.Kabel),
				"Sjekk pluggene på kabelen mellom antennen og ruteren, og bytt kabel hvis det varer."})
		} else if d0.Kabel >= 1000 {
			bra("Kabelen mellom antennen og ruteren går i %d Mbit/s.", d0.Kabel)
		}
		if g := ellers(d0.StrupNed, d0.StrupOpp); g != "" {
			retning := map[bool]string{true: "ned", false: "opp"}[d0.StrupNed != ""]
			ikke("Antennen melder at farten %s er %s.", retning, g)
			ff = append(ff, funn{6, fmt.Sprintf("Starlink holder selv igjen farten: antennen melder at farten %s er %s.", retning, g), "Se abonnementet og datakvoten i Starlink-appen."})
		}
		if d0.SignalLavt {
			ikke("Antennen melder at signalet har vært lavt lenge (nå %s av 100).", uN(float64(d0.Signal), 0))
		}
		for _, v := range d0.Varsler {
			tekst := varselNorsk[v]
			switch {
			case tekst == "":
			case v == "is_heating" || v == "install_pending" || v == "is_power_save_idle":
				greit("Antennen melder: %s", tekst)
			case v == "slow_ethernet_speeds" || v == "slow_ethernet_speeds_100":
				if d0.Kabel == 0 {
					ikke("Antennen melder: %s", tekst)
				}
			default:
				ikke("Antennen melder: %s", tekst)
			}
		}
		if t.PopMin >= 10 {
			if t.PopTap >= 2 {
				ikke("Antennens egne pinger til Starlink-punktet tapte %s %% den siste timen.", uN(t.PopTap, 1))
				ff = append(ff, funn{7, fmt.Sprintf("Feilen ser ut til å ligge hos Starlink: antennens egne pinger til Starlink-punktet tapte %s %% den siste timen.", uN(t.PopTap, 1)),
					"Dette kan du ikke rette selv. Varer det i flere døgn, kontakt Starlink og legg ved diagnosen («Diagnose» under Verktøy)."})
			} else {
				bra("Fra antennen til Starlink-punktet tapte %s %% av pingene den siste timen.", uN(t.PopTap, 1))
			}
		}
	} else if t.Starlink && t.antenneIkkeLest {
		greit("Antennen ble ikke lest, så sikten og signalet er ikke vurdert.")
	}

	// Forbruket i huset
	if t.BruktOk {
		topp := max(t.BruktNed, t.BruktOpp)
		switch {
		case topp >= 80:
			ikke("Forbruket i huset brukte på det meste %d %% av farten ned og %d %% av farten opp det siste døgnet.", t.BruktNed, t.BruktOpp)
			ff = append(ff, funn{5, fmt.Sprintf("Forbruket i huset fyller linja: på det meste gikk %d %% av farten ned og %d %% av farten opp med det siste døgnet. Da blir det tregt for alle andre.", t.BruktNed, t.BruktOpp),
				"Se hvem som bruker mest under «Enheter», og sett store nedlastinger, skysynkronisering og oppdateringer på pause mens du trenger linja."})
		case topp >= 50:
			greit("Forbruket i huset brukte på det meste %d %% av farten ned og %d %% av farten opp det siste døgnet.", t.BruktNed, t.BruktOpp)
		default:
			bra("Forbruket i huset brukte høyst %d %% av farten ned og %d %% av farten opp det siste døgnet.", t.BruktNed, t.BruktOpp)
		}
	}

	// Fart og navneoppslag
	if t.FartN > 0 {
		tekst := fmt.Sprintf("Fartstestene de siste 7 dagene viser %s Mbit/s ned og %s Mbit/s opp (median av %d).", uN(t.FartNed, 0), uN(t.FartOpp, 0), t.FartN)
		switch {
		case t.FartNed < 25:
			ikke("%s Under 25 Mbit/s blir det trangt for video i høy oppløsning.", tekst)
			urolig = true
		case t.FartNed < fartNedre(t.Plan):
			greit("%s Starlink oppgir minst %s Mbit/s ned, men farten er lavere når mange bruker nettet.", tekst, uN(fartNedre(t.Plan), 0))
		default:
			bra("%s", tekst)
		}
	}
	if t.DnsMs >= 100 {
		greit("Navneoppslag (DNS) tar %s ms. Det gjør at sider bruker lengre tid på å begynne å laste.", uN(t.DnsMs, 0))
	} else if t.DnsMs > 0 {
		bra("Navneoppslag (DNS) tar %s ms.", uN(t.DnsMs, 0))
	}

	if urolig && nok {
		ff = append(ff, funn{8, fmt.Sprintf("Linja selv har vært urolig det siste døgnet (pakketap %s %%, jitter %s ms, %d brudd, ping %s ms), uten at målingene av hjemmenettet forklarer det. Da ligger det trolig hos leverandøren eller lenger ute på nettet.",
			uN(t.Tap, 1), uN(t.Jitter, 0), t.Brudd, uN(t.Ping, 0)), "Følg med et døgn til. Varer det, kontakt leverandøren og legg ved diagnosen («Diagnose» under Verktøy)."})
	}
	sort.SliceStable(ff, func(i, j int) bool { return ff[i].rang < ff[j].rang })

	switch {
	case !nok:
		d.Konklusjon = fmt.Sprintf("Programmet har bare målt %d minutter det siste døgnet. Det er for lite data til å si hvor feilen ligger.", t.Minutter)
		if len(ff) > 0 {
			d.Konklusjon += " Dette ser vi likevel: " + ff[0].tekst
		}
		d.Tiltak = append(d.Tiltak, "La programmet stå på i minst en halvtime, og kjør undersøkelsen på nytt.")
	case len(ff) > 0:
		d.Konklusjon = ff[0].tekst
		if len(ff) > 1 {
			d.Konklusjon += " I tillegg: " + ff[1].tekst
		}
	default:
		d.Konklusjon = fmt.Sprintf("Linja ser frisk ut: ping %s ms, jitter %s ms, pakketap %s %% og %d brudd det siste døgnet. Problemet ligger trolig i enheten eller i tjenesten du bruker.",
			uN(t.Ping, 0), uN(t.Jitter, 1), uN(t.Tap, 2), t.Brudd)
		d.Tiltak = append(d.Tiltak, "Start enheten som er treg på nytt, og prøv den samme tjenesten fra en annen enhet.")
		if t.Svar.Hva == "spill" {
			d.Tiltak = append(d.Tiltak, "Kjør «Test spill» under Verktøy: den viser ping til spillservere og om ruteren slipper spill gjennom.")
		}
		d.Tiltak = append(d.Tiltak, "Kjør «Hastighetstest» mens det er tregt, så ser du om linja leverer akkurat da.")
	}
	if !t.Starlink {
		d.Konklusjon += " Antennen er ikke med i vurderingen, fordi nettet ditt ikke er Starlink."
	}
	for _, f := range ff {
		if f.tiltak != "" && !slices.Contains(d.Tiltak, f.tiltak) {
			d.Tiltak = append(d.Tiltak, f.tiltak)
		}
	}
	d.Tiltak = d.Tiltak[:min(3, len(d.Tiltak))]
	return d
}

// tekst er dommen slik den sendes: ren tekst, høyst 2000 tegn.
func (d undersokDom) tekst() string {
	var b strings.Builder
	b.WriteString("Konklusjon: " + d.Konklusjon + "\n")
	for _, x := range []struct {
		navn  string
		liste []string
	}{{"Bra", d.Bra}, {"Greit", d.Greit}, {"Ikke bra", d.IkkeBra}, {"Gjør dette først", d.Tiltak}} {
		if len(x.liste) == 0 {
			continue
		}
		b.WriteString(x.navn + ":\n")
		for _, l := range x.liste {
			b.WriteString("- " + l + "\n")
		}
	}
	return kuttTegn(strings.TrimSpace(b.String()), undersokDomMaks)
}

// kuttTegn korter en tekst ned til høyst maks tegn, og sier fra i teksten at den er kortet.
func kuttTegn(s string, maks int) string {
	r := []rune(s)
	if len(r) <= maks {
		return s
	}
	k := []rune(undersokKuttet)
	return string(r[:max(0, maks-len(k))]) + undersokKuttet
}

// ---------- Sendingen ----------

type undersokInnhold struct {
	Epost   string `json:"epost"`
	Hva     string `json:"hva"`
	Hvem    string `json:"hvem"`
	Naar    string `json:"naar"`
	Endret  string `json:"endret"`
	Dom     string `json:"dom"`
	Rapport string `json:"rapport"`
}

type undersokSending struct {
	V        int             `json:"v"`
	ID       string          `json:"id"`
	Nokkel   string          `json:"nokkel"`
	Ver      string          `json:"ver"`
	OS       string          `json:"os"`
	Undersok undersokInnhold `json:"undersok"`
}

// undersokJSON skriver JSON uten å gjøre <, > og & om til lange koder: rapporten er ren tekst, og plassen er knapp.
func undersokJSON(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(v)
	return bytes.TrimRight(b.Bytes(), "\n")
}

// undersokKropp lager sendingen. Hele kroppen er alltid under 60 000 byte: blir den større, kortes rapporten ned
// til den får plass, og siste linje sier at den er forkortet.
func undersokKropp(id, nokkel, epost string, k *undersokSak) []byte {
	u := undersokSending{V: 1, ID: id, Nokkel: nokkel, Ver: versjon, OS: osNavn(), Undersok: undersokInnhold{Epost: epost, Hva: k.svar.Hva, Hvem: k.svar.Hvem,
		Naar: k.svar.Naar, Endret: kuttTegn(k.svar.Endret, undersokEndretMaks), Dom: k.dom.tekst(), Rapport: kuttTegn(k.rapport, undersokRapportMaks)}}
	for {
		body := undersokJSON(u)
		if len(body) < undersokKroppMaks {
			return body
		}
		rap := strings.TrimSuffix(u.Undersok.Rapport, undersokKuttet)
		kodet := len(undersokJSON(u.Undersok.Rapport)) // så mange byte tar rapporten i kroppen
		plass := undersokKroppMaks - 64 - (len(body) - kodet)
		n := min(len(rap)-64, int(int64(len(rap))*int64(plass)/int64(max(kodet, 1))))
		if n <= 0 {
			u.Undersok.Rapport = ""
			return undersokJSON(u)
		}
		for n > 0 && !utf8.RuneStart(rap[n]) {
			n--
		}
		u.Undersok.Rapport = rap[:n] + undersokKuttet
	}
}

// undersokTilpass korter rapporten ned til det som faktisk får plass i en sending, før den vises. Slik er det
// brukeren ser, alltid det som sendes.
func undersokTilpass(k *undersokSak) {
	var u undersokSending
	if json.Unmarshal(undersokKropp(strings.Repeat("0", 32), strings.Repeat("0", 64), strings.Repeat("e", 120), k), &u) == nil {
		k.rapport = u.Undersok.Rapport
	}
}

// gyldigEpost godtar bare en ren adresse: ingen navn foran, ingen linjeskift, høyst 120 tegn.
func gyldigEpost(e string) bool {
	if e == "" || len(e) > 120 || strings.ContainsAny(e, "\r\n\t <>,;") {
		return false
	}
	adr, err := mail.ParseAddress(e)
	if err != nil || adr.Address != e {
		return false
	}
	_, domene, _ := strings.Cut(e, "@")
	return strings.Contains(domene, ".") && !strings.HasPrefix(domene, ".") && !strings.HasSuffix(domene, ".")
}

var undersokLaas sync.Mutex // én undersøkelse om gangen

func (a *App) undersokSendtIDag(t int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.UndersokSendt > 0 && t-a.cfg.UndersokSendt < 86400 && a.cfg.UndersokSendt <= t
}

// apiUndersok tar imot svarene på de fire spørsmålene og gir dommen og hele rapporten tilbake. Ingenting sendes.
func (a *App) apiUndersok(w http.ResponseWriter, r *http.Request, b []byte) {
	var svar undersokSvar
	if json.Unmarshal(b, &svar) != nil || undersokHva[svar.Hva] == "" || undersokHvem[svar.Hvem] == "" || undersokNaar[svar.Naar] == "" || len(svar.Endret) > 4*undersokEndretMaks {
		svarJSON(w, map[string]any{"ok": false, "why": "Svar på de tre første spørsmålene før du starter."})
		return
	}
	if !a.godtatt() {
		svarJSON(w, map[string]any{"ok": false, "why": "Godta vilkårene først. Før det måler ikke programmet noe."})
		return
	}
	if !undersokLaas.TryLock() {
		svarJSON(w, map[string]any{"ok": false, "why": "En undersøkelse pågår alt. Vent et øyeblikk."})
		return
	}
	defer undersokLaas.Unlock()
	personlig := krasjPersonlig()
	svar.Endret = rensFritekst(svar.Endret, personlig)
	naa := time.Now()
	tt, rapport := a.byggUndersok(r.Context(), svar, naa)
	k := &undersokSak{tid: naa.Unix(), svar: svar, dom: undersokDommen(tt), rapport: rensUndersok(rapport, personlig)}
	undersokTilpass(k)
	a.mu.Lock()
	a.sistUndersok = k
	a.mu.Unlock()
	sendt := a.undersokSendtIDag(k.tid)
	svarJSON(w, map[string]any{"ok": true, "dom": k.dom, "rapport": k.rapport, "kan_sende": !sendt, "sendt_i_dag": sendt})
}

// apiUndersokSend sender den rapporten brukeren sist fikk se, sammen med e-postadressen. Krever at brukeren har
// krysset av, at rapporten er fersk, og at det ikke er sendt en undersøkelse det siste døgnet.
func (a *App) apiUndersokSend(w http.ResponseWriter, r *http.Request, b []byte) {
	var inn struct {
		Epost    string `json:"epost"`
		Samtykke bool   `json:"samtykke"`
	}
	nei := func(why string) { svarJSON(w, map[string]any{"ok": false, "why": why}) }
	if json.Unmarshal(b, &inn) != nil || !inn.Samtykke {
		nei("Kryss av for at du vil sende rapporten og e-postadressen.")
		return
	}
	if !gyldigEpost(inn.Epost) {
		nei("E-postadressen ser ikke riktig ut.")
		return
	}
	t := time.Now().Unix()
	a.mu.Lock()
	k := a.sistUndersok
	a.mu.Unlock()
	if k == nil || t-k.tid > undersokFersk || k.tid > t {
		nei("Rapporten er for gammel. Kjør undersøkelsen på nytt, så sendes den du nettopp har sett.")
		return
	}
	if a.undersokSendtIDag(t) {
		nei(undersokFeil["for-mange"])
		return
	}
	if ok, why := a.sendUndersok(r.Context(), inn.Epost, k); !ok {
		nei(why)
		return
	}
	a.mu.Lock()
	a.cfg.UndersokSendt, a.cfg.HarSendt = t, true
	a.mu.Unlock()
	a.lagre()
	svarJSON(w, map[string]any{"ok": true})
}

var undersokFeil = map[string]string{
	"for-mange": "Du har allerede sendt en undersøkelse i dag. Prøv igjen i morgen.",
	"fullt":     "Vi har fått så mange undersøkelser i dag at vi ikke rekker flere. Prøv igjen i morgen.",
	"stengt":    "Analysen på e-post er stengt for øyeblikket. Svaret over gjelder fortsatt.",
	"epost":     "E-postadressen ble ikke godtatt.",
}

// sendUndersok sender rapporten til mottaket. Gikk det ikke, følger en forklaring brukeren kan lese.
func (a *App) sendUndersok(ctx context.Context, epost string, k *undersokSak) (bool, string) {
	if a.aapneNokkelen() != nil {
		return false, "Nøkkellageret på maskinen svarer ikke. Prøv igjen senere."
	}
	a.mu.Lock()
	id, nokkel := a.cfg.ID, a.cfg.Nokkel
	a.mu.Unlock()
	body := undersokKropp(id, nokkel, epost, k)
	c, avbryt := context.WithTimeout(ctx, 20*time.Second)
	defer avbryt()
	req, err := http.NewRequestWithContext(c, "POST", undersokMottak, bytes.NewReader(body)) // lengden er kjent, så kroppen sendes i ett
	if err != nil {
		return false, "Rapporten ble ikke sendt. Prøv igjen senere."
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon)
	res, err := sendKlient.Do(req)
	if err != nil {
		return false, "Fikk ikke kontakt med starlink.iversenonline.no. Prøv igjen senere."
	}
	defer res.Body.Close()
	var svar struct {
		OK  bool   `json:"ok"`
		Why string `json:"why"`
	}
	json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&svar)
	if svar.OK {
		return true, ""
	}
	if f := undersokFeil[svar.Why]; f != "" {
		return false, f
	}
	return false, "Rapporten ble ikke tatt imot. Prøv igjen senere."
}

// tolkOsRelease plukker PRETTY_NAME ut av /etc/os-release (Linux).
func tolkOsRelease(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "PRETTY_NAME="); ok {
			return uRen(strings.Trim(v, `"'`), 80)
		}
	}
	return ""
}

// erRadioliste: verdien er bare en liste med standarder (802.11n 802.11ac …). Et kort som heter «802.11n USB
// Wireless LAN Card» er ikke det.
func erRadioliste(verdi string) bool {
	ord := strings.Fields(verdi)
	for _, o := range ord {
		if !strings.HasPrefix(o, "802.11") {
			return false
		}
	}
	return len(ord) > 0
}
