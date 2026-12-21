package main

import (
	"os"
	"strings"
	"testing"
)

func TestRiktigSlag(t *testing.T) {
	for _, p := range []struct {
		ip string
		v6 bool
		ut string
	}{{"203.0.113.7", false, "203.0.113.7"}, {"203.0.113.7", true, ""}, {"2001:db8::1", true, "2001:db8::1"}, {"2001:db8::1", false, ""}, {"<b>", false, ""}, {"", true, ""}} {
		if u := riktigSlag(p.ip, p.v6); u != p.ut {
			t.Errorf("%q v6=%v ble %q", p.ip, p.v6, u)
		}
	}
}

func TestSkalSpoerreIP(t *testing.T) {
	na := int64(100000)
	if skalSpoerreIP(na, na-600, true, nil) || !skalSpoerreIP(na, na-3600, true, nil) {
		t.Error("skal spørre en gang i timen")
	}
	if !skalSpoerreIP(na, na-600, true, []Brudd{{S: na - 300, D: 60}}) || skalSpoerreIP(na, na-600, true, []Brudd{{S: na - 900, D: 60}}) {
		t.Error("skal spørre på nytt når et brudd er over, men bare etter nye brudd")
	}
	if !skalSpoerreIP(na, na-120, false, nil) || skalSpoerreIP(na, na-60, false, nil) {
		t.Error("skal prøve igjen etter to minutter når den ikke fant noe")
	}
}

// Adressene skal aldri med i det som sendes, i diagnosen eller i rapporter.
func TestMinIPBareLokalt(t *testing.T) {
	ff, _ := os.ReadDir(".")
	for _, f := range ff {
		n := f.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") || n == "minip.go" || n == "mer.go" || n == "web.go" {
			continue
		}
		b, _ := os.ReadFile(n)
		if s := string(b); strings.Contains(s, "minIPNaa") || strings.Contains(s, "lesMinIP") || strings.Contains(s, "spoerMinIP") {
			t.Errorf("%s bruker den offentlige adressen", n)
		}
	}
}
