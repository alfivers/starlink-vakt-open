//go:build windows

package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// Ikonet ved klokka (systemkurven). Bare Windows sine egne funksjoner i user32, shell32 og gdi32, ingen
// fremmede biblioteker. Alt som har med ikonet å gjøre, skjer på én tråd: et skjult vindu tar imot klikk,
// og en klokke hvert 2. sekund oppdaterer farge, hurtigvisning og varsler.
//
// Feiler noe her, logges det og programmet måler videre som før. Oversikten kan alltid åpnes ved å starte
// programmet en gang til.

var (
	kUser32  = sysDLL("user32.dll")
	kShell32 = sysDLL("shell32.dll")
	kGdi32   = sysDLL("gdi32.dll")
	kKernel  = sysKernel

	kRegisterClassEx    = kUser32.NewProc("RegisterClassExW")
	kCreateWindowEx     = kUser32.NewProc("CreateWindowExW")
	kDefWindowProc      = kUser32.NewProc("DefWindowProcW")
	kDestroyWindow      = kUser32.NewProc("DestroyWindow")
	kGetMessage         = kUser32.NewProc("GetMessageW")
	kTranslateMessage   = kUser32.NewProc("TranslateMessage")
	kDispatchMessage    = kUser32.NewProc("DispatchMessageW")
	kPostMessage        = kUser32.NewProc("PostMessageW")
	kPostQuitMessage    = kUser32.NewProc("PostQuitMessage")
	kRegisterWindowMsg  = kUser32.NewProc("RegisterWindowMessageW")
	kSetTimer           = kUser32.NewProc("SetTimer")
	kKillTimer          = kUser32.NewProc("KillTimer")
	kCreatePopupMenu    = kUser32.NewProc("CreatePopupMenu")
	kAppendMenu         = kUser32.NewProc("AppendMenuW")
	kTrackPopupMenu     = kUser32.NewProc("TrackPopupMenu")
	kDestroyMenu        = kUser32.NewProc("DestroyMenu")
	kGetCursorPos       = kUser32.NewProc("GetCursorPos")
	kSetForegroundWnd   = kUser32.NewProc("SetForegroundWindow")
	kCreateIconIndirect = kUser32.NewProc("CreateIconIndirect")
	kDestroyIcon        = kUser32.NewProc("DestroyIcon")
	kFindWindow         = kUser32.NewProc("FindWindowW")
	kFindWindowEx       = kUser32.NewProc("FindWindowExW")
	kIsIconic           = kUser32.NewProc("IsIconic")
	kMessageBox         = kUser32.NewProc("MessageBoxW")
	kShellNotifyIcon    = kShell32.NewProc("Shell_NotifyIconW")
	kCreateBitmap       = kGdi32.NewProc("CreateBitmap")
	kDeleteObject       = kGdi32.NewProc("DeleteObject")
	kGetModuleHandle    = kKernel.NewProc("GetModuleHandleW")
)

const (
	kurvKlasse = "StarlinkVaktKurv" // navnet på det skjulte vinduet. Avinstalleringen finner programmet med det

	wmDestroy   = 0x0002
	wmSluttOkt  = 0x0016
	wmClose     = 0x0010
	wmTimer     = 0x0113
	wmKurv      = 0x8001 // klikk på ikonet
	wmAvslutt   = 0x8002 // be programmet avslutte (fra avinstalleringen)
	wmLKnappOpp = 0x0202
	wmRKnappOpp = 0x0205
	wmMeny      = 0x007B
	ninBallong  = 0x0405 // brukeren trykket på varselet

	nimLeggTil = 0
	nimEndre   = 1
	nimSlett   = 2
	nifMelding = 0x01
	nifIkon    = 0x02
	nifTips    = 0x04
	nifInfo    = 0x10
	niifInfo   = 0x01
	niifAdvar  = 0x02
	niifStille = 0x10 // uten lyd

	mfTekst    = 0x0000
	mfHake     = 0x0008
	mfSkille   = 0x0800
	mfGraa     = 0x0001
	tpmHoyre   = 0x0002
	tpmIkkeVar = 0x0080
	tpmSvar    = 0x0100
)

