//go:build windows

package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// sporLedd spør ett ledd på veien mot internett om adressen, slik «tracert» gjør: en ping som bare får leve
// nr ledd, og leddet der den stopper, svarer. Bare Windows sin egen funksjon. ferdig = ikke flere ledd hjemme.
func sporLedd(nr int) (ip net.IP, ferdig bool) {
	if iphlpapi.Load() != nil {
		return nil, true
	}
	h, _, _ := pIcmpCreateFile.Call()
	if h == 0 || h == ^uintptr(0) {
		return nil, true
	}
	defer pIcmpCloseHandle.Call(h)
	maal := binary.LittleEndian.Uint32(pingMaal[0].To4())
	data := [16]byte{'s', 't', 'a', 'r', 'l', 'i', 'n', 'k', '-', 'v', 'a', 'k', 't'}
	valg := struct {
		Ttl, Tos, Flagg, Str uint8
		Data                 uintptr
	}{Ttl: uint8(nr)}
	var svar [256]byte
	n, _, _ := pIcmpSendEcho.Call(h, uintptr(maal), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)),
		uintptr(unsafe.Pointer(&valg)), uintptr(unsafe.Pointer(&svar[0])), uintptr(len(svar)), 800)
	if n == 0 {
		return nil, false // leddet svarer ikke på slike spørsmål: prøv neste
	}
	status := binary.LittleEndian.Uint32(svar[4:8])
	if status == 0 { // kom helt fram: resten er ute på internett
		return nil, true
	}
	if status != 11013 { // 11013 = pingen stoppet på dette leddet
		return nil, false
	}
	ip = net.IPv4(svar[0], svar[1], svar[2], svar[3]).To4()
	if !ip.IsPrivate() {
		return nil, true // forbi hjemmenettet
	}
	return ip, false
}

var (
	wWlan          = sysDLL("wlanapi.dll")
	wOpenHandle    = wWlan.NewProc("WlanOpenHandle")
	wCloseHandle   = wWlan.NewProc("WlanCloseHandle")
	wEnumInterface = wWlan.NewProc("WlanEnumInterfaces")
	wQueryInterf   = wWlan.NewProc("WlanQueryInterface")
	wFreeMemory    = wWlan.NewProc("WlanFreeMemory")
)

type wGrensesnitt struct {
	Guid     [16]byte
	Navn     [256]uint16
	Tilstand uint32
}

type wListe struct {
	Antall, Indeks uint32
	Forste         wGrensesnitt
}

// WLAN_CONNECTION_ATTRIBUTES fram til og med koblingshastigheten.
type wKobling struct {
	Tilstand, Modus uint32
	Profil          [256]uint16
	SsidLengde      uint32
	Ssid            [32]byte
	BssType         uint32
	Bssid           [6]byte
	PhyType         uint32
	PhyIndeks       uint32
	Signal          uint32
	RxFart, TxFart  uint32
}

func lesWifiNaa() *Wifi { return lesWifi() }
func glemWifi()         {}

