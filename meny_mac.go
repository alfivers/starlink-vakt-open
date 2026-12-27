//go:build darwin

package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Ikon i menylinja på Mac. Det tegnes av et lite skript som kjøres med systemets eget «osascript», så
// programmet trenger ingen fremmede biblioteker. Programmet skriver tilstanden til en liten fil, og skriptet
// skriver valgene i menyen tilbake som ett ord per linje. Blir fila gammel, er programmet borte, og da fjerner
// skriptet seg selv.

// menyHver er hvor ofte ikonet ser etter noe nytt.
const menyHver = 5 * time.Second

// menyMerke er tilstanden uten pingtallet, som endrer seg hele tiden og ikke er verdt en skriving alene.
func menyMerke(t string) string {
	var ut []string
	for _, l := range strings.Split(t, "\n") {
		if !strings.HasPrefix(l, "Ping nå: ") {
			ut = append(ut, l)
		}
	}
	return strings.Join(ut, "\n")
}

const menySkript = `
function run(argv) {
  ObjC.import('Cocoa');
  var fil = argv[0];
  var app = $.NSApplication.sharedApplication;
  app.setActivationPolicy(1);
  var ut = $.NSFileHandle.fileHandleWithStandardOutput;
  function si(ord) { ut.writeData($.NSString.alloc.initWithUTF8String(ord + '\n').dataUsingEncoding(4)); }
  var farger = { gronn: $.NSColor.systemGreenColor, gul: $.NSColor.systemOrangeColor, rod: $.NSColor.systemRedColor, graa: $.NSColor.systemGrayColor };
  var punkt = $.NSStatusBar.systemStatusBar.statusItemWithLength(-1);
  var meny = $.NSMenu.alloc.init;
  meny.autoenablesItems = false;
  var linjer = [], sist = '';
  function valg(tittel, navn) {
    var m = $.NSMenuItem.alloc.initWithTitleActionKeyEquivalent(tittel, navn, '');
    m.target = mottaker; meny.addItem(m); return m;
  }
  ObjC.registerSubclass({
    name: 'VaktMeny',
    methods: {
      'aapne:': { types: ['void', ['id']], implementation: function () { si('aapne'); } },
      'fart:': { types: ['void', ['id']], implementation: function () { si('fart'); } },
      'pause:': { types: ['void', ['id']], implementation: function () { si('pause'); } },
      'stille:': { types: ['void', ['id']], implementation: function () { si('stille'); } },
      'verktoy:': { types: ['void', ['id']], implementation: function () { si('verktoy'); } },
      'avslutt:': { types: ['void', ['id']], implementation: function () { si('avslutt'); } },
      'tikk:': { types: ['void', ['id']], implementation: function () {
        var alder = -$.NSFileManager.defaultManager.attributesOfItemAtPathError(fil, null).fileModificationDate.timeIntervalSinceNow;
        if (!(alder < 120)) { app.terminate(null); return; }
        var t = ObjC.unwrap($.NSString.stringWithContentsOfFileEncodingError(fil, 4, null));
        if (!t || t === sist) return;
        sist = t;
        var d = t.split('\n'), tegn = d[0].indexOf('+lyn') >= 0 ? '\u26A1' : '\u25CF';
        var farge = farger[d[0].replace('+lyn', '')] || farger.graa;
        var a = $.NSMutableAttributedString.alloc.initWithString(tegn);
        a.addAttributeValueRange($.NSForegroundColorAttributeName, farge, $.NSMakeRange(0, a.length));
        punkt.button.attributedTitle = a;
        punkt.button.toolTip = d.slice(1).join('\n');
        for (var i = 0; i < linjer.length; i++) linjer[i].title = d[i + 1] || '';
        for (var j = 0; j < linjer.length; j++) linjer[j].hidden = !d[j + 1];
      } }
    }
  });
  var mottaker = $.VaktMeny.alloc.init;
  for (var i = 0; i < 4; i++) { var l = $.NSMenuItem.alloc.initWithTitleActionKeyEquivalent('', null, ''); l.enabled = false; meny.addItem(l); linjer.push(l); }
  meny.addItem($.NSMenuItem.separatorItem);
  valg('Åpne Linjevakt', 'aapne:');
  valg('Kjør hastighetstest nå', 'fart:');
  valg('Verktøy og tester', 'verktoy:');
  valg('Sett målingene på pause / fortsett', 'pause:');
  valg('Ikke forstyrr i 1 time / slå på igjen', 'stille:');
  meny.addItem($.NSMenuItem.separatorItem);
  valg('Avslutt (stopper målingen)', 'avslutt:');
  punkt.menu = meny;
  mottaker.performSelectorWithObjectAfterDelay('tikk:', null, 0);
  $.NSTimer.scheduledTimerWithTimeIntervalTargetSelectorUserInfoRepeats(5, mottaker, 'tikk:', null, true);
  si('klar');
  app.run;
}
`

