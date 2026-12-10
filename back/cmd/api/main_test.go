package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	api "github.com/EwanCz/Area/back/cmd/api/internal"
)

// startServe runs serve on a free local port and returns its address, the
// function that stops it and the channel that receives what serve returns.
func startServe(t *testing.T, h http.Handler) (addr string, stop context.CancelFunc, done <-chan error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	errc := make(chan error, 1)
	go func() { errc <- serve(ctx, ln, h) }()
	return ln.Addr().String(), cancel, errc
}

// waitServe fails the test unless serve returned nil within shutdownTimeout.
func waitServe(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned %v, want nil", err)
		}
	case <-time.After(shutdownTimeout):
		t.Fatal("serve did not return after the context was canceled")
	}
}

// waitRefused waits until addr refuses new connections, the first thing
// http.Server.Shutdown and Close do.
func waitRefused(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(shutdownTimeout)
	for time.Now().Before(deadline) {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			return
		}
		_ = conn.Close()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the port still accepts connections after the stop")
}

func TestServeAnswersThenStops(t *testing.T) {
	addr, stop, done := startServe(t, api.NewHandler(&api.Server{}))

	resp, err := http.Get("http://" + addr + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	stop()
	waitServe(t, done)
	waitRefused(t, addr)
}

func TestServeLetsRequestInFlightFinish(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusOK)
	})
	addr, stop, done := startServe(t, slow)

	status := make(chan int, 1)
	go func() {
		resp, err := http.Get("http://" + addr + "/")
		if err != nil {
			status <- 0
			return
		}
		_ = resp.Body.Close()
		status <- resp.StatusCode
	}()

	<-started // the request is inside the handler
	stop()
	waitRefused(t, addr) // serve has started to stop
	close(release)

	if got := <-status; got != http.StatusOK {
		t.Fatalf("request in flight got status %d, want %d", got, http.StatusOK)
	}
	waitServe(t, done)
}

func TestServeGivesUpOnABodyThatNeverEnds(t *testing.T) {
	previous := readTimeout
	readTimeout = 200 * time.Millisecond
	t.Cleanup(func() { readTimeout = previous })
	read := make(chan error, 1)
	addr, stop, done := startServe(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		read <- err
	}))

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	// One byte of the ten announced, then nothing.
	if _, err := io.WriteString(conn, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 10\r\n\r\na"); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-read:
		if err == nil {
			t.Fatal("the body was read without an error, want a timeout")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server still waits for the body")
	}
	stop()
	waitServe(t, done)
}
