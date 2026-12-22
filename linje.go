package main

// 0.9.0: tidsvalget i den store grafen på forsiden. Grafen viser det siste kvarteret sekund for sekund, og herfra
// kommer punktene når brukeren velger en time, et døgn, en uke eller en måned. Alt er målt og lagret på maskinen.

import (
	"math"
	"net/http"
	"slices"
	"time"
)

// linjeSteg er lengden på hver periode og hvor mange sekunder hvert punkt dekker.
var linjeSteg = map[string][2]int64{"1t": {3600, 60}, "24t": {86400, 300}, "7d": {7 * 86400, 1800}, "30d": {30 * 86400, 7200}}

// linjeFelt henter tallet fra et minutt. ok er usant når det ikke ble målt da. Er snitt sant, regnes snittet (jitter og
// tap), ellers midtverdien.
var linjeFelt = map[string]struct {
	snitt bool
	hent  func(Minutt) (float32, bool)
}{
	"a":    {false, func(m Minutt) (float32, bool) { return m.A, m.A > 0 }},
	"b":    {false, func(m Minutt) (float32, bool) { return m.B, m.B > 0 }},
	"v":    {false, func(m Minutt) (float32, bool) { return m.V, m.V > 0 }},
	"rut":  {false, func(m Minutt) (float32, bool) { return m.R, m.R > 0 }},
	"pop":  {false, func(m Minutt) (float32, bool) { return m.PP, m.PP > 0 }},
	"ptap": {true, func(m Minutt) (float32, bool) { return m.PD, m.DN }},
	"jit":  {true, func(m Minutt) (float32, bool) { return m.J, m.N > 0 && (m.A > 0 || m.B > 0) }},
	"tap":  {true, func(m Minutt) (float32, bool) { return m.L, m.N > 0 }},
	"wifi": {false, func(m Minutt) (float32, bool) { return float32(m.WS), m.WS > 0 }},
	"wf":   {false, func(m Minutt) (float32, bool) { return float32(m.WF), m.WF > 0 }},
}

// linjePunkter gir [tid, verdi, høyeste minutt] for hvert steg som er målt. For Wi-Fi er det laveste minuttet som
// betyr noe, så der er det siste tallet det laveste.
func linjePunkter(mm []Minutt, felt string, fra, steg int64) [][3]float64 {
	ut := [][3]float64{}
	f, ok := linjeFelt[felt]
	if !ok {
		return ut
	}
	var bit []float64
	var t int64
	ferdig := func() {
		if len(bit) == 0 {
			return
		}
		var v, topp float64
		for _, x := range bit {
			v, topp = v+x, max(topp, x)
		}
		if felt == "wifi" || felt == "wf" {
			topp = slices.Min(bit)
		}
		if v /= float64(len(bit)); !f.snitt {
			v = median(bit)
		}
		ut = append(ut, [3]float64{float64(t), math.Round(v*100) / 100, math.Round(topp*100) / 100})
		bit = nil
	}
	for _, m := range mm {
		if m.T < fra {
			continue
		}
		if x := m.T - m.T%steg; x != t {
			ferdig()
			t = x
		}
		if v, ok := f.hent(m); ok {
			bit = append(bit, float64(v))
		}
	}
	ferdig()
	return ut
}

// linjeTrafikk gir [time, snitt ned, snitt opp, høyeste sekund] i Mbit/s. Trafikken lagres time for time.
func linjeTrafikk(timer []ForbrukTid, fra int64) [][4]float64 {
	ut := [][4]float64{}
	for _, x := range timer {
		if x.T < fra || x.S < 60 {
			continue
		}
		mbit := func(b float64) float64 { return math.Round(b*8/float64(x.S)/1e4) / 100 }
		ut = append(ut, [4]float64{float64(x.T), mbit(x.Ned), mbit(x.Opp), float64(max(x.TN, x.TO))})
	}
	return ut
}

func (a *App) apiLinje(w http.ResponseWriter, r *http.Request) {
	p, felt := linjeSteg[r.URL.Query().Get("p")], r.URL.Query().Get("f")
	na := time.Now().Unix()
	if p[0] == 0 {
		svarJSON(w, map[string]any{"ok": false})
		return
	}
	fra := na - p[0]
	ut := map[string]any{"ok": true, "fra": fra, "til": na, "steg": p[1]}
	if felt == "ned" {
		if !fraMaskinen(r) || p[0] < 86400 { // forbruket er stengt for andre på hjemmenettet, og minuttene lagres ikke
			ut["ok"] = false
			svarJSON(w, ut)
			return
		}
		forbruket.mu.Lock()
		timer := append([]ForbrukTid(nil), forbruket.Timer...)
		forbruket.mu.Unlock()
		ut["steg"], ut["p"] = 3600, linjeTrafikk(timer, fra)
		svarJSON(w, ut)
		return
	}
	if _, ok := linjeFelt[felt]; !ok {
		ut["ok"] = false
		svarJSON(w, ut)
		return
	}
	ut["p"] = linjePunkter(a.lager.alleMinutter(fra), felt, fra, p[1])
	brudd := [][2]int64{}
	for _, b := range a.lager.hvertBrudd(fra) {
		brudd = append(brudd, [2]int64{b.S, int64(b.D)})
	}
	ut["brudd"] = brudd
	svarJSON(w, ut)
}
