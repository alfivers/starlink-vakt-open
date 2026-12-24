//go:build darwin

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// macOS: programmet legger seg selv i «Programmer» i hjemmemappen (~/Applications/Starlink-vakt.app), har
// dataene i ~/Library/Application Support/Starlink-vakt og starter ved pålogging med en LaunchAgent for brukeren.
// Ingenting krever administrator. Det finnes ikke noe ikon ved klokka: oversikten åpnes ved å åpne appen igjen.

const (
	macBunt   = "Starlink-vakt.app"
	macMerke  = "no.iversenonline.starlink-vakt"
	macOverl  = "STARLINK_VAKT_OVERLATT"
	macRuteKm = "/sbin/route"
)

func macHjem() string { h, _ := os.UserHomeDir(); return h }

func macAppMappe() string { return filepath.Join(macHjem(), "Applications", macBunt) }
func installertExe() string {
	return filepath.Join(macAppMappe(), "Contents", "MacOS", "starlink-vakt")
}
func macDatamappe() string {
	return filepath.Join(macHjem(), "Library", "Application Support", "Starlink-vakt", "data")
}
func tjenesteFil() string {
	return filepath.Join(macHjem(), "Library", "LaunchAgents", macMerke+".plist")
}

func xmlTekst(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// ---- Ping ----

// macOS tillater «ping uten root» med en ICMP-sokkel av typen DGRAM. Til forskjell fra Linux må programmet
// regne ut sjekksummen selv, og svaret kommer med IP-hodet foran. Virker det ikke, brukes TCP-måling.
const kanSkjules = false // på Mac ligger programmet i menylinja, og vinduet er en vanlig nettleser

func skjulVindu() bool   { return false }
func skjulMedMini() bool { return false }
func aapneMini() bool    { return false } // minivinduet åpnes av nettleseren
func visVindu() bool     { return false }

type macPinger struct{}

func nyPinger() (pinger, string) {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, syscall.IPPROTO_ICMP)
	if err != nil {
		return tcpPinger{}, "tcp"
	}
	syscall.Close(fd)
	// Prøve mot maskinen selv, som alltid svarer: da vet vi at sending og tolking av svaret virker på denne
	// macOS-versjonen, uavhengig av om nettet er oppe akkurat nå. Ellers brukes TCP-måling.
	var m macPinger
	if _, err := m.ping(net.IPv4(127, 0, 0, 1), 1, 2*time.Second); err == nil {
		return m, "icmp"
	}
	return tcpPinger{}, "tcp"
}

func icmpSum(b []byte) uint16 {
	var s uint32
	for i := 0; i+1 < len(b); i += 2 {
		s += uint32(b[i])<<8 | uint32(b[i+1])
	}
	if len(b)%2 == 1 {
		s += uint32(b[len(b)-1]) << 8
	}
	for s>>16 != 0 {
		s = s&0xffff + s>>16
	}
	return ^uint16(s)
}

func (macPinger) ping(ip net.IP, seq uint16, timeout time.Duration) (time.Duration, error) {
	ip4 := ip.To4()
	if ip4 == nil {
		return 0, errors.New("bare IPv4")
	}
	syscall.ForkLock.RLock()
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, syscall.IPPROTO_ICMP)
	if err == nil {
		syscall.CloseOnExec(fd)
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return 0, err
	}
	defer syscall.Close(fd)
	tv := syscall.NsecToTimeval(timeout.Nanoseconds())
	syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)
	id := uint16(os.Getpid())
	pkt := []byte{8, 0, 0, 0, byte(id >> 8), byte(id), byte(seq >> 8), byte(seq), 's', 't', 'a', 'r', 'l', 'i', 'n', 'k', '-', 'v', 'a', 'k', 't', 0, 0, 0}
	sum := icmpSum(pkt)
	pkt[2], pkt[3] = byte(sum>>8), byte(sum)
	var sa syscall.SockaddrInet4
	copy(sa.Addr[:], ip4)
	t0 := time.Now()
	if err := syscall.Sendto(fd, pkt, 0, &sa); err != nil {
		return 0, err
	}
	buf := make([]byte, 512)
	for {
		n, from, err := syscall.Recvfrom(fd, buf, 0)
		if err == syscall.EINTR && time.Since(t0) < timeout {
			continue // et signal avbrøt ventingen: det er ikke en tapt pakke
		}
		if err != nil {
			return 0, errors.New("tapt")
		}
		b := buf[:n]
		if n >= 20 && b[0]>>4 == 4 { // IP-hodet står foran på macOS
			if h := int(b[0]&0x0f) * 4; h >= 20 && h <= n {
				b = b[h:]
			}
		}
		fra, ok := from.(*syscall.SockaddrInet4)
		if len(b) >= 8 && b[0] == 0 && b[4] == byte(id>>8) && b[5] == byte(id) && b[6] == byte(seq>>8) && b[7] == byte(seq) && ok && net.IP(fra.Addr[:]).Equal(ip4) {
			return time.Since(t0), nil
		}
		if time.Since(t0) > timeout {
			return 0, errors.New("tapt")
		}
	}
}

