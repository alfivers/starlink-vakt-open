//go:build !windows

package main

import "testing"

func TestTolkNetstat(t *testing.T) {
	s := `Name       Mtu   Network       Address            Ipkts Ierrs     Ibytes    Opkts Oerrs     Obytes  Coll
lo0        16384 <Link#1>                        1000     0     500000     1000     0     500000     0
en0        1500  <Link#11>   aa:bb:cc:dd:ee:ff  90000     0  123456789    45000     0    9876543     0
en0        1500  192.168.1     192.168.1.20     90000     -  123456789    45000     -    9876543     -
utun3      1380  <Link#19>                         10     0       4242       20     0       2121     0
`
	for navn, vil := range map[string][2]uint64{"en0": {123456789, 9876543}, "utun3": {4242, 2121}, "lo0": {500000, 500000}} {
		if inn, ut, ok := tolkNetstat(s, navn); !ok || inn != vil[0] || ut != vil[1] {
			t.Errorf("%s: %d %d %v", navn, inn, ut, ok)
		}
	}
	if _, _, ok := tolkNetstat(s, "en9"); ok {
		t.Error("et kort som ikke finnes, skal ikke gi tall")
	}
}
