package main

import (
	"encoding/json"
	"net/http"
	"net/url"
)

// Oversikten går i et eget Edge-vindu. Lenker ut av det skal åpnes i brukerens egen nettleser, og bare til
// nettstedene programmet selv lenker til.
var kjenteNettsteder = map[string]bool{
	"starlink.iversenonline.no": true, "starlink.com": true, "github.com": true, "www.hvakosterstrommen.no": true,
}

// facebookAdr er den eneste adressen hos Facebook programmet kan åpne: forsiden, for den som vil dele bildet sitt selv.
const facebookAdr = "https://www.facebook.com/"

func trygtNettsted(adr string) (string, bool) {
	if adr == facebookAdr {
		return adr, true
	}
	u, err := url.Parse(adr)
	if err != nil || u.Scheme != "https" || u.User != nil || !kjenteNettsteder[u.Host] {
		return "", false
	}
	return u.String(), true
}

func (a *App) apiApne(w http.ResponseWriter, r *http.Request, b []byte) {
	var v struct {
		URL string `json:"url"`
	}
	json.Unmarshal(b, &v)
	adr, ok := trygtNettsted(v.URL)
	if ok {
		aapneLenke(adr)
	}
	svarJSON(w, map[string]any{"ok": ok})
}
