package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// En treg linje skal få hele fila, også når den tar mye lengre tid enn det er lov å være stille.
func TestHentFilPaaTregLinje(t *testing.T) {
	stille := filStille
	defer func() { filStille = stille }()
	filStille = 400 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for i := 0; i < 20; i++ {
			w.Write([]byte(strings.Repeat("a", 100)))
			w.(http.Flusher).Flush()
			if r.URL.Path == "/stopper" && i == 4 {
				<-r.Context().Done()
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}))
	defer srv.Close()
	if b, err := hentFil(context.Background(), srv.URL+"/treg", 2000); err != nil || len(b) != 2000 {
		t.Fatalf("treg linje: %d byte, %v", len(b), err)
	}
	if _, err := hentFil(context.Background(), srv.URL+"/treg", 1500); err == nil {
		t.Fatal("en fil som er større enn manifestet sier, ble godtatt")
	}
	start := time.Now()
	if _, err := hentFil(context.Background(), srv.URL+"/stopper", 2000); err == nil {
		t.Fatal("en nedlasting som stoppet helt, ble godtatt")
	}
	if tok := time.Since(start); tok > 5*time.Second {
		t.Fatalf("ga ikke opp i tide: %s", tok)
	}
}
