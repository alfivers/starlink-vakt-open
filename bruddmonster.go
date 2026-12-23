package main

// Mønster i bruddene (0.9.5): når på døgnet bruddene kommer, de siste 30 dagene. Planlagte brudd (antennen fikk ny
// programvare), brudd i hjemmenettet og brudd på en reservelinje er ikke med. Regnes på maskinen. Ingenting sendes.

import (
	"fmt"
	"net/http"
	"time"
)

const (
	bmDager = 30
	bmMinst = 6 // så mange brudd må til før det sies noe om mønster
	bmVindu = 3 // timer i vinduet det letes etter
)

// BruddTime er én time på døgnet: hvor mange brudd som begynte da, og hvor lenge de varte til sammen.
type BruddTime struct {
	Antall int `json:"antall"`
	Sek    int `json:"sek"`
}

// bruddMonster teller bruddene per time på døgnet (lokal tid) og sier i én setning om de samler seg.
func bruddMonster(bb []Brudd, sted *time.Location) (timer [24]BruddTime, antall int, tekst string, fra, til int) {
	fra, til = -1, -1
	for _, b := range bb {
		if b.Plan || b.AL || b.K == "lokal" {
			continue
		}
		h := time.Unix(b.S, 0).In(sted).Hour()
		timer[h].Antall++
		timer[h].Sek += b.D
		antall++
	}
	if antall == 0 {
		return timer, 0, fmt.Sprintf("Ingen brudd på linja de siste %d dagene.", bmDager), fra, til
	}
	if antall < bmMinst {
		return timer, antall, fmt.Sprintf("%d brudd de siste %d dagene. Det er for få til å se et mønster.", antall, bmDager), fra, til
	}
	best, start := 0, 0
	for h := 0; h < 24; h++ {
		n := 0
		for i := 0; i < bmVindu; i++ {
			n += timer[(h+i)%24].Antall
		}
		if n > best {
			best, start = n, h
		}
	}
	if best*2 >= antall && best >= 4 {
		fra, til = start, (start+bmVindu)%24
		return timer, antall, fmt.Sprintf("Bruddene samler seg mellom kl. %02d og %02d: %d av %d de siste %d dagene. Faste tidspunkt tyder på noe som skjer til samme tid, for eksempel omstart av utstyr, og sjelden på været.", fra, til, best, antall, bmDager), fra, til
	}
	return timer, antall, fmt.Sprintf("Bruddene er spredt utover døgnet: %d de siste %d dagene, uten noe fast tidspunkt.", antall, bmDager), fra, til
}

func (a *App) apiBruddMonster(w http.ResponseWriter, _ *http.Request) {
	timer, antall, tekst, fra, til := bruddMonster(a.lager.alleBrudd(time.Now().Unix()-bmDager*86400), time.Local)
	svarJSON(w, map[string]any{"timer": timer, "antall": antall, "dom": tekst, "fra": fra, "til": til, "dager": bmDager})
}
