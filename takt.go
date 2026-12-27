package main

// 0.9.11: serveren kan be programmet sende sjeldnere, så vi kan avlaste den uten en ny programversjon. Tallet kan bare
// endre hvor ofte det sendes, aldri hva som sendes.

import "sync/atomic"

const (
	taktMinst = 5
	taktMest  = 120
)

var sendTakt atomic.Int64

// settTakt husker takten fra serveren. Uten et tall gjelder den vanlige, og tall utenfor grensene klippes.
func settTakt(minutter int) {
	if minutter <= 0 {
		minutter = sendRolig
	}
	sendTakt.Store(int64(min(max(minutter, taktMinst), taktMest)))
}

func taktNaa() int {
	if t := int(sendTakt.Load()); t > 0 {
		return t
	}
	return sendRolig
}
