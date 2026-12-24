package main

// Melding til Discord eller Slack når nettet har vært borte (0.8.7). Av til brukeren selv slår det på.
//
// Meldingen sendes når nettet er tilbake: mens det er borte, kommer ingenting ut. Den inneholder når bruddet var,
// hvor lenge det varte og hvilken type årsak det hadde. Aldri IP-adresse, sted, navn på nettet eller enheter.
// Lenken er en nøkkel til kanalen din. Den ligger bare i innstillingene på maskinen, vises aldri igjen i
// oversikten og skrives aldri i loggen.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	hookMinst   = 30 // sekunder: kortere brudd meldes ikke
	hookMaksDgn = 20
)

var (
	reDiscord = regexp.MustCompile(`^/api/(v[0-9]{1,2}/)?webhooks/[0-9]{5,30}/[A-Za-z0-9_-]{20,200}$`)
	reSlack   = regexp.MustCompile(`^/services/[A-Za-z0-9]{5,30}/[A-Za-z0-9]{5,30}/[A-Za-z0-9]{10,60}$`)
)

// hookTjeneste godtar bare vanlige lenker til Discord og Slack, og sier hvilken det er. Tom = ikke godtatt.
func hookTjeneste(s string) string {
	if len(s) > 400 {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	switch u.Host { // en port i lenken gjør at den ikke stemmer
	case "discord.com", "discordapp.com":
		if reDiscord.MatchString(u.Path) {
			return "Discord"
		}
	case "hooks.slack.com":
		if reSlack.MatchString(u.Path) {
			return "Slack"
		}
	}
	return ""
}

// hookTekst er hele meldingen for ett brudd.
func hookTekst(b Brudd) string {
	fra, til := time.Unix(b.S, 0), time.Unix(b.S+int64(b.D), 0)
	t := "Starlink-vakt: nettet var borte i " + varselVarighet(b.D) + ", fra kl. " + fra.Format("15:04") + " til " + til.Format("15:04") + "."
	if x := varselAarsak[b.K]; x != "" {
		t += " Trolig årsak: " + x + "."
	}
	return t
}

var hookKlient = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func hookSend(ctx context.Context, kl *http.Client, lenke, tekst string) error {
	felt := map[string]any{"text": tekst}
	switch hookTjeneste(lenke) {
	case "":
		return errors.New("lenken er ikke gyldig")
	case "Discord":
		felt = map[string]any{"content": tekst, "allowed_mentions": map[string]any{"parse": []string{}}}
	}
	b, _ := json.Marshal(felt)
	req, err := http.NewRequestWithContext(ctx, "POST", lenke, bytes.NewReader(b))
	if err != nil {
		return errors.New("lenken er ikke gyldig")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "starlink-vakt/"+versjon)
	res, err := kl.Do(req)
	if err != nil {
		return errors.New("fikk ikke kontakt") // feilen fra Go inneholder lenken, så den gis ikke videre
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode/100 != 2 {
		return errors.New("tjenesten svarte " + res.Status)
	}
	return nil
}

func (a *App) hookValg() (lenke string, paa bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.Hook, a.cfg.HookPaa
}

// hookStatus er det oversikten får vite: om den er på, og hvilken tjeneste. Aldri lenken.
func (a *App) hookStatus() map[string]any {
	lenke, paa := a.hookValg()
	return map[string]any{"paa": paa && lenke != "", "tjeneste": hookTjeneste(lenke)}
}

// hookLokke ser etter brudd som er over, og sender én melding for hvert når linja svarer igjen.
func (a *App) hookLokke(ctx context.Context) {
	sett := time.Now().Unix() // brudd fra før programmet startet, meldes ikke
	var sendt []int64
	forsok := 0
	for {
		vent := 10 * time.Second
		if forsok >= 5 {
			vent = 30 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(vent):
		}
		na := time.Now().Unix()
		lenke, paa := a.hookValg()
		if !paa || lenke == "" || !a.godtatt() {
			sett, forsok = na, 0
			continue
		}
		if maalPause.Load() || !linjaSvarer(a.maal.naa(), na, a.maal.utenNett.Load()) {
			continue
		}
		for _, b := range a.lager.hvertBrudd(sett - 2*86400) {
			if b.S+int64(b.D) <= sett || b.D < hookMinst || b.Plan { // antennen som oppdaterer seg, er ikke et brudd å melde
				continue
			}
			for len(sendt) > 0 && sendt[0] < na-86400 {
				sendt = sendt[1:]
			}
			if len(sendt) < hookMaksDgn {
				if err := hookSend(ctx, hookKlient, lenke, hookTekst(b)); err != nil {
					if forsok++; forsok < 25 { // rundt ti minutter: nett og navneoppslag kan henge etter et brudd
						break // prøves igjen
					}
				} else {
					sendt = append(sendt, na)
				}
			}
			sett, forsok = b.S+int64(b.D), 0
		}
	}
}

// apiHook lagrer lenken, slår av og på, eller sender en prøve.
func (a *App) apiHook(w http.ResponseWriter, r *http.Request, b []byte) {
	var in struct {
		Lenke *string `json:"lenke"`
		Paa   *bool   `json:"paa"`
		Prov  bool    `json:"prov"`
	}
	nei := func(s string) { svarJSON(w, map[string]any{"ok": false, "why": s}) }
	if json.Unmarshal(b, &in) != nil {
		nei("Ugyldig.")
		return
	}
	if in.Lenke != nil {
		l := strings.TrimSpace(*in.Lenke)
		if l != "" && hookTjeneste(l) == "" {
			nei("Lenken må være en webhook fra Discord eller Slack.")
			return
		}
		a.mu.Lock()
		if a.cfg.Hook = l; l == "" {
			a.cfg.HookPaa = false
		}
		a.mu.Unlock()
	}
	if in.Paa != nil {
		a.mu.Lock()
		mangler := *in.Paa && a.cfg.Hook == ""
		if !mangler {
			a.cfg.HookPaa = *in.Paa
		}
		a.mu.Unlock()
		if mangler {
			nei("Lim inn lenken først.")
			return
		}
	}
	a.lagre()
	if in.Prov {
		lenke, _ := a.hookValg()
		if err := hookSend(r.Context(), hookKlient, lenke, "Starlink-vakt: prøvemelding. Du får beskjed her når nettet har vært borte i minst 30 sekunder."); err != nil {
			nei("Prøven kom ikke fram: " + err.Error() + ".")
			return
		}
	}
	svarJSON(w, map[string]any{"ok": true, "hook": a.hookStatus()})
}
