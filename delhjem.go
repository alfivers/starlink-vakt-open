package main

// 0.9.1: tall fra hjemmenettet og «Ping jorda rundt» til «Norge Rundt». Sendes bare når brukeren har svart ja på
// nettopp dette (Config.DelHjem). Navnet på nettet, adresser og enheter er aldri med, og signalet er rundet av.

import "time"

// hjemTall er hvordan maskinen er koblet til ruteren: det vanlige det siste døgnet.
type hjemTall struct {
	Kobling string `json:"k"`           // kabel eller wifi
	Baand   string `json:"b,omitempty"` // 2,4, 5 eller 6 (GHz)
	Signal  int    `json:"s,omitempty"` // prosent, rundet av til nærmeste 5
	Fart    int    `json:"f,omitempty"` // Mbit/s på koblingen, rundet av til nærmeste 10
	Gen     int    `json:"g,omitempty"` // Wi-Fi-generasjon, 4 til 7
}

const jordaDelDager = 30 // eldre målinger av jorda rundt deles ikke

func rundTil(v float64, steg int) int { return int(v/float64(steg)+0.5) * steg }

// lagHjemTall regner ut det som deles. kabel er sant når maskinen er koblet med kabel, wf er nil når Wi-Fi ikke er lest.
func lagHjemTall(mm []Minutt, kabel bool, wf *Wifi) *hjemTall {
	if kabel {
		return &hjemTall{Kobling: "kabel"}
	}
	if wf == nil {
		return nil // vi vet ikke, og da gjettes det ikke
	}
	h := &hjemTall{Kobling: "wifi", Gen: wf.Gen}
	switch wf.Baand {
	case "2,4 GHz", "5 GHz", "6 GHz":
		h.Baand = wf.Baand[:len(wf.Baand)-4]
	}
	var s, f []float64
	for _, m := range mm {
		if m.WS > 0 {
			s = append(s, float64(m.WS))
		}
		if m.WF > 0 {
			f = append(f, float64(m.WF))
		}
	}
	if len(s) >= 10 {
		h.Signal = rundTil(median(s), 5)
	}
	if len(f) >= 10 {
		h.Fart = rundTil(median(f), 10)
	}
	return h
}

// jordaTilDeling gir den siste runden i hele millisekunder, når den er fersk nok og gikk over samme linje som ellers.
func jordaTilDeling(s *JordaRunde, na int64) map[string]int {
	if s == nil || s.AL || na-s.T > jordaDelDager*86400 {
		return nil
	}
	ut := map[string]int{}
	for id, v := range s.Res {
		if _, ok := finnRegion(id); ok && v >= 1 && v < 3000 {
			ut[id] = int(v + 0.5)
		}
	}
	if len(ut) == 0 {
		return nil
	}
	return ut
}

// hjemTilDeling samler tallene like før sending.
func (a *App) hjemTilDeling() (*hjemTall, map[string]int) {
	na := time.Now().Unix()
	siste, _, _ := jordaLogg.tall()
	a.mu.Lock()
	valg := a.cfg.Tilkobling
	a.mu.Unlock()
	a.lokal.mu.Lock()
	wf := a.lokal.wifi
	a.lokal.mu.Unlock()
	kabel := valg == "kabel" || valg == "" && gaarPaaKabel()
	return lagHjemTall(a.lager.minutter(na-86400), kabel, wf), jordaTilDeling(siste, na)
}