// menyTilstand er innholdet skriptet leser: først fargen (med «+lyn» når antennen varmer), så linjene.
func (a *App) menyTilstand() string {
	farge, linjer := "graa", []string{"Linjevakt"}
	if !a.godtatt() {
		linjer = append(linjer, "Venter på at du fullfører oppsettet")
	} else {
		n := a.maal.naa()
		beste := n.A
		if beste <= 0 || (n.B > 0 && n.B < beste) {
			beste = n.B
		}
		stans := a.stansTekst()
		switch {
		case stans != "":
			linjer = append(linjer, stans)
		case n.Tid == 0 || time.Now().Unix()-n.Tid > 150:
			linjer = append(linjer, "Starter målingen …")
		case n.Brudd:
			farge = "rod"
			linjer = append(linjer, "Brudd siden kl. "+time.Unix(n.BruddFra, 0).Format("15:04:05"))
		case beste > 0:
			farge = "gronn"
			if varslene.aktivNaa() != "" { // én treg eller tapt ping er vanlig. Gult er når det varer
				farge = "gul"
			}
			linjer = append(linjer, fmt.Sprintf("Ping nå: %.0f ms", beste))
		default:
			farge = "gronn"
			if varslene.aktivNaa() != "" {
				farge = "gul"
			}
			linjer = append(linjer, "Ingen svar på siste ping")
		}
		if t := varslene.aktivNaa(); t != "" {
			linjer = append(linjer, t)
		}
		if a.lokal.varmer() {
			farge += "+lyn"
			linjer = append(linjer, "Varmen på antennen er på")
		}
	}
	return farge + "\n" + strings.Join(linjer, "\n")
}

// macMeny viser ikonet til programmet avsluttes. Feiler det, måler programmet videre uten ikon.
func macMeny(ctx context.Context, a *App, adr string) {
	fil := filepath.Join(a.dir, "meny.txt")
	// Fila skrives bare når noe er nytt, og ellers hvert halve minutt som livstegn til skriptet (0.9.1). Før ble den
	// skrevet hvert andre sekund, og da fikk disken aldri hvile.
	var forrige string
	var skrevet time.Time
	skriv := func() {
		if t := a.menyTilstand(); menyMerke(t) != forrige || time.Since(skrevet) >= 30*time.Second {
			if os.WriteFile(fil, []byte(t), 0o600) == nil {
				forrige, skrevet = menyMerke(t), time.Now().Round(0) // vanlig klokke: den andre står stille når maskinen sover
			}
		}
	}
	defer os.Remove(fil)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(menyHver):
				skriv()
			}
		}
	}()
	// Skriptet avslutter seg selv når livstegnet i fila er for gammelt, og det blir det når maskinen har sovet. Da vises
	// ikonet på nytt (0.9.7). Dør det med en gang flere ganger på rad, ventes det ti minutter.
	for feil := 0; ctx.Err() == nil; {
		start := time.Now().Round(0)
		os.WriteFile(fil, []byte(a.menyTilstand()), 0o600) // et ferskt livstegn, ellers avslutter skriptet straks igjen
		if !macIkon(ctx, a, adr, fil) {
			return
		}
		if time.Since(start) < time.Minute {
			feil++
		} else {
			feil = 0
		}
		vent := 3 * time.Second
		if feil >= 3 {
			feil, vent = 0, 10*time.Minute
		}
		select {
		case <-ctx.Done():
		case <-time.After(vent):
		}
	}
	<-ctx.Done()
}

// macIkon kjører skriptet til det avslutter. Det er usant når skriptet ikke lot seg starte.
func macIkon(ctx context.Context, a *App, adr, fil string) bool {
	c := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", menySkript, fil)
	ut, err := c.StdoutPipe()
	if err == nil {
		err = c.Start()
	}
	if err != nil {
		log.Println("Ikonet i menylinja:", err)
		return false
	}
	sc := bufio.NewScanner(ut)
	for sc.Scan() {
		switch sc.Text() {
		case "aapne":
			aapneNettleser(adr)
		case "fart":
			select {
			case a.fartNa <- struct{}{}:
			default:
			}
			aapneNettleser(adr)
		case "verktoy":
			aapneNettleser(adr + "#verktoyflis")
		case "pause":
			maalPause.Store(!maalPause.Load())
		case "stille":
			if varslene.stilleNaa() != 0 {
				varslene.stille(0)
			} else {
				varslene.stille(60)
			}
		case "avslutt":
			a.avslutt()
		}
	}
	if err := c.Wait(); err != nil && ctx.Err() == nil {
		log.Println("Ikonet i menylinja stoppet:", err)
	}
	return true
}