const (
	menyAapne = 1 + iota
	menyFart
	menyPause
	menyVarsel
	menyAutostart
	menyAvslutt
	menyStille1
	menyStilleDag
	menyVerktoy
	menyKlokke
)

type kPunkt struct{ X, Y int32 }

type kMelding struct {
	Vindu   uintptr
	Melding uint32
	WParam  uintptr
	LParam  uintptr
	Tid     uint32
	Punkt   kPunkt
	Privat  uint32
}

type kVindusklasse struct {
	Storrelse, Stil    uint32
	Prosedyre          uintptr
	KlasseEkstra       int32
	VinduEkstra        int32
	Instans            uintptr
	Ikon, Peker, Bakgr uintptr
	Menynavn           *uint16
	Klassenavn         *uint16
	LiteIkon           uintptr
}

type kGUID struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

// NOTIFYICONDATAW slik Windows venter den (976 byte på 64-bit).
type kIkonData struct {
	Storrelse    uint32
	Vindu        uintptr
	ID           uint32
	Flagg        uint32
	Melding      uint32
	Ikon         uintptr
	Tips         [128]uint16
	Tilstand     uint32
	TilstandMask uint32
	Info         [256]uint16
	Versjon      uint32
	InfoTittel   [64]uint16
	InfoFlagg    uint32
	Guid         kGUID
	BallongIkon  uintptr
}

type kIkonInfo struct {
	ErIkon int32
	X, Y   uint32
	Maske  uintptr
	Farge  uintptr
}

type kurv struct {
	a          *App
	adr        string
	vindu      uintptr
	ikoner     [8]uintptr // grå, grønn, gul, rød, og de samme med lyn (varmen på antennen er på)
	farge      int
	haddeVindu bool // oversikten har vært åpen
	uten       int  // runder på rad uten vindu
	tips       string
	lagtTil    bool
	nyKurv     uint32 // meldingen Windows sender når oppgavelinja starter på nytt
	varBrudd   bool
	bruddFra   int64
	forste     bool
	oppetid    string
	oppetidT   time.Time
	sistAapnet time.Time

	sisteKort  string // kortet i oversikten som siste varsel gjelder
	sisteNy    int    // og versjonen det gjelder, når det er et varsel om ny versjon
	feilLogget bool
	mini       miniVindu
}

var kurvFerdig = make(chan struct{}) // lukkes når ikonet er fjernet

var (
	kurven       *kurv
	kurvProsedyr = syscall.NewCallback(kurvMelding)
)

func u16(dst []uint16, s string) {
	u := utf16.Encode([]rune(s))
	if len(u) > len(dst)-1 {
		u = u[:len(dst)-1]
	}
	n := copy(dst, u)
	dst[n] = 0
}

// iLyn sier om punktet ligger inne i lynet som tegnes når antennen varmer.
func iLyn(x, y float64) bool {
	hjorner := [][2]float64{{18, 3}, {8, 18}, {14.5, 18}, {11, 29}, {24, 13}, {17, 13}, {22, 3}}
	inne := false
	for i, j := 0, len(hjorner)-1; i < len(hjorner); j, i = i, i+1 {
		a, b := hjorner[i], hjorner[j]
		if (a[1] > y) != (b[1] > y) && x < (b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0] {
			inne = !inne
		}
	}
	return inne
}

// iSatellitt sier om punktet ligger inne i den lille satellitten midt i ikonet: en kropp med to solcellepanel
// på skrå, og en antenne som peker ned mot bakken.
func iSatellitt(x, y float64) bool {
	dx, dy := x-15.5, y-15.5
	u, v := (dx-dy)*0.7071, (dx+dy)*0.7071 // u langs panelene (nede til venstre mot oppe til høyre), v på tvers
	au, av := math.Abs(u), math.Abs(v)
	switch {
	case au <= 3.4 && av <= 3.4: // kroppen
		return true
	case au > 5 && au <= 11.2 && av <= 2.9: // panelene
		return true
	case au <= 5 && av <= 0.9: // festet mellom kropp og panel
		return true
	case v > 3.4 && v <= 6.2 && au <= 0.9: // antennestaget
		return true
	}
	return (u*u + (v-7.4)*(v-7.4)) <= 1.9*1.9 // antennen
}

