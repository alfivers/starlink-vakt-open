package main

// Teknisk vedlegg til utvikleren (0.9.4). Når brukeren sender en tilbakemelding og krysser av for diagnosen, følger
// dette med etter diagnosen: hvordan programmet står til, hva som er slått på, hvordan oppdateringen har gått, og de
// siste linjene i programmets egen logg. Brukeren ser hele teksten før den sendes.
//
// Det er ingenting her som sier hvem eller hvor: ingen adresser (IP, MAC, sted), ingen navn på nett eller enheter,
// ingen mappenavn. Logglinjene vaskes for slikt før de tas med.

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

var programStart = time.Now()

const utviklerLoggLinjer = 25

var (
	vaskIP4  = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`)
	vaskMac  = regexp.MustCompile(`(?i)\b[0-9a-f]{2}([:-][0-9a-f]{2}){5}\b`)
	vaskIP6  = regexp.MustCompile(`(?i)\b[0-9a-f]{0,4}(:[0-9a-f]{0,4}){3,7}\b`)
	vaskHjem = regexp.MustCompile(`(?i)([a-z]:\\Users\\|/home/|/Users/)[^\\/"':\r\n]+`)
	vaskHex  = regexp.MustCompile(`(?i)\b[0-9a-f]{24,}\b`) // nøkler og ID-er
	vaskNavn = regexp.MustCompile(`«[^»]*»|"[^"]*"`)       // navn på nett og enheter står i anførselstegn
)

// vaskMappe er datamappen (den kan være valgt av brukeren og si hvem de er). Settes før vedlegget lages.
var vaskMappe string

var (
	vaskEn  sync.Once
	vaskOrd []string
)

// vaskKjente tar bort det vi vet er personlig på denne maskinen: hjemmemappe, maskinnavn, brukernavn og mappene
// programmet og dataene ligger i.
func vaskKjente(s string) string {
	vaskEn.Do(func() {
		ord := krasjPersonlig()
		if exe, err := os.Executable(); err == nil {
			ord = append(ord, filepath.Dir(exe), filepath.ToSlash(filepath.Dir(exe)))
		}
		if vaskMappe != "" {
			ord = append(ord, vaskMappe, filepath.ToSlash(vaskMappe))
		}
		for _, o := range ord {
			if len(o) >= 3 {
				vaskOrd = append(vaskOrd, o)
			}
		}
		sort.Slice(vaskOrd, func(i, j int) bool { return len(vaskOrd[i]) > len(vaskOrd[j]) })
	})
	for _, o := range vaskOrd {
		s = strings.ReplaceAll(s, o, "[skjult]")
	}
	return s
}

// vaskLinje tar bort alt som kan si hvem eller hvor fra en logglinje, og korter den ned.
func vaskLinje(s string) string {
	s = vaskKjente(s)
	s = vaskMac.ReplaceAllString(s, "[mac]")
	s = vaskIP4.ReplaceAllString(s, "[ip]")
	s = vaskIP6.ReplaceAllString(s, "[ip]")
	s = vaskHjem.ReplaceAllString(s, "${1}[bruker]")
	s = vaskHex.ReplaceAllString(s, "[id]")
	s = vaskNavn.ReplaceAllString(s, "[navn]")
	if r := []rune(s); len(r) > 160 {
		s = string(r[:160]) + "…"
	}
	return s
}

// sisteLoggLinjer gir de siste linjene i programmets logg, vasket.
func sisteLoggLinjer(fil string, antall int) []string {
	f, err := os.Open(fil)
	if err != nil {
		return nil
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > 64<<10 {
		f.Seek(-64<<10, 2)
	}
	var ut []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 64<<10)
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			ut = append(ut, l)
		}
	}
	if len(ut) > antall {
		ut = ut[len(ut)-antall:]
	}
	for i := range ut {
		ut[i] = vaskLinje(ut[i])
	}
	return ut
}

