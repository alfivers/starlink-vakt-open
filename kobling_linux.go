package main

import (
	"os"
	"strconv"
	"strings"
)

func lesSys(sti string) string {
	b, err := os.ReadFile(sti)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.Trim(string(b), "\x00"))
}

// koblingNaa leser kabelkortet fra /sys. Wi-Fi og kort uten kjent fart gir et tomt svar.
func koblingNaa() kobling {
	k := utKortet()
	if k == nil || virtueltKort(k.Name) {
		return kobling{}
	}
	mappe := "/sys/class/net/" + k.Name + "/"
	if _, err := os.Stat(mappe + "wireless"); err == nil {
		return kobling{}
	}
	fart, err := strconv.Atoi(lesSys(mappe + "speed"))
	if err != nil || fart <= 0 {
		return kobling{}
	}
	feil, _ := strconv.ParseUint(lesSys(mappe+"statistics/rx_errors"), 10, 64)
	return kobling{ok: true, fart: fart, halv: lesSys(mappe+"duplex") == "half", feil: feil}
}

func maskinTak() int { return maskinTakFra(lesSys("/proc/device-tree/model")) }
