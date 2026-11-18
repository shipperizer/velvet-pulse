package main

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeUntilShutdownDrainsInFlightRequests(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})

	srv := &http.Server{
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(started)
			<-release
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("drained"))
		}),
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	srvErrCh := make(chan error, 1)
	go func() {
		srvErrCh <- serveUntilShutdown(ctx, srv, ln, 2*time.Second, nil)
	}()

	respCh := make(chan int, 1)
	go func() {
		resp, reqErr := http.Get("http://" + ln.Addr().String() + "/slow")
		if reqErr != nil {
			t.Errorf("in-flight request failed: %v", reqErr)
			respCh <- 0
			return
		}
		_ = resp.Body.Close()
		respCh <- resp.StatusCode
	}()

	<-started
	cancel() // Trigger graceful shutdown while request is in flight.
	time.Sleep(30 * time.Millisecond)
	close(release)

	if code := <-respCh; code != http.StatusOK {
		t.Fatalf("in-flight request status = %d, want 200", code)
	}
	if err := <-srvErrCh; err != nil {
		t.Fatalf("serveUntilShutdown returned error: %v", err)
	}
}

func TestNewLogger(t *testing.T) {
	log, err := newLogger("debug")
	if err != nil {
		t.Fatalf("newLogger(debug) failed: %v", err)
	}
	_ = log.Sync()

	if _, err := newLogger("not-a-level"); err == nil {
		t.Fatalf("expected error for invalid log level, got nil")
	}
}
