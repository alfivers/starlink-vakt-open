package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Ruteren skal bare få rene lesespørsmål uten innhold: get_status (1004), get_history (1007) og klientlista (3002).
func TestSporsmalTilRuterenErBareLesing(t *testing.T) {
	for nr, s := range map[int][]byte{1004: ruterSporStatus, 1007: ruterSporHist} {
		if vil := append([]byte{0, 0, 0, 0, 3}, pbBlokk(nr)...); !bytes.Equal(s, vil) {
			t.Errorf("spørsmål %d er % x, ventet % x", nr, s, vil)
		}
	}
}

func TestTolkRuterStatus(t *testing.T) {
	b := pbBlokk(3004,
		pbBlokk(3, pbBlokk(1, []byte("Router-hemmelig"))), pbBlokk(1003, []byte("203.0.113.7")), pbBlokk(1036, []byte("203.0.113.8")), pbBlokk(1023, []byte("ut-hemmelig")),
		pbDes(1013, 1.24), pbDes(1012, 0), pbDes(1015, 31.6), pbDes(1014, 0.02), pbDes(1020, 0.004), pbDes(1005, 38), pbDes(1021, 0.01),
		pbBlokk(1008, pbDes(1, 0.62), pbDes(2, 0.1), pbDes(3, 0.05), pbDes(4, 0.4)), pbBlokk(1009),
		pbBlokk(1010, pbTall(1, 1), pbTall(2, 0), pbTall(21, 1), pbTall(99, 1)), pbDes(1030, 7200), pbTall(1035, 1))
	s := tolkRuterStatus(b)
	if s == nil || s.Antenne == nil || s.Antenne.Ms != 1.2 || s.Punkt.Ms != 31.6 || s.Punkt.Tap != 2 || s.Punkt.Tap5 != 0.4 || s.Nett.Tap5 != 1 || s.Punkt6 != nil {
		t.Fatalf("%+v", s)
	}
	if s.B24 == nil || s.B24.Opptatt != 62 || s.B24.Eget != 15 || s.B24.Naboer != 40 || s.B5 != nil {
		t.Fatalf("bånd %+v %+v", s.B24, s.B5)
	}
	if len(s.Varsler) != 2 || s.IPSek != 7200 || !s.UtenNet {
		t.Fatalf("%+v", s)
	}
	j, _ := json.Marshal(s)
	for _, x := range []string{"203.0.113", "hemmelig"} {
		if strings.Contains(string(j), x) {
			t.Errorf("svaret har med %q", x)
		}
	}
	if tolkRuterStatus(pbBlokk(2004, pbDes(1009, 1))) != nil {
		t.Error("et svar fra antennen er ikke et svar fra ruteren")
	}
}

func TestTolkRuterHist(t *testing.T) {
	// Ringbuffer med åtte plasser, ti målinger gjort: den eldste er plass 2, den nyeste plass 1.
	ring := []float32{1, 1, 0, 0, 0, 0, 1, 1}
	b := pbBlokk(3006, pbTall(2, 10), pbPakket(1005, ring...),
		pbBlokk(1009, pbBlokk(1, []byte("10.9.8.7")), pbBlokk(2, pbPakket(2, 0, 0, 0, 0, 0.5, 0.5, 0.5, 0.5))))
	tap, _, ok := tolkRuterHist(b, 1_800_000_000)
	if !ok || len(tap) != 2 {
		t.Fatalf("%v %+v", ok, tap)
	}
	if g := tap[0]; g.Navn != "Google" || len(g.Serie) != 2 || g.Serie[0] != 0 || g.Serie[1] != 100 || g.Snitt != 50 || g.Verst != 100 {
		t.Errorf("%+v", g)
	}
	j, _ := json.Marshal(tap)
	if strings.Contains(string(j), "10.9.8.7") || tap[1].Navn != "Navnetjeneren (DNS)" {
		t.Errorf("%s", j)
	}
	if s, ok := tapSerie("x", ring, 5); !ok || len(s.Serie) != 1 {
		t.Errorf("bare det som er målt skal være med: %+v", s)
	}
}

