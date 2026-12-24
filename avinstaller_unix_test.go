//go:build !windows && !darwin

package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// Uten systemd må avinstalleringen selv be programmet som kjører, om å avslutte.
func TestStoppKjorende(t *testing.T) {
	var stoppet, feilNokkel atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/api/enkel", func(w http.ResponseWriter, _ *http.Request) {
		if stoppet.Load() {
			http.Error(w, "", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"versjon":"0.9.8"}`))
	})
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"token":"abc"}`)) })
	mux.HandleFunc("/api/avslutt", func(w http.ResponseWriter, r *http.Request) {
		feilNokkel.Store(r.Method != http.MethodPost || r.Header.Get("X-Vakt") != "abc")
		stoppet.Store(true)
	})
	s := httptest.NewServer(mux)
	port := s.Listener.Addr().(*net.TCPAddr).Port
	if !stoppKjorende(port) || !stoppet.Load() || feilNokkel.Load() {
		t.Errorf("stoppet %v, feil nøkkel %v", stoppet.Load(), feilNokkel.Load())
	}
	s.Close()
	if !stoppKjorende(port) {
		t.Error("når ingenting kjører, er det ingenting å stoppe")
	}
}
