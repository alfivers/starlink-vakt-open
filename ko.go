package main

// 0.9.11: én kø for tunge jobber. En hastighetstest fyller linja, så ping mot datasentrene i verden samtidig ville gitt feil
// tall for begge. Den som kommer sist, venter.

import (
	"context"
	"sync"
	"time"
)

type jobbKo struct {
	mu   sync.Mutex
	hvem string
}

var tung jobbKo

// prov tar plassen hvis den er ledig.
func (k *jobbKo) prov(hvem string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.hvem != "" {
		return false
	}
	k.hvem = hvem
	return true
}

// vent tar plassen når den blir ledig. Gir false når programmet avslutter.
func (k *jobbKo) vent(ctx context.Context, hvem string) bool {
	for !k.prov(hvem) {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
	return true
}

func (k *jobbKo) slipp() {
	k.mu.Lock()
	k.hvem = ""
	k.mu.Unlock()
}
