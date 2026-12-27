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

// stromSpar er sann når strømsparing er slått på i systemet, også med laderen i. Da svarer maskinen selv tregere, og pingen
// ser dårligere ut enn linja er (0.9.11).
var stromSpar atomic.Bool

func (a *App) batteriLokke(ctx context.Context) {
	for {
		a.mu.Lock()
		av := a.cfg.BatteriAv
		a.mu.Unlock()
		paa := paaBatteri()
		batteritid.prov(paa, time.Now().Unix())
		batteriSpar.Store(!av && paa)
		stromSpar.Store(sparerStrom())
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