// ikonPunkt gir fargen (rød, grønn, blå) og dekningen i ett punkt av ikonet: satellitt eller lyn i hvitt,
// statusfargen rundt, og en mørk kant ytterst så ikonet synes på både lys og mørk oppgavelinje.
func ikonPunkt(x, y float64, r, g, b byte, lyn bool) (byte, byte, byte, bool) {
	dx, dy := x-15.5, y-15.5
	d := dx*dx + dy*dy
	switch {
	case d > 15.5*15.5:
		return 0, 0, 0, false
	case d > 13.4*13.4:
		return 14, 18, 24, true
	case lyn && iLyn(x, y): // hvitt lyn: varmen på antennen er på
		return 255, 255, 255, true
	case !lyn && iSatellitt(x, y):
		return 255, 255, 255, true
	}
	return r, g, b, true
}

// lagIkon tegner ikonet ved klokka (32 x 32 punkter): en sirkel i statusfargen med en satellitt inni, eller et lyn
// når antennen varmer. Hvert punkt regnes ut fra 16 delpunkter, så kantene blir myke også i liten størrelse.
func lagIkon(r, g, b byte, lyn bool) uintptr {
	const n = 32
	px := make([]byte, n*n*4)
	maske := make([]byte, n*n/8)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var sr, sg, sb, dekket int
			for k := 0; k < 16; k++ {
				pr, pg, pb, inne := ikonPunkt(float64(x)-0.375+0.25*float64(k%4), float64(y)-0.375+0.25*float64(k/4), r, g, b, lyn)
				if inne {
					sr, sg, sb, dekket = sr+int(pr), sg+int(pg), sb+int(pb), dekket+1
				}
			}
			i := (y*n + x) * 4
			if dekket == 0 { // utenfor sirkelen: gjennomsiktig også der alfakanalen ikke brukes
				maske[y*4+x/8] |= 0x80 >> (x % 8)
				continue
			}
			px[i], px[i+1], px[i+2], px[i+3] = byte(sb/dekket), byte(sg/dekket), byte(sr/dekket), byte(255*dekket/16)
		}
	}
	hFarge, _, _ := kCreateBitmap.Call(n, n, 1, 32, uintptr(unsafe.Pointer(&px[0])))
	hMaske, _, _ := kCreateBitmap.Call(n, n, 1, 1, uintptr(unsafe.Pointer(&maske[0])))
	if hFarge == 0 || hMaske == 0 {
		return 0
	}
	ii := kIkonInfo{ErIkon: 1, Maske: hMaske, Farge: hFarge}
	h, _, _ := kCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	kDeleteObject.Call(hFarge)
	kDeleteObject.Call(hMaske)
	return h
}

