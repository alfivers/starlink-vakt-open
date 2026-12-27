package main

// 0.9.11: hvilken leverandør linja kommer fra, lest ut av navnet adressen har i DNS (se minip.go). Det brukes bare på
// maskinen, til å vise hvilken rad som er din under Norge Rundt. Det sendes aldri.

import "strings"

var leverandorNavn = []struct{ del, navn string }{
	{"starlink", "Starlink"}, {"online.no", "Telenor"}, {"telenor", "Telenor"}, {"altibox", "Altibox"}, {"lyse.net", "Altibox"},
	{"nte.no", "NTE"}, {"nte-bredband", "NTE"}, {"ntebb", "NTE"}, {"getinternet.no", "Telia"}, {"get.no", "Telia"}, {"telia", "Telia"},
	{"netcom.no", "Telia mobil"}, {"nextgentel", "NextGenTel"}, {"globalconnect", "GlobalConnect"}, {"broadnet.no", "GlobalConnect"},
	{"eidsiva", "Eidsiva"}, {"neasonline", "Neas"}, {"neas.no", "Neas"}, {"svorka", "Svorka"}, {"tussa", "Tussa"}, {"enivest", "Enivest"},
	{"sognenett", "Sognenett"}, {"tafjord", "Tafjord"}, {"ice.net", "ice"},
}

func leverandorFra(navn ...string) string {
	for _, n := range navn {
		n = "." + strings.ToLower(n)
		for _, l := range leverandorNavn {
			if i := strings.Index(n, l.del); i > 0 && (n[i-1] == '.' || n[i-1] == '-' || !strings.Contains(l.del, ".")) {
				return l.navn
			}
		}
	}
	return ""
}

// leverandor er tom når vi ikke vet, og på VPN: da hører adressen til VPN-tjenesten.
func leverandor() string {
	v, ok := lesMinIP().(minIP)
	if !ok || vpnNaa() {
		return ""
	}
	return leverandorFra(v.N4, v.N6)
}
