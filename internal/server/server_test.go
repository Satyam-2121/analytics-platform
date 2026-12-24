package server

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHealthProbe(t *testing.T) {
	mux := http.NewServeMux()
	registerHealth(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	for _, tc := range []struct {
		method string
		status int
	}{
		{http.MethodGet, http.StatusOK},
		{http.MethodHead, http.StatusOK},
		{http.MethodPost, http.StatusMethodNotAllowed},
	} {
		t.Run(tc.method, func(t *testing.T) {
			req, err := http.NewRequest(tc.method, server.URL+"/health", nil)
			if err != nil {
				t.Fatal(err)
			}
			res, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != tc.status {
				t.Fatalf("status = %d, want %d", res.StatusCode, tc.status)
			}
			if tc.status == http.StatusOK && res.Header.Get("Cache-Control") != "no-store" {
				t.Fatal("successful probe is cacheable")
			}
			if tc.method == http.MethodGet && string(body) != "OK" {
				t.Fatalf("GET body = %q", body)
			}
			if tc.method == http.MethodHead && len(body) != 0 {
				t.Fatalf("HEAD body = %q", body)
			}
			if tc.method == http.MethodPost && !strings.Contains(res.Header.Get("Allow"), "GET") {
				t.Fatal("405 response did not advertise GET")
			}
		})
	}
}

func TestServerDrainsAnInFlightRequestOnShutdown(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		select {
		case <-release:
			w.WriteHeader(http.StatusCreated)
		case <-r.Context().Done():
		}
	})}
	done := make(chan error, 1)
	go func() { done <- serveUntilCanceled(ctx, server, listener) }()
	client := &http.Client{Timeout: 5 * time.Second}
	results := make(chan error, 1)
	go func() {
		res, err := client.Get("http://" + listener.Addr().String())
		if err == nil {
			res.Body.Close()
			if res.StatusCode != http.StatusCreated {
				err = fmt.Errorf("status = %d, want 201", res.StatusCode)
			}
		}
		results <- err
	}()
	select {
	case <-entered:
	case err := <-results:
		t.Fatalf("request ended early: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("request did not start")
	}
	cancel()
	// Shutdown closes listeners before waiting for active handlers.
	until := time.Now().Add(3 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", listener.Addr().String(), 100*time.Millisecond)
		if err != nil {
			break
		}
		conn.Close()
		if time.Now().After(until) {
			t.Fatal("listener stayed open")
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case err := <-done:
		t.Fatalf("server returned before in-flight request completed: %v", err)
	default:
	}
	close(release)
	select {
	case err := <-results:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("request did not complete")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down")
	}
}
