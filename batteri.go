package main

// Batterimodus (0.8.1): går maskinen på batteri, pinges det hvert 30. sekund, og planlagte fartstester venter.

import (
	"context"
	"sync/atomic"
	"time"
)

const batteriPing = 30 // sekunder mellom pingene på batteri

// batteriSpar er sann når maskinen går på batteri og brukeren ikke har slått av batterimodus.
var batteriSpar atomic.Bool

func (a *App) batteriLokke(ctx context.Context) {
	for {
		a.mu.Lock()
		av := a.cfg.BatteriAv
		a.mu.Unlock()
		paa := paaBatteri()
		batteritid.prov(paa, time.Now().Unix())
		batteriSpar.Store(!av && paa)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