func TestStarlinksEgenLogg(t *testing.T) {
	na := time.Now().Unix()
	ux := func(grunn uint64, s int64, sek float64) []byte {
		return pbBlokk(1, pbTall(1, 1), pbTall(2, grunn), pbTall(3, uint64(s)*1e9), pbTall(4, uint64(sek*1e9)), pbBlokk(12, []byte("hemmelig-id")), pbBlokk(6, pbBlokk(1, []byte("aa:bb"))))
	}
	b := bytes.Join([][]byte{ux(29, na-600, 90), ux(29, na-500, 3), ux(6, na-400, 3), ux(777, na-300, 3), ux(14, na-9*86400, 3), ux(14, na-200, 0)}, nil)
	l := tolkUXLogg(b, na)
	if len(l) != 3 {
		t.Fatalf("brudd, ukjente og gamle skal ikke med: %+v", l)
	}
	h := uxNye(l, []Hendelse{{T: na - 250, Slag: "sl_14"}})
	if len(h) != 1 || h[0].T != na-600 || !strings.Contains(h[0].Tekst, "1 min 30 sek") || h[0].Gruppe != "antenne" {
		t.Fatalf("%+v", h)
	}
	g := &Logg{l: []Hendelse{{T: na - 1000}, {T: na - 100}}}
	g.fraStarlink(l)
	g.fraStarlink(l)
	if a := g.alle(); len(a) != 4 || a[1].T != na-600 || a[3].T != na-100 {
		t.Fatalf("%+v", a)
	}
	g.toem()
	if g.fraStarlink(l); len(g.alle()) != 0 {
		t.Error("tømt logg skal ikke fylles med det gamle igjen")
	}
}

func TestNyeFeltFraAntennen(t *testing.T) {
	s, ok := tolkDishSvar(pbBlokk(2004, pbDes(1009, 30), pbBlokk(2000, pbTall(7, 1), pbTall(9, 3)), pbBlokk(1043, pbDes(6, 61.26), pbDes(7, 8))))
	if !ok || s.OppdKl != 3 || !s.OppdVent || s.WattAnt != 61.3 || s.WattRut != 8 {
		t.Fatalf("%v %+v", ok, s)
	}
	na := time.Now().Unix()
	_, _, bb, ok := tolkDishHist(pbBlokk(2006, pbBlokk(1009, pbTall(1, 6), pbTall(2, uint64(na-60)*1e9), pbTall(3, 2e9), pbTall(4, 1))), na)
	if !ok || len(bb) != 1 || !bb[0].SW {
		t.Fatalf("%+v", bb)
	}
}

func TestKlientDetaljer(t *testing.T) {
	k := tolkKlienter(pbBlokk(3002, pbBlokk(1, pbBlokk(1, []byte("tv")), pbTall(9, 3), pbBlokk(6, pbTall(1, 5), pbTall(8, 866)), pbBlokk(40, pbDes(3, 0.01), pbDes(4, 4)), pbBlokk(52, pbTall(1, 1)), pbTall(32, 2))))
	if len(k) != 1 || k[0].Baand != "5 GHz" || k[0].RNed != 866 || k[0].Ping != 4 || k[0].Tap != 1 || !k[0].Bremse || k[0].Hopp != 2 {
		t.Fatalf("%+v", k)
	}
}

const (
	provDiscord = "https://discord.com/api/webhooks/123456789012345678/" + "abcdefghijabcdefghijabcdefghij"
	provSlack   = "https://hooks.slack.com/services/" + "TAAAAAA/BAAAAAA/aaaaaaaaaaaaaaaaaaaa"
)

