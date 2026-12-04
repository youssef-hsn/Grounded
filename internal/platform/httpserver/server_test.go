package httpserver

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/youssef-hsn/Grounded/internal/apperror"
)

func TestNew_WiresMiddlewareStack(t *testing.T) {
	logger, _ := newTestLogger()
	engine := New(logger)
	engine.GET("/panic", func(_ *gin.Context) {
		panic("boom")
	})
	engine.GET("/not-found-err", func(c *gin.Context) {
		_ = c.Error(apperror.New(apperror.NotFound, "widget not found"))
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("panic route status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("panic route Content-Type = %q, want application/problem+json", ct)
	}
	if rec.Header().Get(RequestIDHeader) == "" {
		t.Error("expected X-Request-ID header on panic response")
	}

	req2 := httptest.NewRequest(http.MethodGet, "/not-found-err", nil)
	rec2 := httptest.NewRecorder()
	engine.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNotFound {
		t.Errorf("error route status = %d, want %d", rec2.Code, http.StatusNotFound)
	}
	if rec2.Header().Get(RequestIDHeader) == "" {
		t.Error("expected X-Request-ID header on error response")
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to find free port: %v", err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatalf("failed to close probe listener: %v", err)
	}
	return addr
}

func waitForListener(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server at %s did not become ready within %s", addr, timeout)
}

func TestServe_GracefulShutdown_DrainsInFlightRequest(t *testing.T) {
	addr := freeAddr(t)

	inFlight := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/slow", func(w http.ResponseWriter, _ *http.Request) {
		close(inFlight)
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("done"))
	})

	ctx, cancel := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- Serve(ctx, addr, mux)
	}()

	waitForListener(t, addr, 2*time.Second)

	reqResult := make(chan *http.Response, 1)
	reqErr := make(chan error, 1)
	go func() {
		resp, err := http.Get(fmt.Sprintf("http://%s/slow", addr))
		if err != nil {
			reqErr <- err
			return
		}
		reqResult <- resp
	}()

	select {
	case <-inFlight:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight request never started")
	}

	shutdownStart := time.Now()
	cancel()

	select {
	case err := <-serveDone:
		if err != nil {
			t.Errorf("Serve returned error on graceful shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return within bound after ctx cancellation")
	}
	shutdownElapsed := time.Since(shutdownStart)
	if shutdownElapsed >= shutdownTimeout {
		t.Errorf("shutdown took %s, expected well under the %s bound (should return as soon as the in-flight request drains)", shutdownElapsed, shutdownTimeout)
	}

	select {
	case resp := <-reqResult:
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("in-flight request status = %d, want %d (must not be dropped abruptly)", resp.StatusCode, http.StatusOK)
		}
	case err := <-reqErr:
		t.Fatalf("in-flight request failed during graceful shutdown: %v", err)
	case <-time.After(1 * time.Second):
		t.Fatal("in-flight request result never arrived")
	}
}

func TestServe_ReturnsImmediateListenError(t *testing.T) {
	addr := freeAddr(t)
	blocker, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("failed to occupy port: %v", err)
	}
	defer func() { _ = blocker.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mux := http.NewServeMux()
	errCh := make(chan error, 1)
	go func() {
		errCh <- Serve(ctx, addr, mux)
	}()

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected Serve to return an error when the port is already in use")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return promptly on listen failure")
	}
}
