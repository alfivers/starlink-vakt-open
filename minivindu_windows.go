//go:build windows

package main

import (
	"fmt"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Vinduet til minivinduet på Windows: Edge sitt appvindu med tittelen «Starlink-vakt mini», lagt øverst nede til
// høyre. Alt her kjøres på tråden til ikonet ved klokka, hvert halve sekund (se seMinimert).

var (
	kGetWindowRect  = kUser32.NewProc("GetWindowRect")
	kSetWindowPos   = kUser32.NewProc("SetWindowPos")
	kSysParam       = kUser32.NewProc("SystemParametersInfoW")
	kMonitorFraRute = kUser32.NewProc("MonitorFromRect")
	kDpiVindu       = kUser32.NewProc("GetDpiForWindow") // fra Windows 10 1607
	kIsZoomed       = kUser32.NewProc("IsZoomed")
	kHentStil       = kUser32.NewProc("GetWindowLongPtrW")
	kSettStil       = kUser32.NewProc("SetWindowLongPtrW")
	kVisVindu       = kUser32.NewProc("ShowWindow")
)

const (
	wmSysKommando  = 0x0112
	scMinimer      = 0xF020
	scGjenopprett  = 0xF120
	swpIkkeAktiv   = 0x0010
	spiArbeid      = 0x0030
	gwlUtvidet     = ^uintptr(19) // GWL_EXSTYLE (-20)
	wsVerktoy      = 0x00000080   // WS_EX_TOOLWINDOW: ikke egen knapp på oppgavelinja
	wsAppVindu     = 0x00040000   // WS_EX_APPWINDOW
	swSkjul        = 0
	swVisUtenFokus = 4
)

type kRute struct{ V, T, H, B int32 } // venstre, topp, høyre, bunn

var (
	miniOnsket atomic.Bool  // «Minivindu» er trykket i oversikten
	skjulEtter atomic.Bool  // «Legg ved klokka»: lukk oversikten når minivinduet er oppe
	visAapnet  atomic.Int64 // når visVindu sist åpnet et nytt vindu (unix)
)

type miniVindu struct {
	vakt     miniVakt
	plassert uintptr   // vinduet som er lagt på plass
	hvil     time.Time // til vinduet har rukket å åpne seg etter et trykk på knappen
	startet  time.Time // når Edge sist ble bedt om å åpne det
}

// venter er sant mens minivinduet er på vei opp. Lukkes det siste Edge-vinduet da, avslutter Edge og tar det med seg.
func (m *miniVindu) venter() bool {
	return time.Since(m.startet) < 10*time.Second && len(miniVinduer()) == 0
}

func miniVinduer() []uintptr {
	return append(edgeVinduer("Linjevakt mini"), edgeVinduer("Starlink-vakt mini")...)
}

// aapneMini ber om minivinduet. Gir false når det ikke er noe her som kan åpne det.
func aapneMini() bool {
	if !ikonOppe.Load() || edgeFil() == "" {
		return false
	}
	miniOnsket.Store(true)
	return true
}

// skjulMedMini legger programmet ved klokka: først minivinduet opp, så lukkes oversikten (se seMinimert).
func skjulMedMini() bool {
	if len(oversiktsVinduer()) == 0 || !aapneMini() {
		return false
	}
	skjulEtter.Store(true)
	return true
}

// visVindu henter fram oversikten igjen, eller åpner en ny når den er lukket.
func visVindu() bool {
	if !ikonOppe.Load() {
		return false
	}
	skjulEtter.Store(false)
	v := oversiktsVinduer()
	if len(v) == 0 {
		if na := time.Now().Unix(); na-visAapnet.Swap(na) > 5 { // et dobbelttrykk skal ikke gi to vinduer
			aapneNettleser(kurven.adr)
		}
		return true
	}
	kPostMessage.Call(v[0], wmSysKommando, scGjenopprett, 0)
	return true
}

func (k *kurv) seMini() {
	k.a.mu.Lock()
	paa, rute := !k.a.cfg.MiniAv, k.a.cfg.MiniRute
	k.a.mu.Unlock()
	hoved, mini := oversiktsVinduer(), miniVinduer()
	minimert := 0
	for _, h := range hoved {
		if r, _, _ := kIsIconic.Call(h); r != 0 {
			minimert++
		}
	}
	if miniOnsket.Swap(false) {
		if len(mini) == 0 {
			startMini(k.adr)
			k.mini.startet = time.Now()
		}
		for _, h := range hoved {
			kPostMessage.Call(h, wmSysKommando, scMinimer, 0)
		}
		k.mini.vakt.synlig = false
		k.mini.hvil = time.Now().Add(2 * time.Second)
	} else if time.Now().After(k.mini.hvil) {
		aapne, lukk := k.mini.vakt.steg(len(hoved), minimert, len(mini) > 0, paa)
		if aapne {
			startMini(k.adr)
			k.mini.startet = time.Now()
		}
		if lukk {
			for _, h := range mini {
				kPostMessage.Call(h, wmClose, 0, 0)
			}
		}
	}
	if len(mini) == 0 {
		if k.mini.plassert != 0 { // lukket: husk hvor det lå til neste gang
			k.mini.plassert = 0
			k.a.lagre()
		}
		return
	}
	h := mini[0]
	if r, _, _ := kIsZoomed.Call(h); r != 0 {
		// Firkanten «Maksimer» i tittellinja betyr «vis hele programmet». Minivinduet settes først tilbake til
		// vanlig størrelse, ellers husker Edge at det var stort. Er det nettopp åpnet, er det bare Edge som husket feil.
		kPostMessage.Call(h, wmSysKommando, scGjenopprett, 0)
		if h == k.mini.plassert { // det lukkes av seg selv når oversikten er framme, ikke før
			visVindu()
		}
		return
	}
	if h != k.mini.plassert {
		k.mini.plassert = h
		utenKnapp(h)
		plasserMini(h, rute)
		return
	}
	if r, _, _ := kIsIconic.Call(h); r != 0 {
		return
	}
	var r kRute
	if ok, _, _ := kGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r))); ok != 0 {
		if ny := [4]int32{r.V, r.T, r.H, r.B}; ny != rute {
			k.a.mu.Lock()
			k.a.cfg.MiniRute = ny
			k.a.mu.Unlock()
		}
	}
}