func TestHookGodtarBareDiscordOgSlack(t *testing.T) {
	if hookTjeneste(provDiscord) != "Discord" || hookTjeneste(provSlack) != "Slack" {
		t.Error("vanlige lenker skal godtas")
	}
	for _, s := range []string{"", "http" + provDiscord[5:], "https://example.com/api/webhooks/1/2", "https://discord.com.example.com" + provDiscord[19:], "https://a@discord.com" + provDiscord[19:],
		"https://discord.com:8443" + provDiscord[19:], provDiscord + "?x=1", provDiscord + "/../..", "https://192.168.1.1/api/webhooks/123456/abcdefghijabcdefghijabcdefghij", "file:///c:/x", provSlack + "#x"} {
		if n := hookTjeneste(s); n != "" {
			t.Errorf("%q ble godtatt som %s", s, n)
		}
	}
}

type rundTur func(*http.Request) (*http.Response, error)

func (f rundTur) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHookMelding(t *testing.T) {
	var fikk string
	kl := &http.Client{Transport: rundTur(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		fikk = string(b)
		return &http.Response{StatusCode: 204, Status: "204", Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})}
	b := Brudd{S: 1_800_000_000, D: 95, K: "hindring", Merk: "min egen merknad"}
	if err := hookSend(context.Background(), kl, provSlack, hookTekst(b)); err != nil || !strings.Contains(fikk, `"text"`) || !strings.Contains(fikk, "1 min 35 sek") || strings.Contains(fikk, "merknad") {
		t.Errorf("%v %s", err, fikk)
	}
	kl.Transport = rundTur(func(r *http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF })
	if err := hookSend(context.Background(), kl, provDiscord, "x"); err == nil || strings.Contains(err.Error(), "abcdefghij") {
		t.Errorf("feilen skal ikke røpe lenken: %v", err)
	}
	a := &App{cfg: Config{Hook: provDiscord, HookPaa: true}}
	if j, _ := json.Marshal(a.hookStatus()); strings.Contains(string(j), "abcdefghij") || !strings.Contains(string(j), "Discord") {
		t.Errorf("%s", j)
	}
}

func TestFortell(t *testing.T) {
	na := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	fra := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC).Unix()
	var mm []Minutt
	for i := range int64(1440) {
		p := float32(25)
		if i/60 == 20 {
			p = 40
		}
		mm = append(mm, Minutt{T: fra + i*60, A: p, N: 20})
	}
	ss := fortell(fortellInn{mm: mm, trafikk: []ForbrukTid{{T: fra + 20*3600, Ned: 12e9}}}, na)
	if len(ss) != 3 || !strings.Contains(ss[0], "I går, mandag, var linja oppe hele døgnet") || !strings.Contains(ss[1], "kl. 20 (40 ms)") || !strings.Contains(ss[2], "12 GB, mest mellom kl. 20 og 21, og siden midnatt har det vært rolig") {
		t.Errorf("%q", ss)
	}
	sno, vind := "heavysnow", 14.0
	ss = fortell(fortellInn{mm: mm, vaer: []Vaer{{T: fra + 13*3600, Sym: &sno, Vind: &vind}}, brudd: []Brudd{{S: fra + 13*3600 + 60, D: 80, K: "hindring"}, {S: fra + 50, D: 5, K: "nett"}, {S: fra + 90, D: 900, K: "lokal"}, {S: fra + 87000, D: 4}}}, na)
	if len(ss) != 3 || !strings.Contains(ss[0], "2 brudd, til sammen 1 min 25 sek") || !strings.Contains(ss[1], "13:01") || !strings.Contains(ss[1], "det snødde og vinden var 14 m/s") || !strings.Contains(ss[2], "ett brudd") {
		t.Errorf("%q", ss)
	}
	if ss := fortell(fortellInn{mm: mm[:100]}, na); ss != nil {
		t.Errorf("for lite målt: %q", ss)
	}
}

