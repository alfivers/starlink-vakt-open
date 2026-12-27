//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Installasjon på Windows, uten installasjonsprogram og uten administrator: programfila legger seg selv i
// brukerens egen programmappe, lager en snarvei i Start-menyen og melder seg i «Apper» så den kan avinstalleres
// derfra. Ingenting skrives utenfor brukerens egen profil.

var (
	iAdvapi         = sysDLL("advapi32.dll")
	iOle32          = sysDLL("ole32.dll")
	iRegCreateKeyEx = iAdvapi.NewProc("RegCreateKeyExW")
	iRegSetValueEx  = iAdvapi.NewProc("RegSetValueExW")
	iRegDeleteKey   = iAdvapi.NewProc("RegDeleteKeyW")
	iRegDeleteValue = iAdvapi.NewProc("RegDeleteValueW")
	iCoInitializeEx = iOle32.NewProc("CoInitializeEx")
	iCoCreate       = iOle32.NewProc("CoCreateInstance")
	iCoUninit       = iOle32.NewProc("CoUninitialize")
)

const (
	hkcu        = 0x80000001
	regSkriv    = 0x20006
	regSZ       = 1
	regDWORD    = 4
	avinstNokkl = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Starlink-vakt`
	runNokkel   = `Software\Microsoft\Windows\CurrentVersion\Run`
)

func installMappe() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Starlink-vakt")
}
func installertExe() string { return filepath.Join(installMappe(), "starlink-vakt.exe") }
func snarveiFil() string {
	return filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", "Linjevakt.lnk")
}

// gammelSnarvei er snarveien fra før programmet skiftet navn (0.9.11).
func gammelSnarvei() string { return filepath.Join(filepath.Dir(snarveiFil()), "Starlink-vakt.lnk") }

func erInstallert() bool {
	exe, err := os.Executable()
	return err == nil && os.Getenv("LOCALAPPDATA") != "" && strings.EqualFold(filepath.Clean(exe), filepath.Clean(installertExe()))
}

// nrTil spør en programfil om versjonsnummeret (selvtesten). Gir -1 hvis den ikke svarer riktig.
func nrTil(exe string) int {
	c, avbryt := context.WithTimeout(context.Background(), 15*time.Second)
	defer avbryt()
	cmd := exec.CommandContext(c, exe, "-selvtest")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	ut, err := cmd.Output()
	if err != nil {
		return -1
	}
	i := strings.LastIndex(string(ut), "nr=")
	if i < 0 {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(ut)[i+3:]))
	if err != nil {
		return -1
	}
	return n
}

func kopierFil(fra, til string) error {
	inn, err := os.Open(fra)
	if err != nil {
		return err
	}
	defer inn.Close()
	ut, err := os.OpenFile(til, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err = io.Copy(ut, inn); err == nil {
		err = ut.Sync()
	}
	if err2 := ut.Close(); err == nil {
		err = err2
	}
	if err != nil {
		os.Remove(til)
	}
	return err
}

// overlatTilInstallert kalles helt først når programmet startes fra for eksempel Nedlastinger: fila kopieres
// til programmappen, kopien der startes, og denne avslutter. Da ligger programmet, innstillingene og målingene
// på ett fast sted, og brukeren trenger ikke gjøre noe mer. Gir true når denne kopien skal avslutte.
//
// Ligger det en datamappe ved siden av fila (eldre oppsett, eller noen som vil ha programmet flyttbart),
// kjører programmet derfra som før.
func overlatTilInstallert(args []string) bool {
	if iButikk() { // i en pakke fra Microsoft Store er det Windows som installerer
		return false
	}
	egetNr, err := strconv.Atoi(versjonNr)
	if err != nil || egetNr <= 0 || os.Getenv("LOCALAPPDATA") == "" || erInstallert() || os.Getenv("STARLINK_VAKT_OVERLATT") != "" {
		return false // variabelen settes ved overlevering, så to kopier aldri kan starte hverandre i ring
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if harEgneData(exe) {
		return false
	}
	if !installertOppsatt() && butikkKjorer() { // utgaven fra Microsoft Store måler alt her: vis den, ikke start på nytt med tomme data
		aapneNettleser(fmt.Sprintf("http://127.0.0.1:%d/", standardPort))
		return true
	}
	maal := installertExe()
	if _, err := os.Stat(maal); err != nil || nrTil(maal) < egetNr {
		if err := os.MkdirAll(installMappe(), 0o755); err != nil {
			return false
		}
		ny := maal + ".ny"
		if err := kopierFil(exe, ny); err != nil {
			return false
		}
		if nrTil(ny) != egetNr { // kopien må starte og svare riktig før den tas i bruk
			os.Remove(ny)
			return false
		}
		os.Remove(maal + ".old")
		if _, err := os.Stat(maal); err == nil {
			os.Rename(maal, maal+".old") // en fil som kjører kan ikke overskrives, men den kan få nytt navn
		}
		if err := os.Rename(ny, maal); err != nil {
			os.Remove(ny)
			if _, err := os.Stat(maal); err != nil {
				os.Rename(maal+".old", maal) // byttet feilet: legg den forrige tilbake, så programmet ikke blir borte
			}
		} else if bergKjorende() {
			ventPaaStopp(15 * time.Second) // en eldre kopi kjørte: la den avslutte, så den nye tar over
		}
	}
	if _, err := os.Stat(maal); err != nil {
		return false
	}
	c := exec.Command(maal, args...)
	c.Dir = installMappe()
	c.Env = append(os.Environ(), "STARLINK_VAKT_OVERLATT=1")
	return c.Start() == nil
}

// harEgneData sier om det ligger innstillinger ved siden av programfila (eldre oppsett eller flyttbar bruk).
func harEgneData(exe string) bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(exe), "data", "innstillinger.json"))
	return err == nil
}

// standardDatamappe gir programmappen når fila kjøres fra et tilfeldig sted uten egne data. Da havner
// målingene på fast plass også om selve installasjonen ikke gikk, og installasjonen prøves igjen neste gang.
func standardDatamappe(exe string) string {
	if d := butikkData(); d != "" {
		return d
	}
	if erInstallert() || harEgneData(exe) || os.Getenv("LOCALAPPDATA") == "" {
		return ""
	}
	if n, err := strconv.Atoi(versjonNr); err != nil || n <= 0 {
		return ""
	}
	return filepath.Join(installMappe(), "data")
}

// ventPaaStopp venter til programmet som kjørte, har sluppet både ikonet og porten.
func ventPaaStopp(maks time.Duration) {
	frist := time.Now().Add(maks)
	for time.Now().Before(frist) {
		if !finnesKjorende() && !kjorerAllerede(standardPort) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func regSettTekst(nokkel uintptr, navn, verdi string) error {
	n, _ := syscall.UTF16PtrFromString(navn)
	v, err := syscall.UTF16FromString(verdi)
	if err != nil {
		return err
	}
	if r, _, _ := iRegSetValueEx.Call(nokkel, uintptr(unsafe.Pointer(n)), 0, regSZ, uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)*2)); r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func regAapne(sti string) (uintptr, error) {
	if err := iAdvapi.Load(); err != nil {
		return 0, err
	}
	s, _ := syscall.UTF16PtrFromString(sti)
	var h uintptr
	if r, _, _ := iRegCreateKeyEx.Call(hkcu, uintptr(unsafe.Pointer(s)), 0, 0, 0, regSkriv, 0, uintptr(unsafe.Pointer(&h)), 0); r != 0 {
		return 0, syscall.Errno(r)
	}
	return h, nil
}

// registrerAvinstallering gjør at Linjevakt står i Windows-innstillingene under «Apper», med Avinstaller.
func registrerAvinstallering() error {
	h, err := regAapne(avinstNokkl)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(syscall.Handle(h))
	exe := installertExe()
	for _, p := range [][2]string{
		{"DisplayName", "Linjevakt"}, {"DisplayVersion", versjon}, {"Publisher", "starlink.iversenonline.no"},
		{"InstallLocation", installMappe()}, {"DisplayIcon", exe}, {"UninstallString", `"` + exe + `" -avinstaller`},
		{"URLInfoAbout", nettsted + "/vakt.html"},
	} {
		if err := regSettTekst(h, p[0], p[1]); err != nil {
			return err
		}
	}
	en := uint32(1)
	for _, navn := range []string{"NoModify", "NoRepair"} {
		n, _ := syscall.UTF16PtrFromString(navn)
		iRegSetValueEx.Call(h, uintptr(unsafe.Pointer(n)), 0, regDWORD, uintptr(unsafe.Pointer(&en)), 4)
	}
	return nil
}

// Snarveien lages med Windows sitt eget snarveiobjekt (IShellLink). Det kjøres i en egen prosess
// (starlink-vakt.exe -snarvei), så en feil der aldri kan stoppe målingen.
type iGUID struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

var (
	clsidShellLink = iGUID{0x00021401, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW  = iGUID{0x000214F9, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = iGUID{0x0000010b, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// comKall kaller funksjon nummer nr i et COM-objekt.
//
//go:uintptrescapes
func comKall(obj unsafe.Pointer, nr int, args ...uintptr) uintptr {
	tabell := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(tabell, uintptr(nr)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

func lagSnarvei(sti string) error {
	runtime.LockOSThread() // COM hører til tråden den ble startet på
	defer runtime.UnlockOSThread()
	if err := iOle32.Load(); err != nil {
		return err
	}
	if r, _, _ := iCoInitializeEx.Call(0, 2); int32(r) < 0 {
		return errors.New("CoInitializeEx feilet")
	}
	defer iCoUninit.Call()
	var lenke unsafe.Pointer
	if r, _, _ := iCoCreate.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1, uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&lenke))); int32(r) < 0 || lenke == nil {
		return errors.New("fikk ikke laget snarveiobjektet")
	}
	defer comKall(lenke, 2) // Release
	tekst, _ := syscall.UTF16PtrFromString("Måler internettlinja di hele døgnet")
	if iButikk() {
		if err := pekTilPakken(lenke); err != nil {
			return err
		}
	} else {
		exe, _ := syscall.UTF16PtrFromString(installertExe())
		mappe, _ := syscall.UTF16PtrFromString(installMappe())
		if r := comKall(lenke, 20, uintptr(unsafe.Pointer(exe))); int32(r) < 0 { // SetPath
			return errors.New("SetPath feilet")
		}
		comKall(lenke, 9, uintptr(unsafe.Pointer(mappe))) // SetWorkingDirectory
	}
	comKall(lenke, 7, uintptr(unsafe.Pointer(tekst))) // SetDescription
	var fil unsafe.Pointer
	if r := comKall(lenke, 0, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&fil))); int32(r) < 0 || fil == nil { // QueryInterface
		return errors.New("fikk ikke lagret snarveien")
	}
	defer comKall(fil, 2)
	maal, _ := syscall.UTF16PtrFromString(sti)
	if r := comKall(fil, 6, uintptr(unsafe.Pointer(maal)), 1); int32(r) < 0 { // Save
		return errors.New("Save feilet")
	}
	return nil
}

// sikreInstallasjon kjøres i bakgrunnen ved oppstart av den installerte kopien: snarvei i Start-menyen og
// oppføring under «Apper». Feil logges bare.
func sikreInstallasjon() {
	if !erInstallert() {
		return
	}
	if err := registrerAvinstallering(); err != nil {
		log.Println("Installasjon: fikk ikke registrert avinstallering:", err)
	}
	if _, err := os.Stat(snarveiFil()); err != nil {
		c, avbryt := context.WithTimeout(context.Background(), 20*time.Second)
		defer avbryt()
		cmd := exec.CommandContext(c, installertExe(), "-snarvei")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := cmd.Run(); err != nil {
			log.Println("Installasjon: fikk ikke laget snarvei i Start-menyen:", err)
		}
	}
	if _, err := os.Stat(snarveiFil()); err == nil {
		os.Remove(gammelSnarvei()) // først når den nye er på plass
	}
}

// avinstaller fjerner programmet fra maskinen. Det som alt er sendt til nettstedet, slettes ikke herfra:
// det gjør brukeren med knappen under Innstillinger før avinstallering.
func avinstaller() int {
	if !erInstallert() { // startet fra en annen kopi: la den installerte gjøre jobben
		if _, err := os.Stat(installertExe()); err == nil && exec.Command(installertExe(), "-avinstaller").Start() == nil {
			return 0
		}
	}
	svar := spor("Avinstaller Linjevakt", "Linjevakt stoppes og fjernes fra maskinen.\n\nVil du også slette målingene og innstillingene som er lagret på denne maskinen?\n\nJa = slett alt. Nei = behold målingene. Avbryt = ikke avinstaller.\n\n(Det som er sendt til starlink.iversenonline.no, sletter du med knappen under Innstillinger i programmet før du avinstallerer.)")
	if svar != 6 && svar != 7 {
		return 1
	}
	if bergKjorende() {
		ventPaaStopp(20 * time.Second)
	}
	settAutostart(false)
	os.Remove(snarveiFil())
	os.Remove(gammelSnarvei())
	settSkrivebord(false)
	if iAdvapi.Load() == nil {
		s, _ := syscall.UTF16PtrFromString(avinstNokkl)
		iRegDeleteKey.Call(hkcu, uintptr(unsafe.Pointer(s)))
	}
	// Programfila kan ikke slette seg selv mens den kjører. Windows sin egen kommandolinje gjør det noen sekunder etter.
	m := installMappe()
	if !erInstallert() || !strings.HasSuffix(strings.ToLower(m), `\programs\starlink-vakt`) {
		return 0
	}
	ping := sysFil("ping.exe") // full sti, ellers leter kommandolinjen i mappen den står i først
	kommando := ping + ` -n 4 127.0.0.1 >nul & del /q "` + m + `\starlink-vakt.exe*" & rmdir "` + m + `"`
	if svar == 6 { // prøver noen ganger, i tilfelle fila fortsatt er i bruk et øyeblikk
		kommando = `for /l %i in (1,1,10) do (rmdir /s /q "` + m + `" 2>nul & (if not exist "` + m + `" exit) & ` + ping + ` -n 2 127.0.0.1 >nul)`
	}
	c := exec.Command(sysFil("cmd.exe"))
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CmdLine: `cmd.exe /c ` + kommando}
	c.Dir = sysMappen
	c.Start()
	return 0
}

// plattformFlagg tar seg av startvalgene som bare finnes på Windows. Gir (avslutningskode, true) når programmet skal avslutte.
func plattformFlagg(valg string) (int, bool) {
	switch valg {
	case "snarvei", "skrivebord":
		sti := snarveiFil()
		if valg == "skrivebord" {
			sti = skrivebordFil()
		}
		if sti == "" {
			return 1, true
		}
		if err := lagSnarvei(sti); err != nil {
			log.Println(err)
			return 1, true
		}
		return 0, true
	case "avinstaller":
		return avinstaller(), true
	}
	return 0, false
}
