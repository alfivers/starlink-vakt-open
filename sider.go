package main

// Nyheter og personvern i menyen (0.9.7). Teksten hentes fra nettsiden når brukeren åpner fanen, høyst én gang i
// timen, og gjøres om til ren tekst her. Siden får aldri HTML utenfra: den tegner bare tekst og lenker til nettsiden.

import (
	"context"
	"html"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	sideFersk = time.Hour
	sideRo    = 2 * time.Minute // før det prøves igjen når nettsiden ikke svarte
	sideMaks  = 512 << 10       // byte som leses av en side
	sideBiter = 400             // avsnitt som vises
)

// SideBit er ett stykke tekst: en overskrift, et avsnitt, et punkt eller en nyhet.
type SideBit struct {
	T     string `json:"t"` // h1, h2, h3, p, li eller nyhet
	Tekst string `json:"tekst"`
	Mer   string `json:"mer,omitempty"`   // nyhet: ingressen
	Dato  string `json:"dato,omitempty"`  // nyhet
	Merke string `json:"merke,omitempty"` // nyhet: «Egne tall», «Bakgrunn» …
	Lenke string `json:"lenke,omitempty"` // alltid til nettsiden vår
}

var (
	sideNavn = map[string]bool{"nyheter": true, "personvern": true}
	sideMu   sync.Mutex // holdes mens siden hentes, så mange som spør samtidig, gir én henting
	sideLagr = map[string]sideSvar{}

	reHoved   = regexp.MustCompile(`(?s)<main[^>]*>(.*)</main>`)
	reNyhet   = regexp.MustCompile(`(?s)<a class="card nysak[^"]*" href="([a-z0-9-]+\.html)">(.*?)</a>`)
	reH2      = regexp.MustCompile(`(?s)<h2[^>]*>(.*?)</h2>`)
	reAvsn    = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)
	reMeta    = regexp.MustCompile(`(?s)<span class="ny-meta">(.*?)</span>`)
	reTag     = regexp.MustCompile(`(?s)<span class="ny-tag">(.*?)</span>`)
	reBit     = regexp.MustCompile(`(?s)<(h1|h2|h3|p|li)\b[^>]*>(.*?)</(?:h1|h2|h3|p|li)>`)
	reMerke   = regexp.MustCompile(`(?s)<[^>]*>`)
	reRom     = regexp.MustCompile(`\s+`)
	reCelle   = regexp.MustCompile(`(?i)</t[dh]>\s*<t[dh][^>]*>`)
	reRadInn  = regexp.MustCompile(`(?i)<tr[^>]*>\s*<t[dh][^>]*>`)
	reRadUt   = regexp.MustCompile(`(?i)</t[dh]>\s*</tr>`)
	sideFjern = []*regexp.Regexp{
		regexp.MustCompile(`(?s)<figure\b.*?</figure>`), regexp.MustCompile(`(?s)<svg\b.*?</svg>`),
		regexp.MustCompile(`(?s)<script\b.*?</script>`), regexp.MustCompile(`(?s)<style\b.*?</style>`),
		regexp.MustCompile(`(?s)<form\b.*?</form>`), regexp.MustCompile(`(?s)<nav\b.*?</nav>`),
		regexp.MustCompile(`(?s)<!--.*?-->`),
	}
)

type sideSvar struct {
	tid    time.Time // når teksten ble hentet
	feilet time.Time // når hentingen sist gikk galt
	biter  []SideBit
}

// sideTekst tar bort merkene, gjør om tegnkoder og samler mellomrom.
func sideTekst(s string) string {
	return strings.TrimSpace(reRom.ReplaceAllString(html.UnescapeString(reMerke.ReplaceAllString(s, "")), " "))
}

func forste(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return sideTekst(m[1])
	}
	return ""
}

// lesNyheter plukker sakene ut av nyhetssiden: tittel, ingress, dato og lenke.
func lesNyheter(side string) []SideBit {
	var ut []SideBit
	for _, m := range reNyhet.FindAllStringSubmatch(side, 40) {
		b := SideBit{T: "nyhet", Tekst: forste(reH2, m[2]), Mer: forste(reAvsn, m[2]), Dato: forste(reMeta, m[2]), Merke: forste(reTag, m[2]), Lenke: nettsted + "/" + m[1]}
		if b.Tekst != "" {
			ut = append(ut, b)
		}
	}
	return ut
}