// utenKnapp tar minivinduet bort fra oppgavelinja. Oversikten har knappen sin der, og ikonet ligger ved klokka:
// en knapp til for det lille vinduet er bare i veien. Oppgavelinja leser stilen når vinduet vises, derfor skjul og vis.
func utenKnapp(h uintptr) {
	stil, _, _ := kHentStil.Call(h, gwlUtvidet)
	if stil == 0 || stil&wsVerktoy != 0 && stil&wsAppVindu == 0 { // 0: fikk ikke lest stilen, la vinduet være
		return
	}
	kVisVindu.Call(h, swSkjul)
	kSettStil.Call(h, gwlUtvidet, stil&^wsAppVindu|wsVerktoy)
	kVisVindu.Call(h, swVisUtenFokus)
}

func startMini(adr string) {
	edgeApp(adr+"mini.html", fmt.Sprintf("--window-size=%d,%d", miniB, miniH))
}

// plasserMini legger vinduet der det lå sist, eller nede til høyre, og øverst på skjermen.
func plasserMini(h uintptr, rute [4]int32) {
	r := kRute{rute[0], rute[1], rute[2], rute[3]}
	paaSkjerm := uintptr(0)
	if r.H-r.V >= 150 && r.B-r.T >= 80 { // en skjerm kan være koblet fra siden sist
		paaSkjerm, _, _ = kMonitorFraRute.Call(uintptr(unsafe.Pointer(&r)), 0)
	}
	if paaSkjerm == 0 {
		dpi := uintptr(96)
		if kDpiVindu.Find() == nil {
			if d, _, _ := kDpiVindu.Call(h); d >= 96 {
				dpi = d
			}
		}
		var a kRute
		if ok, _, _ := kSysParam.Call(spiArbeid, 0, uintptr(unsafe.Pointer(&a)), 0); ok == 0 {
			return
		}
		b, hoyde, luft := int32(miniB*dpi/96), int32(miniH*dpi/96), int32(12*dpi/96)
		r = kRute{a.H - b - luft, a.B - hoyde - luft, a.H - luft, a.B - luft}
	}
	overst := ^uintptr(0) // HWND_TOPMOST
	kSetWindowPos.Call(h, overst, uintptr(r.V), uintptr(r.T), uintptr(r.H-r.V), uintptr(r.B-r.T), swpIkkeAktiv)
}

// edgeVinduer finner Edge sine appvinduer med nøyaktig denne tittelen. En vanlig nettleserfane har nettlesernavnet
// bak tittelen, og blir ikke rørt.
func edgeVinduer(navn string) (ut []uintptr) {
	klasse, _ := syscall.UTF16PtrFromString("Chrome_WidgetWin_1")
	tittel, _ := syscall.UTF16PtrFromString(navn)
	var h uintptr
	for range 20 {
		h, _, _ = kFindWindowEx.Call(0, h, uintptr(unsafe.Pointer(klasse)), uintptr(unsafe.Pointer(tittel)))
		if h == 0 {
			return ut
		}
		ut = append(ut, h)
	}
	return ut
}
