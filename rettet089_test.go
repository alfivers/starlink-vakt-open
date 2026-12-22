package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

// Forbruket er bare for maskinen selv, også i spolingen (se /api/forbruk).
func TestForbruketVisesIkkeForAndre(t *testing.T) {
	na := time.Now().Unix()
	forbruket.mu.Lock()
	gammel := forbruket.Timer
	forbruket.Timer = []ForbrukTid{{T: na - 3000, Ned: 5e9}}
	forbruket.mu.Unlock()
	defer func() { forbruket.mu.Lock(); forbruket.Timer = gammel; forbruket.mu.Unlock() }()
	a := &App{lager: nyttLager(t.TempDir()), lokal: &Lokal{}}
	for fra, vil := range map[string]int{"127.0.0.1:5000": 1, "192.168.1.50:5000": 0} {
		r := httptest.NewRequest("GET", "/api/spol", nil)
		r.RemoteAddr = fra
		w := httptest.NewRecorder()
		a.apiSpol(w, r)
		var ut struct {
			Trafikk []ForbrukTid `json:"trafikk"`
		}
		if json.Unmarshal(w.Body.Bytes(), &ut) != nil || len(ut.Trafikk) != vil {
			t.Errorf("%s: %d timer med forbruk, ventet %d", fra, len(ut.Trafikk), vil)
		}
	}
}