// lesTekst gjør hoveddelen av en side om til overskrifter, avsnitt og punkter. Figurer, skjema og skript tas bort,
// og en tabellrad blir ett punkt med « · » mellom rutene.
func lesTekst(side string) []SideBit {
	m := reHoved.FindStringSubmatch(side)
	if m == nil {
		return nil
	}
	s := m[1]
	for _, re := range sideFjern {
		s = re.ReplaceAllString(s, " ")
	}
	s = reCelle.ReplaceAllString(s, " · ")
	s = reRadInn.ReplaceAllString(s, "<li>")
	s = reRadUt.ReplaceAllString(s, "</li>")
	var ut []SideBit
	for _, b := range reBit.FindAllStringSubmatch(s, sideBiter) {
		if t := sideTekst(b[2]); t != "" {
			ut = append(ut, SideBit{T: b[1], Tekst: t})
		}
	}
	return ut
}

// programmetForst flytter avsnittet om Starlink-vakt øverst. Resten av siden gjelder nettsiden, og får en egen overskrift.
func programmetForst(biter []SideBit) []SideBit {
	fra := slices.IndexFunc(biter, func(b SideBit) bool { return b.T == "h2" && (b.Tekst == "Starlink-vakt" || b.Tekst == "Linjevakt") })
	if fra < 0 {
		return biter
	}
	til := len(biter)
	if n := slices.IndexFunc(biter[fra+1:], func(b SideBit) bool { return b.T == "h2" }); n >= 0 {
		til = fra + 1 + n
	}
	ut := append([]SideBit{{T: "h2", Tekst: "Når du bruker programmet"}}, biter[fra+1:til]...)
	ut = append(ut, SideBit{T: "h2", Tekst: "Når du bruker nettsiden"})
	for i, b := range biter {
		if (i < fra || i >= til) && b.T != "h1" {
			ut = append(ut, b)
		}
	}
	return ut
}

// hentSide gir teksten fra en av de to sidene. Er nettsiden nede, vises den forrige kopien.
// Det hentes høyst én gang i timen, og etter en feil høyst hvert andre minutt, uansett hvor mange som spør.
func hentSide(ctx context.Context, navn string, les func(context.Context, string, int64) ([]byte, error)) ([]SideBit, bool) {
	sideMu.Lock()
	defer sideMu.Unlock()
	x := sideLagr[navn]
	if x.biter != nil && time.Since(x.tid) < sideFersk {
		return x.biter, true
	}
	if !x.feilet.IsZero() && time.Since(x.feilet) < sideRo {
		return x.biter, false
	}
	// Lukkes fanen midt i hentingen, fullføres den likevel, så det ikke ser ut som nettsiden er nede.
	c, avbryt := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer avbryt()
	b, err := les(c, nettsted+"/"+navn+".html", sideMaks)
	var biter []SideBit
	if err == nil && navn == "nyheter" {
		biter = lesNyheter(string(b))
	} else if err == nil {
		biter = programmetForst(lesTekst(string(b)))
	}
	if len(biter) == 0 {
		x.feilet = time.Now()
		sideLagr[navn] = x
		return x.biter, false
	}
	sideLagr[navn] = sideSvar{tid: time.Now(), biter: biter}
	return biter, true
}

func (a *App) apiSide(w http.ResponseWriter, r *http.Request) {
	navn := r.URL.Query().Get("navn")
	if !sideNavn[navn] {
		http.NotFound(w, r)
		return
	}
	if !a.godtatt() { // ingenting hentes fra nettsiden før vilkårene er godtatt
		svarJSON(w, map[string]any{"ok": false, "biter": []SideBit{}})
		return
	}
	biter, ok := hentSide(r.Context(), navn, hent)
	svarJSON(w, map[string]any{"ok": ok, "biter": biter})
}
