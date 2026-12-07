package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
