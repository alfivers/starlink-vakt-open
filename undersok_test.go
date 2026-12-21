package main

// Tester for undersøkelsen (0.8.5): rensingen, tolkingen av netsh, dommen, størrelsesgrensen og sendingen.
// Ingen av dem bruker nettet: mottaket er en lokal testserver, og det som ellers leses fra maskinen, er byttet ut.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func TestRensUndersok(t *testing.T) {
	nokkel := strings.Repeat("ab12", 10)
	inn := "Ruter 192.168.1.1 og 2a01:799:1b00:2f00::1, kort aa:bb:cc:dd:ee:ff og AA-BB-CC-DD-EE-FF. " +
		"Skriv til ola.nordmann@example.no. Mappe C:\\Users\\olanordmann\\data på STUE-PC (stue-pc), logget inn som bruker, nøkkel " + nokkel + "\x07\r\n" +
		"Kl. 14:05 den 21.12.2026 14:05, versjon 2026.11.3, antenne 2026.11.03.mr51234.2 og a1b2c3d4-e5f6-4a7b-8c9d-0123456789ab.uterm_manifest.release, " +
		"driver v22.250.1.2, Windows 11, bygg 26200.1234, tap 0,25 %, 02.01. kl. 07: ping 31 ms, brukernavn og maskinnavn\tslutt"
	ut := rensUndersok(inn, []string{`C:\Users\olanordmann`, "olanordmann", "STUE-PC", "bruker", "Ola Nordmann", "ab"})
	for _, borte := range []string{"192.168.1.1", "2a01", "1b00", "aa:bb", "ee:ff", "AA-BB", "EE-FF", "ola.nordmann", "example.no", "olanordmann", "STUE-PC", "stue-pc", "som bruker,", nokkel, "\x07", "\r", "\t"} {
		if strings.Contains(ut, borte) {
			t.Errorf("%q står igjen i %q", borte, ut)
		}
	}
	for _, igjen := range []string{"Kl. 14:05 den 21.12.2026 14:05", "versjon 2026.11.3,", "2026.11.03.mr51234.2", "a1b2c3d4-e5f6-4a7b-8c9d-0123456789ab.uterm_manifest.release",
		"driver v22.250.1.2,", "bygg 26200.1234", "tap 0,25 %", "02.01. kl. 07: ping 31 ms", "brukernavn og maskinnavn slutt", "\n", "[e-post]", "[adresse]", "[fjernet]"} {
		if !strings.Contains(ut, igjen) {
			t.Errorf("%q ble borte i %q", igjen, ut)
		}
	}
	// Fritekstsvaret: én linje, uten adresser, høyst 300 tegn.
	if f := rensFritekst("Ny ruter\nfra  naboen, ring kari@example.no eller se 10.0.0.7", nil); f != "Ny ruter fra naboen, ring [e-post] eller se [adresse]" {
		t.Errorf("fritekst ble %q", f)
	}
	if f := rensFritekst(strings.Repeat("æ", 500), nil); utf8.RuneCountInString(f) != undersokEndretMaks {
		t.Errorf("fritekst på %d tegn", utf8.RuneCountInString(f))
	}
}

const netshEngelsk = "\r\nInterface name: Wi-Fi\r\n\r\n" +
	"    Driver                    : Intel(R) Wi-Fi 6E AX211 160MHz\r\n" +
	"    Vendor                    : Intel Corporation\r\n" +
	"    Provider                  : Intel\r\n" +
	"    Date                      : 6/11/2023\r\n" +
	"    Version                   : 22.250.1.2\r\n" +
	"    INF file                  : oem52.inf\r\n" +
	"    Type                      : Native Wi-Fi Driver\r\n" +
	"    Radio types supported     : 802.11b 802.11g 802.11n 802.11a 802.11ac 802.11ax\r\n" +
	"    FIPS 140-2 mode supported : Yes\r\n" +
	"    802.11w Management Frame Protection supported : Yes\r\n" +
	"    Hosted network supported  : No\r\n" +
	"    Authentication and cipher supported in infrastructure mode:\r\n" +
	"                                Open            None\r\n" +
	"                                WPA2-Personal   CCMP\r\n" +
	"    Number of supported bands : 3\r\n" +
	"                                2.4 GHz  [ 0 MHz - 0 MHz]\r\n" +
	"    Wireless Display Supported: Yes (Graphics Driver: Yes, Wi-Fi Driver: Yes)\r\n" +
	"\r\nInterface name: Wi-Fi 2\r\n\r\n" +
	"    Driver                    : 802.11n USB Wireless LAN Card\r\n" +
	"    Vendor                    : Ralink Technology, Corp.\r\n" +
	"    Date                      : 4/15/2015\r\n" +
	"    Version                   : 5.1.22.0\r\n" +
	"    Radio types supported     : 802.11b 802.11g 802.11n\r\n"