// standardGateway spør systemets eget verktøy (route) om ruteren. Bare lesing.
func standardGateway() net.IP {
	c, stopp := context.WithTimeout(context.Background(), 4*time.Second)
	defer stopp()
	ut, err := exec.CommandContext(c, macRuteKm, "-n", "get", "default").Output()
	if err != nil || len(ut) > 1<<16 {
		return nil
	}
	for _, linje := range strings.Split(string(ut), "\n") {
		f := strings.Fields(linje)
		if len(f) == 2 && f[0] == "gateway:" {
			if ip := net.ParseIP(f[1]); ip != nil && ip.To4() != nil {
				return ip.To4()
			}
		}
	}
	return nil
}

// ---- Start ved pålogging ----

func harAutostart() bool {
	_, err := os.Stat(tjenesteFil())
	return err == nil
}

func settAutostart(paa bool) error {
	if !paa {
		err := os.Remove(tjenesteFil())
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if _, err := os.Stat(installertExe()); err == nil {
		exe = installertExe() // alltid den faste plassen når den finnes, aldri en midlertidig sti
	}
	if err := os.MkdirAll(filepath.Dir(tjenesteFil()), 0o755); err != nil {
		return err
	}
	// Starter én gang ved pålogging. Programmet starter seg selv på nytt etter oppdatering.
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>` + macMerke + `</string>
	<key>ProgramArguments</key>
	<array><string>` + xmlTekst(exe) + `</string><string>-ikke-aapne</string></array>
	<key>RunAtLoad</key><true/>
	<key>ProcessType</key><string>Background</string>
</dict>
</plist>
`
	return os.WriteFile(tjenesteFil(), []byte(plist), 0o644)
}

// ---- Installasjon ----

func macInfoPlist() string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Starlink-vakt</string>
	<key>CFBundleDisplayName</key><string>Starlink-vakt</string>
	<key>CFBundleIdentifier</key><string>` + macMerke + `</string>
	<key>CFBundleExecutable</key><string>starlink-vakt</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>` + xmlTekst(versjon) + `</string>
	<key>CFBundleVersion</key><string>` + xmlTekst(versjonNr) + `</string>
	<key>LSUIElement</key><true/>
	<key>NSLocalNetworkUsageDescription</key><string>Starlink-vakt måler svartiden til ruteren din og leser status fra Starlink-antennen. Det leser bare.</string>
</dict>
</plist>
`
}

// nrTil kjører selvtesten i en programfil og gir versjonsnummeret den melder (0 hvis den ikke svarer riktig).
func nrTil(exe string) int {
	c, stopp := context.WithTimeout(context.Background(), 20*time.Second)
	defer stopp()
	ut, err := exec.CommandContext(c, exe, "-selvtest").Output()
	if err != nil {
		return 0
	}
	const merke = "starlink-vakt selvtest ok nr="
	i := strings.Index(string(ut), merke)
	if i < 0 {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(strings.SplitN(string(ut)[i+len(merke):], "\n", 2)[0]))
	return n
}

func kopierFil(fra, til string) error {
	inn, err := os.Open(fra)
	if err != nil {
		return err
	}
	defer inn.Close()
	ut, err := os.OpenFile(til, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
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

func sammeFil(a, b string) bool {
	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}

func harEgneData(exe string) bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(exe), "data", "innstillinger.json"))
	return err == nil
}

