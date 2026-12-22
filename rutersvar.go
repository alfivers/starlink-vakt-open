package main

// Rutere som ikke svarer på ping (0.8.7). Mange rutere og bedriftsnett er satt opp til å la ping stå ubesvart, selv om
// alt virker. Da prøves to andre måter å måle den samme turen på, og den første som virker, brukes videre:
//
//	hopp: en ping mot internett som bare får leve ett ledd. Ruteren stopper den og sier fra, og tiden dit er svartiden.
//	tcp:  en tilkobling til en vanlig port på ruteren, som bare åpnes og lukkes. «Avvist» teller også som svar.
//
// Virker ingen av dem, er ruteren «stum». Da føres det ingen tall, i stedet for at den ser død ut og får skylda for brudd.

import (
	"errors"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	maateStum      = "stum"
	ruterForsok    = 3                // pinger uten svar på rad før de andre måtene prøves
	ruterMistet    = 60               // det samme når ruteren har svart før
	stumProvIgjen  = 10 * time.Minute // en stum ruter prøves igjen på alle måter så ofte
	stumPing       = 30 * time.Second // og med én vanlig ping så ofte: nettet eller VPN-en kan være byttet
	ruterMaateProv = 3                // hver måte må svare minst to av så mange ganger
)

var ruterPorter = []int{80, 443, 53}

// ruterSvar husker hvordan ruteren svarer. Den nullstilles når adressen skifter.
type ruterSvar struct {
	maate string // "" = ikke avgjort, ping, hopp, tcp:<port> eller stum
	svart bool
	tapt  int // uten svar på rad
	provd time.Time
	pinga time.Time // siste enkle ping mens ruteren er stum
	leter bool
}

// maalRuter måler ruteren én gang. maalt er false når det ikke finnes noe tall å føre.
func (l *Lokal) maalRuter(p pinger, ip net.IP, seq uint16, uteSvarer bool) (d time.Duration, svarte, maalt bool) {
	l.mu.Lock()
	maate, stumtid := l.rsvar.maate, l.rsvar.provd
	if maate == maateStum {
		if uteSvarer && !l.rsvar.leter && time.Since(stumtid) > stumProvIgjen {
			l.rsvar.leter = true
			go l.finnMaate(p, ip)
		}
		prov := uteSvarer && !l.rsvar.leter && time.Since(l.rsvar.pinga) > stumPing
		if prov {
			l.rsvar.pinga = time.Now()
		}
		l.mu.Unlock()
		if !prov {
			return 0, false, false
		}
		d, err := pingLokal(p, ip, seq)
		l.mu.Lock()
		defer l.mu.Unlock()
		if err != nil || !ip.Equal(l.ruter) || l.rsvar.maate != maateStum {
			return 0, false, false
		}
		l.rsvar = ruterSvar{maate: "ping", svart: true}
		return d, true, true
	}
	l.mu.Unlock()
	d, err := ruterEtter(maate, p, ip, seq)
	l.mu.Lock()
	defer l.mu.Unlock()
	if !ip.Equal(l.ruter) || l.rsvar.maate != maate { // byttet mens vi målte
		return 0, false, false
	}
	return d, err == nil, l.rsvar.ny(err == nil, uteSvarer, func() { go l.finnMaate(p, ip) })
}

// ny fører ett svar og sier om det skal telle med. Et uteblitt svar fra en ruter som aldri har svart, teller bare når
// nettet også er borte: ellers vet vi at ruteren virker, siden trafikken går gjennom den.
func (r *ruterSvar) ny(svarte, uteSvarer bool, let func()) (teller bool) {
	if svarte {
		r.svart, r.tapt = true, 0
		return true
	}
	if !uteSvarer {
		return true
	}
	r.tapt++
	grense := ruterForsok
	if r.svart {
		grense = ruterMistet
	}
	if r.tapt >= grense && !r.leter {
		r.leter = true
		let()
	}
	return r.svart
}

func ruterEtter(maate string, p pinger, ip net.IP, seq uint16) (time.Duration, error) {
	if maate == "hopp" {
		return ruterHopp(ip, ruterTimeout)
	}
	if port, ok := strings.CutPrefix(maate, "tcp:"); ok {
		return tcpSvar(ip, port, ruterTimeout)
	}
	return pingLokal(p, ip, seq)
}

// tcpSvar måler tiden til ruteren svarer på en tilkobling. Det sendes ingenting. «Avvist» er også et svar.
func tcpSvar(ip net.IP, port string, tid time.Duration) (time.Duration, error) {
	t0 := time.Now()
	c, err := net.DialTimeout("tcp4", net.JoinHostPort(ip.String(), port), tid)
	d := time.Since(t0)
	if err == nil {
		c.Close()
		return d, nil
	}
	if errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(err.Error(), "refused") {
		return d, nil
	}
	return 0, err
}

// finnMaate prøver måtene etter tur, rolig og aldri flere samtidig.
func (l *Lokal) finnMaate(p pinger, ip net.IP) {
	maater := []string{"ping", "hopp"}
	for _, port := range ruterPorter {
		maater = append(maater, "tcp:"+strconv.Itoa(port))
	}
	valgt := velgMaate(maater, func(m string, nr int) bool {
		time.Sleep(300 * time.Millisecond)
		_, err := ruterEtter(m, p, ip, uint16(0x5000+nr))
		return err == nil
	})
	l.mu.Lock()
	defer l.mu.Unlock()
	if !ip.Equal(l.ruter) {
		return
	}
	if valgt != l.rsvar.maate {
		l.rp = nil // tallene fra den gamle måten kan ikke sammenlignes med de nye
	}
	l.rsvar = ruterSvar{maate: valgt, provd: time.Now()}
}

func velgMaate(maater []string, prov func(m string, nr int) bool) string {
	for _, m := range maater {
		svar := 0
		for i := 0; i < ruterMaateProv && svar+ruterMaateProv-i >= 2; i++ {
			if prov(m, i) {
				svar++
			}
		}
		if svar >= 2 {
			return m
		}
	}
	return maateStum
}

// sammeNett sier om leddet som svarte, er ruteren selv, også når den svarer med en annen av adressene sine.
func sammeNett(svar, ruter net.IP) bool {
	a, b := svar.To4(), ruter.To4()
	return a != nil && b != nil && a[0] == b[0] && a[1] == b[1] && a[2] == b[2]
}
