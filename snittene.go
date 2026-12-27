package main

import "math"

// snittTall er snittene øverst i oversikten. De bygger på opptil 30 dager med minutter, så de regnes bare ut på nytt
// når det har kommet et nytt minutt eller en ny fartstest. Det sparer mye på en Raspberry Pi.
type snittTall struct {
	oppetid map[string]any
	fart7   map[string]float64
	fartAL  map[string]float64 // det samme for testene tatt på en annen linje enn Starlink (reserve, VPN) (0.9.6)
	egen7   map[string]float64
	ping    map[string]any
	veier   *ToVeier
	dekning *Dekning
}

func (l *Lager) snittene(t int64) *snittTall {
	l.mu.RLock()
	n := [5]int64{t / 60, int64(len(l.min)), int64(len(l.fart)), 0, antUtgave.Load()}
	if len(l.min) > 0 {
		n[3] = l.min[len(l.min)-1].T
	}
	l.mu.RUnlock()
	l.snittMu.Lock()
	defer l.snittMu.Unlock()
	if l.snitt != nil && l.snittNr == n {
		return l.snitt
	}
	l.snitt, l.snittNr = regnSnitt(l.minutter(t-30*86400), l.alleFart(t-7*86400), t), n
	return l.snitt
}

// oppetidPst er oppetiden i prosent med tre desimaler, avrundet ned: 100 betyr at det ikke var ett sekund med brudd.
func oppetidPst(ute, alt float64) float64 {
	if alt <= 0 {
		return 0
	}
	return math.Floor(math.Max(0, 1-ute/alt)*100000+1e-6) / 1000
}

// regnSnitt går gjennom minuttene én gang. mm er sortert etter tid.
func regnSnitt(mm []Minutt, ff []Fart, t int64) *snittTall {
	s := &snittTall{oppetid: map[string]any{}}
	fra := func(sek int64) []Minutt {
		for i, m := range mm {
			if m.T >= t-sek {
				return mm[i:]
			}
		}
		return nil
	}
	for navn, dager := range map[string]int64{"d1": 1, "d7": 7, "d30": 30} {
		d := fra(dager * 86400)
		if len(d) == 0 {
			s.oppetid[navn] = nil
			continue
		}
		var ute int
		for _, m := range d {
			ute += m.O
		}
		s.oppetid[navn] = oppetidPst(float64(ute), float64(len(d)*60))
	}
	if len(ff) > 0 {
		var ned, opp, last, nedAL, oppAL []float64
		for _, f := range ff {
			if f.AL {
				nedAL, oppAL = append(nedAL, float64(f.Ned)), append(oppAL, float64(f.Opp))
				continue
			}
			ned, opp = append(ned, float64(f.Ned)), append(opp, float64(f.Opp))
			if f.PNed > 0 {
				last = append(last, float64(f.PNed))
			}
		}
		if len(nedAL) > 0 {
			s.fartAL = map[string]float64{"ned": median(nedAL), "opp": median(oppAL), "n": float64(len(nedAL))}
		}
		if len(ned) > 0 {
			s.fart7 = map[string]float64{"ned": median(ned), "opp": median(opp), "plast": median(last), "n": float64(len(ned))}
		}
	}
	if d := fra(7 * 86400); len(d) > 0 {
		var p []float64
		var tap, jit float64
		nj, vanlige := 0, 0
		for _, m := range d {
			if !m.SP && !m.F {
				vanlige++
			}
		}
		maalt := 0
		for _, m := range d {
			if m.F { // vår egen hastighetstest fylte linja
				continue
			}
			maalt++
			tap += float64(m.L)
			if m.SP && vanlige >= timeMinst { // maskinen sparte strøm: svartidene sier ikke hvordan linja var
				continue
			}
			nj++
			if m.A > 0 {
				p = append(p, float64(m.A))
			}
			jit += float64(m.J)
		}
		s.egen7 = map[string]float64{"ping": median(p), "tap": tap / float64(max(maalt, 1)), "jitter": jit / float64(max(nj, 1))}
	}
	s.dekning = dekningFor(mm, t)
	s.veier = toVeier(fra(7 * 86400))
	s.ping = map[string]any{"time": pingSnitt(fra(3600)), "dogn": pingSnitt(fra(86400))}
	return s
}

// fartForLinja gir farten som gjelder linja trafikken går på nå: testene fra den vanlige linja, eller testene fra
// en annen vei (reserve, VPN) når trafikken går der. «Bra for …» bruker den, så et merke aldri bygger på feil linje.
func fartForLinja(vanlig, annen map[string]float64, annenVei bool) map[string]float64 {
	if annenVei {
		return annen
	}
	return vanlig
}