// overlatTilInstallert: startet fra for eksempel Nedlastinger (på Mac ofte fra en midlertidig, skrivebeskyttet
// sti). Programfila kopieres til ~/Applications/Starlink-vakt.app, og kopien der tar over. Gir true når denne
// kopien skal avslutte.
func overlatTilInstallert(args []string) bool {
	egetNr, err := strconv.Atoi(versjonNr)
	if err != nil || egetNr <= 0 || macHjem() == "" || os.Getenv(macOverl) != "" {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	maal := installertExe()
	if sammeFil(exe, maal) || harEgneData(exe) {
		return false
	}
	if _, err := os.Stat(maal); err != nil || nrTil(maal) < egetNr {
		if err := os.MkdirAll(filepath.Dir(maal), 0o755); err != nil {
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
		if err := os.Rename(ny, maal); err != nil {
			os.Remove(ny)
			return false
		}
		os.WriteFile(filepath.Join(macAppMappe(), "Contents", "Info.plist"), []byte(macInfoPlist()), 0o644)
	}
	if kjorerAllerede(standardPort) {
		return false // en kopi kjører allerede: denne åpner bare oversikten til den (se main)
	}
	c := exec.Command(maal, args...)
	c.Dir = filepath.Dir(maal)
	c.Env = append(os.Environ(), macOverl+"=1")
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // lever videre når denne kopien avslutter
	return c.Start() == nil
}

// standardDatamappe: dataene ligger alltid i brukerens Library, aldri inne i appen, med mindre noen har lagt
// en datamappe ved siden av fila (flyttbar bruk).
func standardDatamappe(exe string) string {
	if harEgneData(exe) || macHjem() == "" {
		return ""
	}
	if n, err := strconv.Atoi(versjonNr); err != nil || n <= 0 {
		return ""
	}
	return macDatamappe()
}

// sikreInstallasjon holder Info.plist i appen i takt med versjonen som kjører (etter en oppdatering).
func sikreInstallasjon() {
	exe, err := os.Executable()
	if err != nil || !sammeFil(exe, installertExe()) {
		return
	}
	p := filepath.Join(macAppMappe(), "Contents", "Info.plist")
	ny := macInfoPlist()
	if b, err := os.ReadFile(p); err == nil && string(b) == ny {
		return
	}
	os.WriteFile(p, []byte(ny), 0o644)
}

// avinstaller fjerner oppstarten og appen. Målingene og innstillingene på denne maskinen slettes bare når brukeren
// svarer ja (0.9.8), slik som på Windows og Linux. Det som er delt, slettes fra programmet («Slett alt om meg») før
// avinstallering.
func avinstaller() int {
	if !filepath.IsAbs(macHjem()) || len(macHjem()) < 2 { // uten hjemmemappe ville stiene under pekt på feil sted
		fmt.Println("Fant ikke hjemmemappen din. Ingenting er slettet.")
		return 1
	}
	fmt.Print("Slette målingene og innstillingene på denne maskinen også? (j/N) ")
	svar, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	slettData := strings.EqualFold(strings.TrimSpace(svar), "j")
	os.Remove(tjenesteFil())
	c, stopp := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopp()
	if ut, err := exec.CommandContext(c, "/usr/bin/pgrep", "-x", "starlink-vakt").Output(); err == nil {
		for _, f := range strings.Fields(string(ut)) {
			if pid, err := strconv.Atoi(f); err == nil && pid > 1 && pid != os.Getpid() {
				syscall.Kill(pid, syscall.SIGTERM)
			}
		}
		time.Sleep(2 * time.Second)
	}
	mapper := []string{macAppMappe()}
	if slettData {
		if c, ok := lesInnstillinger(macDatamappe()); ok && c.NokkelK != "" {
			glemNokkel(c.ID)
		}
		mapper = append(mapper, filepath.Dir(macDatamappe()))
	}
	feil := 0
	for _, m := range mapper {
		if err := os.RemoveAll(m); err != nil {
			fmt.Println("Klarte ikke å fjerne", m, "–", err)
			feil = 1
		}
	}
	if feil == 0 && slettData {
		fmt.Println("Starlink-vakt er fjernet fra denne maskinen.")
	} else if feil == 0 {
		fmt.Println("Starlink-vakt er fjernet. Målingene og innstillingene ligger igjen i", filepath.Dir(macDatamappe()))
	}
	return feil
}

func plattformFlagg(valg string) (int, bool) {
	if valg == "avinstaller" {
		return avinstaller(), true
	}
	return 0, false
}

// ---- Ikon i menylinja (meny_mac.go) og varsler (varsel_mac.go) ----

func kjorKurv(ctx context.Context, a *App, adr string) {
	go macVarsler(ctx, a)
	macMeny(ctx, a, adr)
}
func ventPaaKurv() {}

// visFeil viser en vanlig systemdialog. Teksten sendes som argument, aldri som en del av skriptet.
func visFeil(tekst string) {
	c, stopp := context.WithTimeout(context.Background(), 60*time.Second)
	defer stopp()
	exec.CommandContext(c, "/usr/bin/osascript",
		"-e", "on run argv",
		"-e", `display dialog (item 1 of argv) with title "Starlink-vakt" buttons {"OK"} default button 1 with icon stop`,
		"-e", "end run", tekst).Run()
}