// lesWifi spør Windows om den trådløse forbindelsen: signalstyrke, kanal og hastighet. Gir nil når maskinen
// står på kabel eller ikke har trådløst nett. Navnet på nettet leses ikke ut.
func lesWifi() *Wifi {
	if wWlan.Load() != nil {
		return nil
	}
	var versjon uint32
	var h uintptr
	if r, _, _ := wOpenHandle.Call(2, 0, uintptr(unsafe.Pointer(&versjon)), uintptr(unsafe.Pointer(&h))); r != 0 {
		return nil
	}
	defer wCloseHandle.Call(h, 0)
	var liste *wListe
	if r, _, _ := wEnumInterface.Call(h, 0, uintptr(unsafe.Pointer(&liste))); r != 0 || liste == nil {
		return nil
	}
	defer wFreeMemory.Call(uintptr(unsafe.Pointer(liste)))
	var guid [16]byte
	tilkoblet := false
	for _, g := range unsafe.Slice(&liste.Forste, min(int(liste.Antall), 16)) { // maskinen kan ha flere trådløse kort
		if g.Tilstand == 1 { // 1 = tilkoblet
			guid, tilkoblet = g.Guid, true
			break
		}
	}
	if !tilkoblet {
		return nil
	}
	var str uint32
	var k *wKobling
	if r, _, _ := wQueryInterf.Call(h, uintptr(unsafe.Pointer(&guid)), 7, 0, uintptr(unsafe.Pointer(&str)), uintptr(unsafe.Pointer(&k)), 0); r == 5 {
		// Nyere Windows gir bare ut dette når posisjon er slått på. Den nye spørringen (19) har de samme tallene
		// uten navnet på nettet og adressen til ruteren, og er derfor åpen.
		var d *byte
		if r, _, _ := wQueryInterf.Call(h, uintptr(unsafe.Pointer(&guid)), 19, 0, uintptr(unsafe.Pointer(&str)), uintptr(unsafe.Pointer(&d)), 0); r == 0 && d != nil {
			w := wifiSanntid(unsafe.Slice(d, min(int(str), 4096)))
			wFreeMemory.Call(uintptr(unsafe.Pointer(d)))
			if w != nil {
				var kanal *uint32
				if r, _, _ := wQueryInterf.Call(h, uintptr(unsafe.Pointer(&guid)), 8, 0, uintptr(unsafe.Pointer(&str)), uintptr(unsafe.Pointer(&kanal)), 0); r == 0 && kanal != nil {
					if str >= 4 && *kanal > 0 && *kanal < 234 {
						w.Kanal = int(*kanal)
					}
					wFreeMemory.Call(uintptr(unsafe.Pointer(kanal)))
				}
				return w
			}
		}
		return &Wifi{Ukjent: true, Nektet: true}
	} else if r != 0 || k == nil {
		return nil
	}
	defer wFreeMemory.Call(uintptr(unsafe.Pointer(k)))
	if uintptr(str) < unsafe.Sizeof(*k) || k.Signal > 100 {
		return nil
	}
	w := &Wifi{Signal: int(k.Signal), Fart: int(k.RxFart / 1000), FartUt: int(k.TxFart / 1000), Gen: wifiGen[k.PhyType], Punkt: fmt.Sprintf("%02x:%02x", k.Bssid[4], k.Bssid[5])}
	var kanal *uint32
	if r, _, _ := wQueryInterf.Call(h, uintptr(unsafe.Pointer(&guid)), 8, 0, uintptr(unsafe.Pointer(&str)), uintptr(unsafe.Pointer(&kanal)), 0); r == 0 && kanal != nil {
		if str >= 4 && *kanal > 0 && *kanal < 234 {
			w.Kanal = int(*kanal)
			if w.Baand = wifiKanalBaand(w.Kanal, k.PhyType >= 10); w.Baand == "" {
				w.Baand = spurtBaand(fmt.Sprint(w.Kanal, w.Punkt))
			}
		}
		wFreeMemory.Call(uintptr(unsafe.Pointer(kanal)))
	}
	return w
}

var spurt struct {
	sync.Mutex
	nokkel, svar string
}

// spurtBaand spør Windows om båndet når kanalen alene er tvetydig. Spør bare på nytt når kanalen eller punktet er nytt.
func spurtBaand(nokkel string) string {
	spurt.Lock()
	defer spurt.Unlock()
	if spurt.nokkel != nokkel {
		spurt.nokkel, spurt.svar = nokkel, baandFraTekst(stille("netsh", "wlan", "show", "interfaces"))
	}
	return spurt.svar
}

// arpTekst og wifiNett kjører to faste Windows-kommandoer uten vindu. Begge bare leser.
func arpTekst() string { return stille("arp", "-a") }

func wifiNett() string { return stille("netsh", "wlan", "show", "networks", "mode=bssid") }

func stille(navn string, arg ...string) string {
	ctx, avbryt := context.WithTimeout(context.Background(), 8*time.Second)
	defer avbryt()
	c := exec.CommandContext(ctx, sysFil(navn+".exe"), arg...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, _ := c.Output()
	return string(b)
}

// ruterHopp måler tiden til ruteren med en ping mot internett som bare får leve ett ledd (se rutersvar.go).
func ruterHopp(ruter net.IP, tid time.Duration) (time.Duration, error) {
	if iphlpapi.Load() != nil {
		return 0, errors.New("mangler")
	}
	h, _, _ := pIcmpCreateFile.Call()
	if h == 0 || h == ^uintptr(0) {
		return 0, errors.New("IcmpCreateFile feilet")
	}
	defer pIcmpCloseHandle.Call(h)
	maal := binary.LittleEndian.Uint32(pingMaal[0].To4())
	data := [16]byte{'s', 't', 'a', 'r', 'l', 'i', 'n', 'k', '-', 'v', 'a', 'k', 't'}
	valg := struct {
		Ttl, Tos, Flagg, Str uint8
		Data                 uintptr
	}{Ttl: 1}
	var svar [256]byte
	t0 := time.Now()
	n, _, _ := pIcmpSendEcho.Call(h, uintptr(maal), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)),
		uintptr(unsafe.Pointer(&valg)), uintptr(unsafe.Pointer(&svar[0])), uintptr(len(svar)), uintptr(tid.Milliseconds()))
	d := time.Since(t0)
	if n == 0 || binary.LittleEndian.Uint32(svar[4:8]) != 11013 || !sammeNett(net.IPv4(svar[0], svar[1], svar[2], svar[3]), ruter) {
		return 0, errors.New("tapt")
	}
	return d, nil
}