// utviklerTekst lager vedlegget.
func (a *App) utviklerTekst() string {
	a.mu.Lock()
	c, st := a.cfg, a.status
	a.mu.Unlock()
	vaskMappe = a.dir
	var l strings.Builder
	l.WriteString("\n--- Teknisk, til utvikleren ---\n")
	fmt.Fprintf(&l, "Program: %s (nr %s), %s, %s, %d kjerner. Oppe i %s. Starter av seg selv: %s\n", versjon, versjonNr, osNavn(), runtime.Version(),
		runtime.NumCPU(), varselVarighet(int(time.Since(programStart).Seconds())), jaNei(harAutostart()))
	s := lesStart(a.dir)
	fmt.Fprintf(&l, "Oppdatering: automatisk %s. %s", jaNei(c.AutoOppdater), vaskLinje(st.OppdTekst))
	if st.OppdFeil {
		l.WriteString(" (siste forsøk feilet)")
	}
	fmt.Fprintf(&l, "\nOppstart: %d forsøk uten to minutter i gang, har virket: %s", s.Forsok, jaNei(s.Frisk))
	if s.Daarlig > 0 {
		fmt.Fprintf(&l, ", rullet tilbake fra nr %d", s.Daarlig)
	}
	fmt.Fprintf(&l, "\nOppsett: nett %s, abonnement %s, antenne %s, ping hvert %d s, antennen hvert %d s, Wi-Fi hvert %d min, fartstest hver %d t\n",
		eller(c.Nett, "?"), eller(c.Plan, "?"), eller(c.Kit, "?"), c.PingHver, c.AntHver, c.WifiHver, c.FartHver)
	fmt.Fprintf(&l, "Hjemmenett leses: %s. Deler tall: %s, mer fra antennen: %s. Vises for andre på hjemmenettet: %s. Lagrer %d dager\n",
		jaNei(!c.LokalAv), jaNei(!c.IkkeDel), jaNei(c.DelMer != 0), jaNei(c.LAN), c.Behold)
	fmt.Fprintf(&l, "Varsler: %s (kvalitet %s, antenne %s, morgen %s, vær %s). Minivindu: %s. Enhetsvakt: %s. Daglig jorda rundt: %s\n",
		jaNei(!c.VarselAv), jaNei(!c.VarselKvalAv), jaNei(!c.VarselAntAv), jaNei(!c.VarselMorgenAv), jaNei(!c.VarselVaerAv), jaNei(!c.MiniAv), jaNei(c.EnhetVakt), jaNei(!c.JordaDagligAv))
	if d := a.lokal.status().Dish; d != nil {
		fmt.Fprintf(&l, "Antennen: maskinvare %s, programvare %s, lest for %d s siden\n", eller(d.Hw, "?"), eller(d.Sw, "?"), time.Now().Unix()-d.Tid)
	} else {
		l.WriteString("Antennen: ikke lest\n")
	}
	var bytes int64
	filer := 0
	if ee, err := os.ReadDir(a.dir); err == nil {
		for _, e := range ee {
			if i, err := e.Info(); err == nil && !e.IsDir() {
				bytes += i.Size()
				filer++
			}
		}
	}
	fmt.Fprintf(&l, "Data på maskinen: %d filer, %.1f MB\n", filer, float64(bytes)/1e6)
	if vv, _ := varslene.status()["logg"].([]Varsel); len(vv) > 0 {
		l.WriteString("Siste varsler:")
		for i, v := range vv {
			if i == 8 {
				break
			}
			vist := ""
			if !v.Vist {
				vist = " (ikke vist)"
			}
			fmt.Fprintf(&l, " %s %s%s;", time.Unix(v.T, 0).Format("02.01 15:04"), v.Type, vist)
		}
		l.WriteString("\n")
	}
	if ll := sisteLoggLinjer(filepath.Join(a.dir, "vakt.log"), utviklerLoggLinjer); len(ll) > 0 {
		l.WriteString("Siste linjer i programmets logg:\n")
		for _, x := range ll {
			l.WriteString("  " + x + "\n")
		}
	}
	return l.String()
}

func eller(s, tom string) string {
	if s == "" {
		return tom
	}
	return s
}