// kjorKurv viser ikonet ved klokka til programmet avslutter. Kalles i sin egen gorutine.
func kjorKurv(ctx context.Context, a *App, adr string) {
	defer func() {
		if r := recover(); r != nil {
			log.Println("Ikonet ved klokka stoppet:", r)
		}
	}()
	for _, d := range []*syscall.LazyDLL{kUser32, kShell32, kGdi32, kKernel} {
		if err := d.Load(); err != nil {
			log.Println("Ikonet ved klokka: ", err)
			return
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	k := &kurv{a: a, adr: adr, forste: true}
	defer close(kurvFerdig)
	kurven = k
	for i, f := range [4][3]byte{{120, 130, 150}, {46, 204, 113}, {230, 160, 0}, {231, 76, 60}} {
		k.ikoner[i], k.ikoner[i+4] = lagIkon(f[0], f[1], f[2], false), lagIkon(f[0], f[1], f[2], true)
	}
	inst, _, _ := kGetModuleHandle.Call(0)
	klasse, _ := syscall.UTF16PtrFromString(kurvKlasse)
	navn, _ := syscall.UTF16PtrFromString("Linjevakt")
	vk := kVindusklasse{Prosedyre: kurvProsedyr, Instans: inst, Klassenavn: klasse}
	vk.Storrelse = uint32(unsafe.Sizeof(vk))
	if r, _, err := kRegisterClassEx.Call(uintptr(unsafe.Pointer(&vk))); r == 0 {
		log.Println("Ikonet ved klokka: klarte ikke å registrere vinduet:", err)
		return
	}
	k.vindu, _, _ = kCreateWindowEx.Call(0, uintptr(unsafe.Pointer(klasse)), uintptr(unsafe.Pointer(navn)), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if k.vindu == 0 {
		log.Println("Ikonet ved klokka: klarte ikke å lage vinduet")
		return
	}
	tb, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	r, _, _ := kRegisterWindowMsg.Call(uintptr(unsafe.Pointer(tb)))
	k.nyKurv = uint32(r)
	k.leggTil()
	kSetTimer.Call(k.vindu, 1, 2000, 0)
	kSetTimer.Call(k.vindu, 2, 500, 0)

	go func() { <-ctx.Done(); kPostMessage.Call(k.vindu, wmClose, 0, 0) }()
	var m kMelding
	for {
		r, _, _ := kGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		kTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		kDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	k.fjern()
	for _, h := range k.ikoner {
		if h != 0 {
			kDestroyIcon.Call(h)
		}
	}
}

func (k *kurv) data(flagg uint32) *kIkonData {
	d := &kIkonData{Vindu: k.vindu, ID: 1, Flagg: flagg, Melding: wmKurv, Ikon: k.ikoner[k.farge]}
	d.Storrelse = uint32(unsafe.Sizeof(*d))
	u16(d.Tips[:], k.tips)
	return d
}

func (k *kurv) leggTil() {
	if k.tips == "" {
		k.tips = "Linjevakt"
	}
	r, _, _ := kShellNotifyIcon.Call(nimLeggTil, uintptr(unsafe.Pointer(k.data(nifMelding|nifIkon|nifTips))))
	k.lagtTil = r != 0
	ikonOppe.Store(k.lagtTil)
	if !k.lagtTil && !k.feilLogget {
		k.feilLogget = true
		log.Println("Ikonet ved klokka: Windows tok ikke imot ikonet (prøver igjen når oppgavelinja er klar)")
	}
}

func (k *kurv) fjern() {
	if k.lagtTil {
		kShellNotifyIcon.Call(nimSlett, uintptr(unsafe.Pointer(k.data(0))))
		k.lagtTil = false
		ikonOppe.Store(false)
	}
}

func (k *kurv) varsle(tittel, tekst string, advarsel, lyd bool) {
	if !k.lagtTil {
		return
	}
	d := k.data(nifInfo)
	u16(d.InfoTittel[:], kortVarsel(tittel, len(d.InfoTittel)-3))
	u16(d.Info[:], kortVarsel(tekst, len(d.Info)-1)) // Windows viser høyst 255 tegn
	d.InfoFlagg = niifInfo
	if advarsel {
		d.InfoFlagg = niifAdvar
	}
	if !lyd {
		d.InfoFlagg |= niifStille
	}
	kShellNotifyIcon.Call(nimEndre, uintptr(unsafe.Pointer(d)))
}

// oppdater kjøres hvert 2. sekund på ikonets egen tråd: riktig farge, hurtigvisning og varsel ved brudd.
func (k *kurv) oppdater() {
	if !k.lagtTil {
		k.leggTil()
		if !k.lagtTil {
			return
		}
	}
	a := k.a
	// Varsler fra varselLokke (brudd, pakketap, ping, antennen) og om nye versjoner: ett om gangen. Klikk åpner riktig kort.
	if v, ok := varslene.neste(); ok {
		k.sisteKort, k.sisteNy = v.Kort, 0
		if v.Type == "oppdatering" {
			a.mu.Lock()
			k.sisteNy = a.status.NyNr
			a.mu.Unlock()
		}
		k.varsle(varselTegn(v)+" "+v.Tittel, v.skjermTekst(), v.Alvor, varselLyd(v))
	}

	farge, linjer := 0, []string{"Linjevakt"}
	if !a.godtatt() {
		linjer = append(linjer, "Venter på at du fullfører oppsettet")
	} else {
		n := a.maal.naa()
		gammel := n.Tid == 0 || time.Now().Unix()-n.Tid > 150
		beste := n.A
		if beste <= 0 || (n.B > 0 && n.B < beste) {
			beste = n.B
		}
		stans := a.stansTekst()
		switch {
		case stans != "":
			linjer = append(linjer, stans)
		case gammel:
			linjer = append(linjer, "Starter målingen …")
		case n.Brudd:
			farge = 3
			linjer = append(linjer, "Brudd siden kl. "+time.Unix(n.BruddFra, 0).Format("15:04:05"))
		case beste > 0:
			farge = 1 // én treg eller tapt ping er vanlig. Gult kommer under, når det varer
			linjer = append(linjer, fmt.Sprintf("Ping nå: %.0f ms", beste))
		default:
			farge = 1
			linjer = append(linjer, "Ingen svar på siste ping")
		}
		if time.Since(k.oppetidT) > 30*time.Second {
			k.oppetidT = time.Now()
			k.oppetid = a.kurvOppetid()
		}
		if k.oppetid != "" {
			linjer = append(linjer, k.oppetid)
		}
		// Det som er galt akkurat nå (pakketap, høy ping eller jitter) gir gult ikon og en egen linje.
		if t := varslene.aktivNaa(); t != "" && farge == 1 {
			farge = 2
			linjer = append(linjer, t)
		}
		if a.lokal.varmer() {
			farge += 4 // samme farge, med lyn
			linjer = append(linjer, "Varmen på antennen er på")
		}
		if til := varslene.stilleNaa(); til != 0 {
			linjer = append(linjer, "Varsler dempet til kl. "+time.Unix(til, 0).Format("15:04"))
		}
	}
	tips := strings.Join(linjer, "\n")
	if farge != k.farge || tips != k.tips {
		k.farge, k.tips = farge, tips
		kShellNotifyIcon.Call(nimEndre, uintptr(unsafe.Pointer(k.data(nifIkon|nifTips))))
	}
}

func (k *kurv) meny() {
	h, _, _ := kCreatePopupMenu.Call()
	if h == 0 {
		return
	}
	defer kDestroyMenu.Call(h)
	legg := func(id uintptr, tekst string, flagg uintptr) {
		p, _ := syscall.UTF16PtrFromString(tekst)
		kAppendMenu.Call(h, mfTekst|flagg, id, uintptr(unsafe.Pointer(p)))
	}
	k.a.mu.Lock()
	varsel, klokke := !k.a.cfg.VarselAv, k.a.cfg.MinimerKlokke
	k.a.mu.Unlock()
	hake := func(paa bool) uintptr {
		if paa {
			return mfHake
		}
		return 0
	}
	graa := uintptr(0)
	if !k.a.godtatt() {
		graa = mfGraa
	}
	legg(menyAapne, "Åpne Linjevakt", 0)
	legg(menyFart, "Kjør hastighetstest nå", graa)
	legg(menyVerktoy, "Verktøy og tester", graa)
	legg(menyPause, "Sett målingene på pause", hake(maalPause.Load()))
	kAppendMenu.Call(h, mfSkille, 0, 0)
	legg(menyVarsel, "Vis varsler", hake(varsel))
	stille := varslene.stilleNaa() != 0
	legg(menyStille1, "Ikke forstyrr i 1 time", hake(stille))
	legg(menyStilleDag, "Ikke forstyrr resten av dagen", 0)
	legg(menyKlokke, "Legg vinduet hit når det minimeres", hake(klokke))
	legg(menyAutostart, "Start automatisk med Windows", hake(harAutostart()))
	kAppendMenu.Call(h, mfSkille, 0, 0)
	legg(menyAvslutt, "Avslutt (stopper målingen)", 0)

	var p kPunkt
	kGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	kSetForegroundWnd.Call(k.vindu) // ellers lukker ikke menyen seg når man klikker utenfor
	valg, _, _ := kTrackPopupMenu.Call(h, tpmHoyre|tpmIkkeVar|tpmSvar, uintptr(p.X), uintptr(p.Y), 0, k.vindu, 0)
	kPostMessage.Call(k.vindu, 0, 0, 0)
	switch valg {
	case menyAapne:
		aapneNettleser(k.adr)
	case menyFart:
		select {
		case k.a.fartNa <- struct{}{}:
		default:
		}
		aapneNettleser(k.adr)
	case menyVerktoy:
		aapneNettleser(k.adr + "#verktoyflis")
	case menyPause:
		maalPause.Store(!maalPause.Load())
	case menyVarsel:
		k.a.mu.Lock()
		k.a.cfg.VarselAv = varsel
		k.a.mu.Unlock()
		k.a.lagre()
	case menyKlokke:
		k.a.mu.Lock()
		k.a.cfg.MinimerKlokke = !klokke
		k.a.mu.Unlock()
		k.a.lagre()
	case menyStille1:
		if varslene.stilleNaa() != 0 {
			varslene.stille(0)
		} else {
			varslene.stille(60)
		}
	case menyStilleDag:
		varslene.stille(-1)
	case menyAutostart:
		if err := settAutostart(!harAutostart()); err != nil {
			log.Println("Autostart:", err)
		}
	case menyAvslutt:
		k.fjern()
		k.a.avslutt()
	}
}

func kurvMelding(vindu, melding, wparam, lparam uintptr) (svar uintptr) {
	defer func() { // en feil her skal aldri stoppe målingen
		if r := recover(); r != nil {
			log.Println("Ikonet ved klokka:", r)
		}
	}()
	k := kurven
	if k != nil && vindu == k.vindu {
		switch uint32(melding) {
		case wmKurv:
			switch uint32(lparam) & 0xffff {
			case wmLKnappOpp, ninBallong:
				if time.Since(k.sistAapnet) > 1500*time.Millisecond { // et dobbeltklikk skal bare gi ett vindu
					k.sistAapnet = time.Now()
					adr := k.adr
					if uint32(lparam)&0xffff == ninBallong && k.sisteKort != "" { // trykk på et varsel: gå rett til kortet det gjelder
						adr += "#" + k.sisteKort
						if k.sisteNy > 0 { // «Trykk her for å oppdatere nå»
							k.a.oppdaterFraVarsel(k.sisteNy)
							k.sisteNy = 0
						}
					}
					aapneNettleser(adr)
				}
			case wmRKnappOpp, wmMeny:
				k.meny()
			}
			return 0
		case wmTimer:
			if wparam == 2 {
				k.seMinimert()
			} else {
				k.oppdater()
			}
			return 0
		case wmAvslutt:
			k.fjern()
			k.a.avslutt()
			return 0
		case wmSluttOkt: // Windows logger ut eller slår seg av: lagre før prosessen stoppes
			if wparam != 0 {
				k.fjern()
				k.a.maal.avbryt(true) // et brudd som pågår, er målt fram til nå og skal i bruddlista
				k.a.lagre()
				k.a.skrivAlt()
				k.a.merkSlutt()
				if lparam&1 != 0 { // ENDSESSION_CLOSEAPP: Microsoft Store skal oppdatere. Windows gir 30 sekunder, så avslutt med en gang
					k.a.avslutt()
				}
			}
			return 0
		case wmClose:
			kKillTimer.Call(vindu, 1)
			kKillTimer.Call(vindu, 2)
			k.fjern()
			kDestroyWindow.Call(vindu)
			return 0
		case wmDestroy:
			kPostQuitMessage.Call(0)
			return 0
		}
		if k.nyKurv != 0 && uint32(melding) == k.nyKurv { // oppgavelinja startet på nytt: legg ikonet tilbake
			k.lagtTil = false
			ikonOppe.Store(false)
			k.leggTil()
			return 0
		}
	}
	r, _, _ := kDefWindowProc.Call(vindu, melding, wparam, lparam)
	return r
}

// ---------- Vinduet ved klokka (0.8.3) ----------

const kanSkjules = true

// oversiktsVinduer finner programmets egne vinduer.
func oversiktsVinduer() []uintptr {
	return append(edgeVinduer("Linjevakt"), edgeVinduer("Starlink-vakt")...)
} // det gamle navnet til siden er lastet på nytt etter oppdateringen

var (
	ikonOppe atomic.Bool // ikonet ligger ved klokka nå (settes på ikonets tråd, leses av oversikten)
)

// skjulVindu lukker vinduet. Programmet går videre ved klokka, og et klikk på ikonet åpner vinduet igjen.
// Gir false når oversikten vises i en vanlig nettleserfane, som brukeren må lukke selv, og når ikonet ikke er
// oppe: da ville det ikke vært noe å åpne vinduet med.
func skjulVindu() bool {
	v := oversiktsVinduer()
	if len(v) == 0 || !ikonOppe.Load() {
		return false
	}
	time.AfterFunc(250*time.Millisecond, func() { // svaret skal rekke fram først
		for _, h := range v {
			kPostMessage.Call(h, wmClose, 0, 0)
		}
	})
	return true
}

// seMinimert flytter et minimert vindu fra oppgavelinja til ikonet, når brukeren har valgt det, og sier fra
// når det siste vinduet er borte.
func (k *kurv) seMinimert() {
	k.seMini()
	k.a.mu.Lock()
	paa := k.a.cfg.MinimerKlokke
	k.a.mu.Unlock()
	if skjul := skjulEtter.Load(); (paa || skjul) && k.lagtTil && !k.mini.venter() {
		skjulEtter.Store(false)
		for _, h := range oversiktsVinduer() {
			if r, _, _ := kIsIconic.Call(h); r != 0 || skjul {
				kPostMessage.Call(h, wmClose, 0, 0)
			}
		}
	}
	k.seLukket()
}

// seLukket sier fra når det siste vinduet er borte, også når det ble lukket med krysset (0.9.11). Ellers er det lett å tro at
// målingen stoppet. Det sies de tre første gangene, og høyst én gang i døgnet. Er minivinduet framme, ser man det der.
func (k *kurv) seLukket() {
	n := len(oversiktsVinduer())
	if n > 0 {
		k.haddeVindu, k.uten = true, 0
		return
	}
	if !k.haddeVindu {
		return
	}
	if k.uten++; k.uten < 4 { // to sekunder: siden kan være i ferd med å lastes på nytt
		return
	}
	k.haddeVindu, k.uten = false, 0
	if !k.lagtTil || len(miniVinduer()) > 0 {
		return
	}
	na := time.Now().Unix()
	k.a.mu.Lock()
	si := siFraLukket(k.a.cfg.VarselAv, k.a.cfg.SkjultAnt, k.a.cfg.SkjultSist, na)
	if si {
		k.a.cfg.SkjultAnt, k.a.cfg.SkjultSist = k.a.cfg.SkjultAnt+1, na
	}
	k.a.mu.Unlock()
	if si {
		k.varsle("Linjevakt kjører fortsatt", "Linja måles videre. Klikk på ikonet ved klokka for å åpne igjen. Høyreklikk og velg Avslutt hvis du vil stoppe målingen.", false, false)
		k.a.lagre()
	}
}

// finnesKjorende sier om en kopi av programmet har ikonet sitt oppe.
func finnesKjorende() bool {
	klasse, _ := syscall.UTF16PtrFromString(kurvKlasse)
	h, _, _ := kFindWindow.Call(uintptr(unsafe.Pointer(klasse)), 0)
	return h != 0
}

// ventPaaKurv gir ikonet et øyeblikk til å forsvinne før programmet avslutter.
func ventPaaKurv() {
	select {
	case <-kurvFerdig:
	case <-time.After(2 * time.Second):
	}
}

// bergKjorende ber en kopi av programmet som allerede kjører, om å avslutte. Brukes ved avinstallering.
func bergKjorende() bool {
	klasse, _ := syscall.UTF16PtrFromString(kurvKlasse)
	h, _, _ := kFindWindow.Call(uintptr(unsafe.Pointer(klasse)), 0)
	if h == 0 {
		return false
	}
	kPostMessage.Call(h, wmAvslutt, 0, 0)
	return true
}

// spor viser en vanlig Windows-dialog med Ja, Nei og Avbryt. Gir 6 for ja, 7 for nei og 2 for avbryt.
// visFeil viser en feilmelding i en dialog (programmet har ikke noe konsollvindu på Windows).
func visFeil(tekst string) {
	t, _ := syscall.UTF16PtrFromString("Linjevakt")
	x, _ := syscall.UTF16PtrFromString(tekst)
	kMessageBox.Call(0, uintptr(unsafe.Pointer(x)), uintptr(unsafe.Pointer(t)), 0x10|0x10000)
}

func spor(tittel, tekst string) int {
	t, _ := syscall.UTF16PtrFromString(tittel)
	x, _ := syscall.UTF16PtrFromString(tekst)
	r, _, _ := kMessageBox.Call(0, uintptr(unsafe.Pointer(x)), uintptr(unsafe.Pointer(t)), 0x23|0x10000)
	return int(r)
}