func TestMaaned(t *testing.T) {
	l := nyttLager(t.TempDir())
	na := time.Date(2026, 12, 22, 9, 0, 0, 0, time.Local)
	d := time.Date(2026, 11, 10, 12, 0, 0, 0, time.Local)
	for i := range int64(60) {
		m := Minutt{T: d.Unix() + i*60, A: 30, N: 20}
		if i < 2 {
			m.O = 60
		}
		leggTilLinje(l.dagFil(d), m)
	}
	x := l.maaned(d, na)
	if x.M != "2026-11" || x.Navn != "november 2026" || len(x.Dager) != 30 || x.Sum.Min != 60 || x.Sum.Ute != 120 || x.Verst == nil || x.Verst.T != midnatt(d).Unix() {
		t.Errorf("%+v verst %+v", x.Sum, x.Verst)
	}
	if y := l.maaned(na, na); len(y.Dager) != 22 || y.Verst != nil || y.Sum.Min != 0 {
		t.Errorf("%+v", y)
	}
}

func TestLandet(t *testing.T) {
	fil := filepath.Join(t.TempDir(), "landet.json")
	x := &Landet{fil: fil}
	na := int64(1_800_000_000)
	bilde := func(laget int64) json.RawMessage {
		b, _ := json.Marshal(map[string]any{"radar": map[string]any{"laget": laget, "fylker": []LandFylke{{"Troms", 4, 1, "sno"}, {"Oslo", 3, 9, "regn"}, {"<b>", 3, 0, "tull"}}}})
		return b
	}
	x.nytt(bilde(na), na)
	x.nytt(bilde(na+60), na+60)
	x.nytt(bilde(na+3600), na+3600)
	x.nytt(json.RawMessage(`{"radar":5}`), na)
	x.nytt(nil, na)
	if b := x.mellom(0, na*2); len(b) != 2 || len(b[0].F) != 1 || b[0].F[0].Navn != "Troms" {
		t.Fatalf("%+v", b)
	}
	y := &Landet{}
	if y.last(fil); len(y.l) != 2 {
		t.Error("ble ikke lagret")
	}
	x.nytt(bilde(na+landAlder+1800), na+landAlder+1800)
	if len(x.l) != 2 {
		t.Errorf("gamle bilder skal kastes: %d", len(x.l))
	}
}

func TestHimmelOverTid(t *testing.T) {
	x := &HimmelHist{fil: filepath.Join(t.TempDir(), "himmel.json")}
	d := time.Date(2026, 6, 1, 12, 0, 0, 0, time.Local)
	h := &Himmel{R: 10, C: 10, D: make([]uint8, 100)}
	for i := range 50 {
		h.D[i] = 101
	}
	h.D[0] = 1
	for i := range 100 {
		x.maalt(h, d.AddDate(0, 0, i))
		x.maalt(h, d.AddDate(0, 0, i).Add(time.Hour))
	}
	if n := len(x.l); n < 24 || n > 32 {
		t.Errorf("%d dager lagret", n)
	}
	if m, hi := himmelTall(h.D); m != 50 || hi != 2 {
		t.Errorf("%v %v", m, hi)
	}
	y := &HimmelHist{}
	if y.last(x.fil); len(y.l) < 20 {
		t.Errorf("leste %d", len(y.l))
	}
}

func TestSwFerdigLogg(t *testing.T) {
	f := []Programvare{{Sw: "a", Ferdig: true, Nivaa: "likt"}, {Sw: "b"}}
	e := []Programvare{{Sw: "a", Ferdig: true, Nivaa: "likt"}, {Sw: "b", Ferdig: true, Nivaa: "verre", Dom: "x"}}
	if h := swFerdigLogg(f, e, 5); len(h) != 1 || !strings.Contains(h[0].Tittel, "dårligere") {
		t.Errorf("%+v", h)
	}
	if h := swFerdigLogg(e, e, 5); len(h) != 0 {
		t.Error("skal bare meldes én gang")
	}
}