// Norsk Windows: andre ledetekster, og æøå kommer som enkeltbyte fra kommandovinduet (ikke UTF-8).
const netshNorsk = "\r\nGrensesnittnavn: Wi-Fi\r\n\r\n" +
	"    Driver                    : Realtek RTL8852BE WiFi 6 802.11ax PCIe Adapter\r\n" +
	"    Leverand\x9br                : Realtek Semiconductor Corp.\r\n" +
	"    Tilbyder                  : Realtek\r\n" +
	"    Dato                      : 03.05.2024\r\n" +
	"    Versjon                   : 6001.16.154.0\r\n" +
	"    INF-fil                   : oem31.inf\r\n" +
	"    Type                      : Opprinnelig Wi-Fi-driver\r\n" +
	"    St\x9bttede radiotyper       : 802.11n 802.11ac 802.11ax\r\n" +
	"    FIPS 140-2-modus st\x9bttes   : Ja\r\n"

func TestTolkNetshDrivere(t *testing.T) {
	e := tolkNetshDrivere(netshEngelsk)
	if e == nil || e.Kort != "Intel(R) Wi-Fi 6E AX211 160MHz" || e.Leverandor != "Intel Corporation" || e.Versjon != "22.250.1.2" || e.Dato != "6/11/2023" {
		t.Fatalf("engelsk: %+v", e)
	}
	if strings.Join(e.Radio, " ") != "802.11b 802.11g 802.11n 802.11a 802.11ac 802.11ax" || wifiStandard(e.Radio) != "Wi-Fi 6" {
		t.Errorf("engelsk, radio: %v (%s)", e.Radio, wifiStandard(e.Radio))
	}
	n := tolkNetshDrivere(netshNorsk)
	if n == nil || n.Kort != "Realtek RTL8852BE WiFi 6 802.11ax PCIe Adapter" || n.Leverandor != "Realtek Semiconductor Corp." || n.Versjon != "6001.16.154.0" || n.Dato != "03.05.2024" {
		t.Fatalf("norsk: %+v", n)
	}
	if strings.Join(n.Radio, " ") != "802.11n 802.11ac 802.11ax" || wifiStandard(n.Radio) != "Wi-Fi 6" {
		t.Errorf("norsk, radio: %v", n.Radio)
	}
	// Et kort som selv heter «802.11n …» er ikke en liste med radiotyper.
	u := tolkNetshDrivere("    Driver : 802.11n USB Wireless LAN Card\n    Vendor : Ralink\n    Version : 5.1.22.0\n    Radio types supported : 802.11b 802.11g 802.11n\n")
	if u == nil || u.Kort != "802.11n USB Wireless LAN Card" || wifiStandard(u.Radio) != "Wi-Fi 4" {
		t.Errorf("usb-kort: %+v", u)
	}
	for _, tom := range []string{"", "There is no wireless interface on the system.\r\n", "Tjenesten Automatisk konfigurasjon av trådløst nett (wlansvc) kjører ikke.\r\n"} {
		if d := tolkNetshDrivere(tom); d != nil {
			t.Errorf("fant et kort i %q: %+v", tom, d)
		}
	}
	if wifiStandard([]string{"802.11be", "802.11ax"}) != "Wi-Fi 7" || wifiStandard([]string{"802.11g"}) != "" {
		t.Error("standarden ble feil")
	}
}

