// Prøver en ekte oppgradering: bygger en gammel versjon og den nye, lar den gamle installere seg og måle, og lar
// dens egen oppdaterer hente den nye fra en prøvetjener. Etterpå skal innstillinger, målinger og sidene være i orden.
// Kjøres bare av GitHub Actions, for den installerer programmet der det pleier å ligge:
//
//	go run ./cmd/oppgradering -fra v0.9.0
//
// Begge versjonene bygges med en nøkkel som lages her og nå, og med prøvetjeneren som adresse. Ingenting sendes ut.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

const (
	tjener  = "127.0.0.1:8798"
	program = "http://127.0.0.1:8790"
	nyttNr  = 9999
)

var feil []string

func sjekk(navn string, ok bool, info ...any) {
	ord := "OK    "
	if !ok {
		ord = "FEIL  "
		feil = append(feil, navn)
	}
	fmt.Println(ord+navn, fmt.Sprint(info...))
}

func maa(err error) {
	if err != nil {
		fmt.Println("FEIL ", err)
		os.Exit(1)
	}
}

func kjor(mappe string, miljo []string, navn string, arg ...string) {
	c := exec.Command(navn, arg...)
	c.Dir, c.Env = mappe, append(os.Environ(), miljo...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	maa(c.Run())
}

func exeNavn(n string) string {
	if runtime.GOOS == "windows" {
		return n + ".exe"
	}
	return n
}

// bygg henter kilden på ref, bytter adresse og nøkkel, og bygger programmet.
func bygg(tmp, ref, versjon string, nr int, nokkel string) string {
	mappe := filepath.Join(tmp, "kilde-"+versjon)
	kjor("", nil, "git", "worktree", "add", "--force", "--detach", mappe, ref)
	for fil, bytt := range map[string][2]string{
		"main.go":   {`"https://starlink\.iversenonline\.no"`, `"http://` + tjener + `"`},
		"pubkey.go": {`"[0-9a-f]{64}"`, `"` + nokkel + `"`},
	} {
		p := filepath.Join(mappe, fil)
		b, err := os.ReadFile(p)
		maa(err)
		ny := regexp.MustCompile(bytt[0]).ReplaceAll(b, []byte(bytt[1]))
		if bytes.Equal(b, ny) {
			maa(fmt.Errorf("fant ikke det som skulle byttes i %s", fil))
		}
		maa(os.WriteFile(p, ny, 0o644))
	}
	ut := filepath.Join(tmp, versjon, exeNavn("starlink-vakt"))
	ld := fmt.Sprintf("-X main.versjon=%s -X main.versjonNr=%d", versjon, nr)
	if runtime.GOOS == "windows" {
		ld += " -H=windowsgui"
	}
	kjor(mappe, []string{"CGO_ENABLED=0"}, "go", "build", "-trimpath", "-buildvcs=false", "-ldflags", ld, "-o", ut, ".")
	return ut
}

func datamappe() string {
	hjem, err := os.UserHomeDir()
	maa(err)
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Starlink-vakt", "data")
	case "darwin":
		return filepath.Join(hjem, "Library", "Application Support", "Starlink-vakt", "data")
	}
	return filepath.Join(hjem, "starlink-vakt", "data")
}

func hent(sti string) ([]byte, error) {
	kl := http.Client{Timeout: 5 * time.Second}
	r, err := kl.Get(program + sti)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	if err == nil && r.StatusCode != 200 {
		err = fmt.Errorf("%s svarte %d", sti, r.StatusCode)
	}
	return b, err
}

