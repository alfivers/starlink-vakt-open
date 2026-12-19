package main

import (
	"net"
	"strings"
)

// tolkTraceroute henter adressen til leddet ut av svaret fra traceroute, når det bare er spurt om ett ledd.
// ferdig = det er ikke flere ledd hjemme (adressen er ute på internett).
func tolkTraceroute(ut string) (ip net.IP, ferdig bool) {
	for _, linje := range strings.Split(ut, "\n") {
		f := strings.Fields(linje)
		if len(f) < 2 {
			continue
		}
		v := net.ParseIP(f[1]).To4()
		if v == nil {
			continue
		}
		if !v.IsPrivate() {
			return nil, true
		}
		return v, false
	}
	return nil, false // leddet svarer ikke på slike spørsmål: prøv neste
}