func TestTolkWinVerOgOsRelease(t *testing.T) {
	for inn, vil := range map[string]string{
		"\r\nMicrosoft Windows [Version 10.0.26200.1234]\r\n": "Windows 11, bygg 26200.1234",
		"\r\nMicrosoft Windows [Versjon 10.0.19045.4651]\r\n": "Windows 10, bygg 19045.4651",
		"Microsoft Windows [Version 6.1.7601]":                "Windows 6.1, bygg 7601",
		"ingenting her":                                       "",
	} {
		if f := tolkWinVer(inn); f != vil {
			t.Errorf("%q ga %q, ventet %q", inn, f, vil)
		}
	}
	if f := rensUndersok("Operativsystem: Windows 11, bygg 26200.1234 (windows-amd64)", nil); !strings.Contains(f, "26200.1234") {
		t.Errorf("versjonen ble renset bort: %q", f)
	}
	if f := tolkOsRelease("NAME=\"Debian GNU/Linux\"\nPRETTY_NAME=\"Debian GNU/Linux 12 (bookworm)\"\nID=debian\n"); f != "Debian GNU/Linux 12 (bookworm)" {
		t.Errorf("os-release ga %q", f)
	}
}

func harTall(liste []string) bool {
	siffer := regexp.MustCompile(`\d`)
	for _, l := range liste {
		if !siffer.MatchString(l) {
			return false
		}
	}
	return true
}

func TestUndersokDommen(t *testing.T) {
	frisk := undersokTall{Starlink: true, Minutter: 1400, Ping: 32, Jitter: 4, Tap: 0.05, RuterMin: 60, RuterMs: 3, PopMin: 60, PopTap: 0.1,
		Wifi: &Wifi{Signal: 85, Kanal: 36}, Dish: &DishStatus{Hindring: 0.1, Kabel: 1000}, FartNed: 180, FartOpp: 22, FartN: 9, DnsMs: 18, BruktOk: true, BruktNed: 30, BruktOpp: 12}

	// Alt i orden: ingenting under «Ikke bra», og konklusjonen peker på enheten eller tjenesten.
	d := undersokDommen(frisk)
	if len(d.IkkeBra) != 0 || len(d.Bra) < 6 || !strings.Contains(d.Konklusjon, "ser frisk ut") || !strings.Contains(d.Konklusjon, "enheten") || !strings.Contains(d.Konklusjon, "32 ms") {
		t.Errorf("frisk linje: %+v", d)
	}
	if len(d.Tiltak) == 0 || len(d.Tiltak) > 3 || !harTall(d.Bra) {
		t.Errorf("frisk linje, tiltak og tall: %+v", d)
	}

	// Svakt Wi-Fi.
	svakt := frisk
	svakt.Wifi = &Wifi{Signal: 32, Kanal: 6}
	d = undersokDommen(svakt)
	if len(d.IkkeBra) != 1 || !strings.Contains(d.IkkeBra[0], "32 %") || !strings.Contains(d.Konklusjon, "Wi-Fi") || !strings.Contains(d.Konklusjon, "32 %") {
		t.Errorf("svakt Wi-Fi: %+v", d)
	}
	if len(d.Tiltak) == 0 || !strings.Contains(d.Tiltak[0], "nærmere ruteren") {
		t.Errorf("svakt Wi-Fi, tiltak: %v", d.Tiltak)
	}

	// Hindring: både andelen fra antennen og bruddene med hindring som årsak.
	hindret := frisk
	hindret.Dish = &DishStatus{Hindring: 4.2, Kabel: 1000}
	hindret.Brudd, hindret.BruddSek, hindret.HindringSek = 6, 90, 80
	d = undersokDommen(hindret)
	if !strings.Contains(d.Konklusjon, "fri sikt") || !strings.Contains(d.Konklusjon, "4,2 %") || !harTall(d.IkkeBra) || len(d.IkkeBra) < 2 {
		t.Errorf("hindring: %+v", d)
	}
	if len(d.Tiltak) == 0 || !strings.Contains(d.Tiltak[0], "Flytt antennen") {
		t.Errorf("hindring, tiltak: %v", d.Tiltak)
	}
	bareBrudd := frisk
	bareBrudd.Brudd, bareBrudd.BruddSek, bareBrudd.HindringSek = 3, 45, 45
	if d = undersokDommen(bareBrudd); !strings.Contains(d.Konklusjon, "fri sikt") || !strings.Contains(d.Konklusjon, "45 sekunder") {
		t.Errorf("brudd med hindring som årsak: %+v", d)
	}

	// For lite data: sier det, og konkluderer ikke om linja.
	lite := undersokTall{Starlink: true, Minutter: 12, Ping: 30, Tap: 0.1}
	d = undersokDommen(lite)
	if !strings.Contains(d.Konklusjon, "12 minutter") || !strings.Contains(d.Konklusjon, "for lite") || strings.Contains(d.Konklusjon, "frisk") {
		t.Errorf("for lite data: %+v", d)
	}
	if len(d.Bra)+len(d.IkkeBra) != 0 || len(d.Tiltak) != 1 || !strings.Contains(d.Tiltak[0], "halvtime") {
		t.Errorf("for lite data, lister: %+v", d)
	}

	// Forbruket fyller linja, og hjemmenettet går foran når begge slår til.
	fullt := frisk
	fullt.BruktNed = 93
	if d = undersokDommen(fullt); !strings.Contains(d.Konklusjon, "fyller linja") || !strings.Contains(d.Konklusjon, "93 %") {
		t.Errorf("fullt forbruk: %+v", d)
	}
	fullt.RuterTap, fullt.NettTap = 6, 4
	if d = undersokDommen(fullt); !strings.HasPrefix(d.Konklusjon, "Hjemmenettet") || !strings.Contains(d.Konklusjon, "I tillegg: Forbruket") || len(d.Tiltak) != 2 {
		t.Errorf("hjemmenett og forbruk: %+v", d)
	}

	// Ikke Starlink: antennen holdes utenfor, og det sies.
	fiber := frisk
	fiber.Starlink, fiber.Dish = false, nil
	if d = undersokDommen(fiber); !strings.Contains(d.Konklusjon, "ikke er Starlink") || strings.Contains(strings.Join(d.Bra, " "), "Antennen") {
		t.Errorf("fiber: %+v", d)
	}

	// Listene er aldri null i JSON, og teksten som sendes holder seg under grensen.
	b, _ := json.Marshal(undersokDommen(lite))
	if strings.Contains(string(b), "null") {
		t.Errorf("tomme lister ble null: %s", b)
	}
	lang := undersokDom{Konklusjon: strings.Repeat("ø", 3000)}
	if n := utf8.RuneCountInString(lang.tekst()); n > undersokDomMaks {
		t.Errorf("dommen som tekst er %d tegn", n)
	}
}