func status() map[string]any {
	var s map[string]any
	if b, err := hent("/api/status"); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

// ventPaa venter til programmet svarer med denne versjonen.
func ventPaa(versjon string, frist time.Duration) map[string]any {
	for slutt := time.Now().Add(frist); time.Now().Before(slutt); time.Sleep(time.Second) {
		if s := status(); s["versjon"] == versjon {
			return s
		}
	}
	return nil
}

func post(sti string, token any, data any) string {
	b, _ := json.Marshal(data)
	r, err := http.NewRequest("POST", program+sti, bytes.NewReader(b))
	maa(err)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Vakt", fmt.Sprint(token))
	kl := http.Client{Timeout: 20 * time.Second}
	res, err := kl.Do(r)
	if err != nil {
		return err.Error()
	}
	defer res.Body.Close()
	ut, _ := io.ReadAll(res.Body)
	return string(ut)
}

func filer(mappe string) map[string]int64 {
	ut := map[string]int64{}
	l, _ := os.ReadDir(mappe)
	for _, f := range l {
		if i, err := f.Info(); err == nil && !f.IsDir() {
			ut[f.Name()] = i.Size()
		}
	}
	return ut
}

func maaletid(s map[string]any) float64 {
	n, _ := s["naa"].(map[string]any)
	t, _ := n["Tid"].(float64)
	return t
}

// sideIChrome åpner «Nettet mitt» i Chrome med samme profil før og etter, slik et vindu husker valg fra forrige versjon.
func sideIChrome(profil string) (string, bool) {
	fil, err := exec.LookPath("google-chrome")
	if err != nil {
		return "", false
	}
	c := exec.Command(fil, "--headless=new", "--no-sandbox", "--disable-gpu", "--user-data-dir="+profil, "--virtual-time-budget=8000", "--dump-dom", program+"/#lokalkort")
	ferdig := time.AfterFunc(60*time.Second, func() { c.Process.Kill() })
	defer ferdig.Stop()
	b, _ := c.Output()
	return string(b), true
}

func main() {
	fra := flag.String("fra", "", "taggen til den gamle versjonen")
	flag.Parse()
	// Testmaskiner hos GitHub (GITHUB_ACTIONS) eller Codemagic (CM_BUILD_ID): de kastes etter kjøringen.
	if (os.Getenv("GITHUB_ACTIONS") != "true" && os.Getenv("CM_BUILD_ID") == "") || *fra == "" {
		fmt.Println("Kjøres bare på testmaskiner hos GitHub eller Codemagic, med -fra <tagg>. På en vanlig maskin ville den rørt programmet som er installert der.")
		os.Exit(2)
	}
	tmp, err := os.MkdirTemp("", "oppgradering")
	maa(err)
	pub, priv, err := ed25519.GenerateKey(nil)
	maa(err)
	gammel := bygg(tmp, "refs/tags/"+*fra, "0.0.1", 100, hex.EncodeToString(pub))
	ny := bygg(tmp, "HEAD", "0.0.2", nyttNr, hex.EncodeToString(pub))

	innhold, err := os.ReadFile(ny)
	maa(err)
	sum := sha256.Sum256(innhold)
	na := time.Now().UTC()
	manifest := fmt.Sprintf(`{"app":"starlink-vakt","nytt":"Prøve","versjon":"0.0.2","nr":%d,"utgitt":"%s","utloper":"%s","andel":100,"pause":false,"filer":{"%s-%s":{"navn":"prove","sha256":"%x","str":%d}}}`,
		nyttNr, na.Format(time.RFC3339), na.Add(2*time.Hour).Format(time.RFC3339), runtime.GOOS, runtime.GOARCH, sum, len(innhold))
	var ute atomic.Bool // den nye versjonen er ikke lagt ut før den gamle har målt en stund
	go http.ListenAndServe(tjener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !ute.Load():
			http.Error(w, "", http.StatusServiceUnavailable)
		case r.URL.Path == "/vakt/latest.json" || r.URL.Path == "/vakt.php" && r.URL.Query().Get("siste") != "":
			io.WriteString(w, manifest)
		case r.URL.Path == "/vakt/latest.sig":
			io.WriteString(w, hex.EncodeToString(ed25519.Sign(priv, []byte(manifest))))
		case r.URL.Path == "/vakt/prove":
			w.Write(innhold)
		default:
			http.NotFound(w, r)
		}
	}))

	// Den gamle installeres slik brukeren gjorde det.
	if runtime.GOOS == "linux" {
		exe := filepath.Join(filepath.Dir(datamappe()), "starlink-vakt")
		maa(os.MkdirAll(filepath.Dir(exe), 0o755))
		b, err := os.ReadFile(gammel)
		maa(err)
		maa(os.WriteFile(exe, b, 0o755))
		kjor("", nil, exe, "-autostart")
		kjor("", nil, "systemctl", "--user", "start", "starlink-vakt.service")
	} else {
		maa(exec.Command(gammel).Start())
	}
	s := ventPaa("0.0.1", 90*time.Second)
	sjekk("gammel versjon "+*fra+" kjører", s != nil)
	if s == nil {
		os.Exit(1)
	}
	svar := post("/api/godta", s["token"], map[string]any{"ansvar": true, "deling": false, "nett": "fiber", "postnr": "0150", "plan": "", "kit": "",
		"auto_oppdater": true, "autostart": true, "fart_hver": 24, "ping_hver": 2, "lokal": false, "ruter": "", "sted": nil})
	sjekk("veiviseren godtas", strings.Contains(svar, `"ok":true`), svar)
	profil := filepath.Join(tmp, "profil")
	sideIChrome(profil)
	time.Sleep(75 * time.Second) // minst ett helt minutt med målinger på disken
	data := datamappe()
	forst, foerFiler := status(), filer(data)
	sjekk("den gamle måler", maaletid(forst) > 0)

	ute.Store(true)
	post("/api/oppdater", forst["token"], map[string]any{})
	etter := ventPaa("0.0.2", 3*time.Minute)
	sjekk("den gamle oppgraderte seg selv", etter != nil, status()["status"])
	if etter != nil {
		for _, felt := range []string{"id", "godtatt", "postnr", "nett", "ping_hver", "fart_hver", "auto_oppdater", "deler", "lokal_paa", "autostart"} {
			sjekk("innstillingen "+felt+" er beholdt", fmt.Sprint(forst[felt]) == fmt.Sprint(etter[felt]), func() any {
				if felt == "id" {
					return ""
				}
				return []any{forst[felt], etter[felt]}
			}())
		}
		t := maaletid(etter)
		time.Sleep(15 * time.Second)
		sjekk("målingen fortsetter", maaletid(status()) > max(t, maaletid(forst)))
		na := filer(data)
		for navn, str := range foerFiler {
			ny, finnes := na[navn]
			midlertidig := strings.HasSuffix(navn, ".tmp") || strings.HasSuffix(navn, ".ny")
			sjekk("fila "+navn+" er der", finnes && (ny > 0 || str == 0) || midlertidig, str, " -> ", ny)
		}
		forside, err := hent("/")
		sjekk("forsiden svarer", err == nil && len(forside) > 10000)
		for _, m := range regexp.MustCompile(`(?:src|href)="(/?[a-z0-9-]+\.(?:js|css))`).FindAllSubmatch(forside, -1) {
			b, err := hent("/" + strings.TrimPrefix(string(m[1]), "/"))
			if err != nil || len(b) < 100 {
				sjekk("fila "+string(m[1]), false, err)
			}
		}
		for _, sti := range []string{"/api/serie?t=1", "/api/saker", "/api/historikk?p=uke&n=0", "/api/diagnose", "/changelog.txt"} {
			_, err := hent(sti)
			sjekk(sti, err == nil, err)
		}
		if dom, provd := sideIChrome(profil); provd {
			m := regexp.MustCompile(`<div class="([^"]*)" id="lokalkort"`).FindStringSubmatch(dom)
			sjekk("«Nettet mitt» vises i nettleseren", m != nil && !strings.Contains(m[1], "annen-fane") && !strings.Contains(m[1], "annet-del"), m)
		}
		if runtime.GOOS == "linux" {
			hjem, _ := os.UserHomeDir()
			b, _ := os.ReadFile(filepath.Join(hjem, ".local/share/applications/starlink-vakt.desktop"))
			sjekk("ikonet i programmenyen er fornyet", strings.Contains(string(b), "-aapne"))
		}
	}
	logg, _ := os.ReadFile(filepath.Join(data, "vakt.log"))
	sjekk("ingen krasj i loggen", !bytes.Contains(logg, []byte("panic")) && !bytes.Contains(logg, []byte("goroutine ")))
	if len(feil) > 0 {
		fmt.Printf("\n--- vakt.log ---\n%s\n%d FEIL: %s\n", logg, len(feil), strings.Join(feil, "; "))
		os.Exit(1)
	}
	fmt.Println("\nAlt gikk.")
}
