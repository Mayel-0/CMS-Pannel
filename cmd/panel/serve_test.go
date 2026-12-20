package main

import (
	"net"
	"net/http"
	"syscall"
	"testing"
	"time"
)

// MAEL-450 : à l'arrêt (SIGTERM d'une mise en ligne), la requête en cours se termine normalement.
func TestServeFinishesInFlightRequestOnSIGTERM(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	started := make(chan struct{})
	srv := &http.Server{Addr: addr, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond) // enregistrement en cours
		w.WriteHeader(http.StatusNoContent)
	})}
	done := make(chan error, 1)
	go func() { done <- serve(srv) }()

	got := make(chan int, 1)
	go func() {
		for range 50 { // le serveur démarre
			resp, err := http.Get("http://" + addr)
			if err == nil {
				resp.Body.Close()
				got <- resp.StatusCode
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		got <- 0
	}()
	<-started
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if code := <-got; code != http.StatusNoContent {
		t.Fatalf("requête en cours coupée : code %d", code)
	}
	if err := <-done; err != nil {
		t.Fatalf("serve : %v", err)
	}
}