func TestUndersokKroppUnderGrensen(t *testing.T) {
	for navn, rapport := range map[string]string{
		"lang":    strings.Repeat("Linja «æøå» hadde 12,5 % tap kl. 14:05\n", 6000),
		"anførsl": strings.Repeat(`"\`, 60000),
		"kort":    "Kort rapport",
	} {
		k := &undersokSak{svar: undersokSvar{Hva: "alt", Hvem: "en", Naar: "idag", Endret: strings.Repeat("å", 300)}, dom: undersokDom{Konklusjon: strings.Repeat("ø", 3000)}, rapport: rapport}
		body := undersokKropp(strings.Repeat("a", 32), strings.Repeat("b", 64), strings.Repeat("e", 109)+"@example.no", k)
		if len(body) >= undersokKroppMaks {
			t.Errorf("%s: kroppen er %d byte", navn, len(body))
		}
		var u undersokSending
		if err := json.Unmarshal(body, &u); err != nil {
			t.Fatalf("%s: ugyldig JSON: %v", navn, err)
		}
		r := u.Undersok.Rapport
		if !utf8.ValidString(r) || utf8.RuneCountInString(r) > undersokRapportMaks || utf8.RuneCountInString(u.Undersok.Dom) > undersokDomMaks {
			t.Errorf("%s: rapporten er %d tegn, dommen %d", navn, utf8.RuneCountInString(r), utf8.RuneCountInString(u.Undersok.Dom))
		}
		if navn == "kort" {
			if r != rapport {
				t.Errorf("kort rapport ble endret: %q", r)
			}
			continue
		}
		if !strings.HasSuffix(r, "… (forkortet)") || len(r) < 20000 {
			t.Errorf("%s: rapporten på %d byte slutter med %q", navn, len(r), r[max(0, len(r)-30):])
		}
		// Det som vises, er det som sendes: etter tilpasningen kortes ingenting mer.
		undersokTilpass(k)
		if k.rapport != r {
			t.Errorf("%s: tilpasset rapport er ikke den som sendes", navn)
		}
	}
}

func TestGyldigEpost(t *testing.T) {
	for _, e := range []string{"kari@example.no", "kari.nordmann+vakt@post.example.com"} {
		if !gyldigEpost(e) {
			t.Errorf("%q ble avvist", e)
		}
	}
	for _, e := range []string{"", "kari", "kari@", "@example.no", "kari@localhost", "Kari <kari@example.no>", "kari@example.no\r\nBcc: x@example.no", "kari@example.no\n", " kari@example.no",
		"kari@example.no,ola@example.no", "kari@.no", "kari@example.", strings.Repeat("a", 110) + "@example.no"} {
		if gyldigEpost(e) {
			t.Errorf("%q ble godtatt", e)
		}
	}
}

// undersokApp gir et program med godtatte vilkår der ingenting leses fra maskinen, antennen eller nettet.
func undersokApp(t *testing.T) *App {
	t.Helper()
	a, err := nyApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.cfg.Godtatt, a.cfg.VilkarNr = "2026-12-21", vilkarNr
	w, d, n, p, k, v, m, dns := undersokLesWifi, undersokLesDish, undersokNabonett, undersokLesPC, undersokPaaKabel, undersokVirtuelt, undersokMottak, dnsSist.s
	undersokLesWifi = func() *Wifi { return &Wifi{Signal: 72, Baand: "5 GHz", Kanal: 36, Fart: 866, Punkt: "9f:c4"} }
	undersokLesDish = func(context.Context, bool) (DishStatus, error) { return DishStatus{}, errors.New("ingen antenne") }
	undersokNabonett = func() string { return "36:80\n36:70\n36:20\n1:40\n11:90\n" }
	undersokLesPC = func() undersokPC {
		return undersokPC{OS: "Windows 11, bygg 26200.1234", Driver: tolkNetshDrivere(netshEngelsk)}
	}
	undersokPaaKabel = func() bool { return false }
	undersokVirtuelt = func() (bool, bool) { return false, true }
	undersokMottak = "http://127.0.0.1:1/ingen" // settes av testene som sender
	pcHusket.Lock()
	pcHusket.til = time.Time{}
	pcHusket.Unlock()
	t.Cleanup(func() {
		undersokLesWifi, undersokLesDish, undersokNabonett, undersokLesPC, undersokPaaKabel, undersokVirtuelt, undersokMottak = w, d, n, p, k, v, m
		dnsSist.mu.Lock()
		dnsSist.s = dns
		dnsSist.mu.Unlock()
		pcHusket.Lock()
		pcHusket.til = time.Time{}
		pcHusket.Unlock()
	})
	return a
}

type undersokSvaret struct {
	OK        bool        `json:"ok"`
	Why       string      `json:"why"`
	Dom       undersokDom `json:"dom"`
	Rapport   string      `json:"rapport"`
	KanSende  bool        `json:"kan_sende"`
	SendtIDag bool        `json:"sendt_i_dag"`
}

func kjorUndersok(t *testing.T, f func(http.ResponseWriter, *http.Request, []byte), inn any) undersokSvaret {
	t.Helper()
	b, _ := json.Marshal(inn)
	w := httptest.NewRecorder()
	f(w, httptest.NewRequest("POST", "/api/undersok", nil), b)
	var s undersokSvaret
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		t.Fatalf("svaret var ikke JSON: %v (%s)", err, w.Body.String())
	}
	return s
}

// leggInnMaalinger gir 90 friske minutter, ett brudd med brukerens merknad, ledd med adresser, antenne og navnetjener.
func leggInnMaalinger(a *App) {
	na := time.Now().Unix()
	start := na - na%60 - 91*60
	for i := int64(0); i < 90; i++ {
		a.lager.leggTilMinutt(Minutt{T: start + i*60, A: 30, B: 31, X: 40, J: 4, L: 0.1, N: 24, RN: true, R: 3, DN: true, H: 0.2, PP: 28})
	}
	a.lager.leggTilBrudd(Brudd{S: na - 3000, D: 20, K: "hindring", KD: "OBSTRUCTED"})
	a.lager.settEgen(na-3000, "flyttet", "Naboen Kari felte et tre")
	a.lokal.mu.Lock()
	a.lokal.paa = true
	a.lokal.ruter = net.ParseIP("192.168.68.1").To4()
	a.lokal.vei = []Ledd{{Navn: "Mesh eller egen ruter", Adr: "192.168.68.1", Merke: "TP-Link Deco", Ms: 3, Sett: true, N: 60},
		{Navn: "Starlink-antennen", Adr: dishIP, Ms: 5, Sett: true, N: 60}, {Navn: "Starlinks nett (første punkt)", Adr: starlinkPunkt, Ms: 30, Sett: true, N: 60}}
	a.lokal.dish = &DishStatus{Tid: na, Hw: "rev4_prod3", Sw: "2026.11.03.mr51234.2", Oppe: 90000, Hindring: 0.3, Retning: true, Asimut: 123.4, Hoyde: 67.8,
		OnsketAsimut: 125.6, OnsketHoyde: 66.5, Kabel: 1000, Signal: 80, SignalOk: true, PopPing: 28, Varsler: []string{"is_heating"}}
	a.lokal.mu.Unlock()
	dnsSist.mu.Lock()
	dnsSist.s = &DNSStatus{Tid: na, Tjener: "192.168.68.1", Ruter: true, Hvem: "cloudflare", Ms: 12, CfMs: 14}
	dnsSist.mu.Unlock()
}

var undersokSvarene = map[string]string{"hva": "video", "hvem": "flere", "naar": "uke", "endret": "Byttet ruter i går.\nRing meg på kari@example.no, ruteren står på 192.168.68.1"}

func TestUndersokRapportenErRenset(t *testing.T) {
	a := undersokApp(t)
	leggInnMaalinger(a)
	s := kjorUndersok(t, a.apiUndersok, undersokSvarene)
	if !s.OK || !s.KanSende || s.SendtIDag {
		t.Fatalf("fikk %+v", s)
	}
	r := s.Rapport
	for _, borte := range []string{"9f:c4", "192.168", "100.64", "Kari", "felte", "flyttet", "kari@example.no", "123,4", "123.4", "67,8", "125,6", "66,5", "\r", "\t"} {
		if strings.Contains(r, borte) {
			t.Errorf("%q står i rapporten", borte)
		}
	}
	for _, med := range []string{"Hva er tregt: video og strømming", "Én enhet eller alle: flere enheter", "Når startet det: den siste uka", "«Byttet ruter i går. Ring meg på [e-post], ruteren står på [adresse]»",
		"Målte minutter: 90", "hindring i sikten (antennens kode OBSTRUCTED)", "Mesh eller egen ruter (ser ut som TP-Link Deco)", "delt adresse hos Starlink (CGNAT)",
		"Navnetjener: cloudflare, spurt gjennom ruteren", "Signal: 72 %. Bånd: 5 GHz. Kanal: 36. Koblingshastighet: 866 Mbit/s.", "Andre nett på samme kanal (36): 2, av dem 1 sterke",
		"Operativsystem: Windows 11, bygg 26200.1234", "Intel(R) Wi-Fi 6E AX211 160MHz", "Driver: v22.250.1.2, datert 6/11/2023", "Nyeste standard: Wi-Fi 6",
		"Maskinvare: rev4_prod3. Programvare: 2026.11.03.mr51234.2.", "Oppetid: 25 t 0 min", "antennen peker 2 grader fra", "Kabelen til ruteren er koblet opp på 1000 Mbit/s",
		"Starlink-ruteren: ikke lest.", undersokIkkeMed, "Mangler i denne rapporten:"} {
		if !strings.Contains(r, med) {
			t.Errorf("%q mangler i rapporten", med)
		}
	}
	if t.Failed() {
		t.Log(r)
	}
	// Dommen bygger på de samme tallene.
	if len(s.Dom.Bra) == 0 || !strings.Contains(strings.Join(s.Dom.Bra, " "), "72 %") || len(s.Dom.Tiltak) > 3 || s.Dom.Konklusjon == "" {
		t.Errorf("dommen: %+v", s.Dom)
	}
	// Det som er lagret for sending, er det som ble vist.
	if a.sistUndersok == nil || a.sistUndersok.rapport != r || a.sistUndersok.svar.Hva != "video" {
		t.Error("den lagrede rapporten er ikke den som ble vist")
	}

	// Ugyldige svar avvises, og uten godtatte vilkår bygges ingenting.
	if u := kjorUndersok(t, a.apiUndersok, map[string]string{"hva": "alt", "hvem": "alle", "naar": "idag"}); u.OK {
		t.Error("ukjent valg ble godtatt")
	}
	a.cfg.VilkarNr = 0
	if u := kjorUndersok(t, a.apiUndersok, undersokSvarene); u.OK {
		t.Error("undersøkelsen gikk uten godtatte vilkår")
	}
}

func TestUndersokUtenStarlink(t *testing.T) {
	a := undersokApp(t)
	leggInnMaalinger(a)
	a.cfg.Nett = "fiber"
	s := kjorUndersok(t, a.apiUndersok, map[string]string{"hva": "alt", "hvem": "en", "naar": "vet-ikke"})
	if !s.OK || !strings.Contains(s.Rapport, "Hoppet over: brukeren har oppgitt at nettet ikke er Starlink.") || strings.Contains(s.Rapport, "Maskinvare:") || strings.Contains(s.Rapport, "rev4_prod3") {
		t.Errorf("rapporten for fiber: %s", s.Rapport)
	}
	if !strings.Contains(s.Rapport, "Nett: fiber") || !strings.Contains(s.Rapport, "Har noe endret seg nylig: ikke svart") || !strings.Contains(s.Dom.Konklusjon, "ikke er Starlink") {
		t.Errorf("fiber: %+v", s.Dom)
	}
}

func TestUndersokSend(t *testing.T) {
	a := undersokApp(t)
	leggInnMaalinger(a)
	var mu sync.Mutex
	var mottatt []byte
	var lengde int64
	var kodet []string
	svar := `{"ok":true}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		mottatt, lengde, kodet = b, r.ContentLength, r.TransferEncoding
		s := svar
		mu.Unlock()
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "", http.StatusBadRequest)
			return
		}
		io.WriteString(w, s)
	}))
	defer srv.Close()
	undersokMottak = srv.URL
	sendt := func() []byte {
		mu.Lock()
		defer mu.Unlock()
		b := mottatt
		mottatt = nil
		return b
	}
	ja := map[string]any{"epost": "kari@example.no", "samtykke": true}

	// Ingen rapport er bygget ennå.
	if s := kjorUndersok(t, a.apiUndersokSend, ja); s.OK || !strings.Contains(s.Why, "Kjør undersøkelsen på nytt") {
		t.Errorf("sendte uten rapport: %+v", s)
	}
	vist := kjorUndersok(t, a.apiUndersok, undersokSvarene)
	if !vist.OK {
		t.Fatalf("fikk ingen rapport: %+v", vist)
	}
	// Uten samtykke, og med ugyldig e-post.
	for _, inn := range []map[string]any{{"epost": "kari@example.no", "samtykke": false}, {"epost": "kari@example.no"}, {"epost": "kari@example.no", "samtykke": "ja"},
		{"epost": "", "samtykke": true}, {"epost": "kari", "samtykke": true}, {"epost": "Kari <kari@example.no>", "samtykke": true},
		{"epost": "kari@example.no\r\nBcc: ola@example.no", "samtykke": true}, {"epost": strings.Repeat("a", 115) + "@example.no", "samtykke": true}} {
		if s := kjorUndersok(t, a.apiUndersokSend, inn); s.OK || s.Why == "" {
			t.Errorf("%v ble godtatt", inn)
		}
	}
	// Rapporten er eldre enn en halvtime.
	a.sistUndersok.tid -= undersokFersk + 1
	if s := kjorUndersok(t, a.apiUndersokSend, ja); s.OK || !strings.Contains(s.Why, "for gammel") {
		t.Errorf("sendte en gammel rapport: %+v", s)
	}
	a.sistUndersok.tid += undersokFersk + 1
	if b := sendt(); b != nil {
		t.Fatalf("noe ble sendt før alt var i orden: %s", b)
	}

	// Serveren sier nei: teksten er norsk, og sendingen teller ikke.
	for why, tekst := range map[string]string{"for-mange": "allerede sendt en undersøkelse i dag", "fullt": "ikke rekker flere", "stengt": "stengt for øyeblikket", "epost": "ble ikke godtatt", "storrelse": "Prøv igjen senere", "": "Prøv igjen senere"} {
		mu.Lock()
		svar = `{"ok":false,"why":"` + why + `"}`
		mu.Unlock()
		if s := kjorUndersok(t, a.apiUndersokSend, ja); s.OK || !strings.Contains(s.Why, tekst) {
			t.Errorf("why=%q ga %+v", why, s)
		}
	}
	if a.cfg.UndersokSendt != 0 {
		t.Error("en avvist sending ble talt som sendt")
	}
	sendt()
	mu.Lock()
	svar = `{"ok":true}`
	mu.Unlock()

	// Alt i orden: riktig JSON, og rapporten er den brukeren så.
	if s := kjorUndersok(t, a.apiUndersokSend, ja); !s.OK {
		t.Fatalf("sendingen feilet: %+v", s)
	}
	b := sendt()
	mu.Lock()
	l, k := lengde, kodet
	mu.Unlock()
	if len(b) == 0 || len(b) >= undersokKroppMaks || l != int64(len(b)) || len(k) != 0 {
		t.Fatalf("kroppen er %d byte, Content-Length %d, Transfer-Encoding %v", len(b), l, k)
	}
	var raa map[string]json.RawMessage
	if err := json.Unmarshal(b, &raa); err != nil || len(raa) != 6 {
		t.Fatalf("kroppen har feltene %v (%v)", raa, err)
	}
	var u undersokSending
	json.Unmarshal(b, &u)
	if u.V != 1 || u.ID != a.cfg.ID || u.Nokkel != a.cfg.Nokkel || len(u.ID) != 32 || u.Ver != versjon || u.OS != osNavn() {
		t.Errorf("hodet: %+v", u)
	}
	i := u.Undersok
	if i.Epost != "kari@example.no" || i.Hva != "video" || i.Hvem != "flere" || i.Naar != "uke" || i.Endret != "Byttet ruter i går. Ring meg på [e-post], ruteren står på [adresse]" {
		t.Errorf("svarene: %+v", i)
	}
	if i.Rapport != vist.Rapport {
		t.Error("rapporten som ble sendt, er ikke den som ble vist")
	}
	if !strings.HasPrefix(i.Dom, "Konklusjon: "+vist.Dom.Konklusjon) || utf8.RuneCountInString(i.Dom) > undersokDomMaks {
		t.Errorf("dommen: %q", i.Dom)
	}
	var inni map[string]json.RawMessage
	if json.Unmarshal(raa["undersok"], &inni); len(inni) != 7 {
		t.Errorf("undersok har %d felt", len(inni))
	}
	if a.cfg.UndersokSendt == 0 || !a.cfg.HarSendt {
		t.Error("sendingen ble ikke husket")
	}
	if c, ok := lesInnstillinger(a.dir); !ok || c.UndersokSendt != a.cfg.UndersokSendt {
		t.Error("tidspunktet ble ikke lagret")
	}

	// Annen gang samme døgn: avvises her, uten at serveren spørres.
	if s := kjorUndersok(t, a.apiUndersokSend, ja); s.OK || s.Why != undersokFeil["for-mange"] {
		t.Errorf("annen sending samme døgn: %+v", s)
	}
	if b := sendt(); b != nil {
		t.Error("den andre sendingen gikk til serveren")
	}
	if s := kjorUndersok(t, a.apiUndersok, undersokSvarene); !s.OK || s.KanSende || !s.SendtIDag {
		t.Errorf("ny undersøkelse samme døgn: kan_sende=%v sendt_i_dag=%v", s.KanSende, s.SendtIDag)
	}
	// Døgnet etter går det igjen.
	a.cfg.UndersokSendt -= 86400
	if s := kjorUndersok(t, a.apiUndersokSend, ja); !s.OK || sendt() == nil {
		t.Errorf("sending døgnet etter: %+v", s)
	}
}
