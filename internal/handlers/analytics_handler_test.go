package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"analytics-platform/internal/middleware"
	"analytics-platform/internal/repositories"
)

type stubAnalytics struct {
	total    uint64
	calls    int
	queryErr error
}

func TestAnalyticsEndpointsRejectNonGETRequests(t *testing.T) {
	h := NewAnalyticsHandler(nil, nil)
	for _, tc := range []struct {
		name, target string
		handler      http.HandlerFunc
	}{
		{"total events", "/analytics/events?project_id=1", h.GetTotalEvents},
		{"top pages", "/analytics/pages?project_id=1", h.GetTopPages},
	} {
		for _, method := range []string{http.MethodPost, http.MethodDelete} {
			t.Run(tc.name+" "+method, func(t *testing.T) {
				req := httptest.NewRequest(method, tc.target, nil)
				req.Header.Set("X-API-Key", "project-one-key")
				res := httptest.NewRecorder()
				middleware.APIKeyMiddleware(testProjectLookup{}, tc.handler)(res, req)
				if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != http.MethodGet {
					t.Fatalf("got status %d, Allow %q", res.Code, res.Header().Get("Allow"))
				}
			})
		}
	}
}

func TestTopPagesReturnsEmptyArrayWhenNoEventsExist(t *testing.T) {
	h := NewAnalyticsHandler(&stubAnalytics{}, &stubAnalyticsCache{})
	req := httptest.NewRequest(http.MethodGet, "/analytics/pages?project_id=1", nil)
	req.Header.Set("X-API-Key", "project-one-key")
	res := httptest.NewRecorder()
	middleware.APIKeyMiddleware(testProjectLookup{}, h.GetTopPages)(res, req)
	if res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != "[]" {
		t.Fatalf("got status %d, body %q; want 200 and []", res.Code, res.Body.String())
	}
	if got := res.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("got Content-Type %q, want application/json", got)
	}
}

func (s *stubAnalytics) GetTotalEvents(ctx context.Context, _ int) (uint64, error) {
	s.calls++
	s.queryErr = ctx.Err()
	return s.total, s.queryErr
}

func (s *stubAnalytics) GetTopPages(ctx context.Context, _ int) ([]repositories.PageStat, error) {
	s.queryErr = ctx.Err()
	return nil, s.queryErr
}

type stubAnalyticsCache struct {
	value            string
	err, setErr      error
	setKey, setValue string
	getContextErr    error
}

func (s *stubAnalyticsCache) Get(ctx context.Context, _ string) (string, error) {
	s.getContextErr = ctx.Err()
	return s.value, s.err
}
func (s *stubAnalyticsCache) Set(_ context.Context, key, value string) error {
	s.setKey, s.setValue = key, value
	return s.setErr
}

func TestAnalyticsReadsPassRequestCancellation(t *testing.T) {
	for _, path := range []string{"/analytics/events", "/analytics/pages"} {
		t.Run(path, func(t *testing.T) {
			repo := &stubAnalytics{}
			cache := &stubAnalyticsCache{err: errors.New("cache miss")}
			h := NewAnalyticsHandler(repo, cache)
			handler := h.GetTopPages
			if path == "/analytics/events" {
				handler = h.GetTotalEvents
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, path+"?project_id=1", nil)
			req.Header.Set("X-API-Key", "project-one-key")
			middleware.APIKeyMiddleware(testProjectLookup{}, handler)(httptest.NewRecorder(), req)
			if !errors.Is(repo.queryErr, context.Canceled) {
				t.Errorf("query received context error %v, want context.Canceled", repo.queryErr)
			}
			if path == "/analytics/events" && !errors.Is(cache.getContextErr, context.Canceled) {
				t.Errorf("cache read received context error %v, want context.Canceled", cache.getContextErr)
			}
		})
	}
}

func TestTotalEventsResponseIsConsistentAcrossCacheStates(t *testing.T) {
	tests := []struct {
		name, cached  string
		cacheErr      error
		wantRepoCalls int
	}{
		{"cache hit", "42", nil, 0},
		{"cache miss", "", errors.New("cache miss"), 1},
		{"invalid cache value", "not-a-number", nil, 1},
		{"negative cache value", "-1", nil, 1},
		{"overflowing cache value", "18446744073709551616", nil, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &stubAnalytics{total: 42}
			cache := &stubAnalyticsCache{value: tc.cached, err: tc.cacheErr}
			h := NewAnalyticsHandler(repo, cache)
			req := httptest.NewRequest(http.MethodGet, "/analytics/events?project_id=1", nil)
			req.Header.Set("X-API-Key", "project-one-key")
			res := httptest.NewRecorder()
			middleware.APIKeyMiddleware(testProjectLookup{}, h.GetTotalEvents)(res, req)
			if res.Code != http.StatusOK {
				t.Fatalf("got status %d, want 200", res.Code)
			}
			if got := res.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("got Content-Type %q, want application/json", got)
			}
			var body map[string]interface{}
			if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if len(body) != 1 || body["total_events"] != float64(42) {
				t.Errorf("got response %v, want {total_events: 42}", body)
			}
			if repo.calls != tc.wantRepoCalls {
				t.Errorf("got %d repository calls, want %d", repo.calls, tc.wantRepoCalls)
			}
			if tc.wantRepoCalls > 0 && (cache.setKey != "analytics:events:1" || cache.setValue != "42") {
				t.Errorf("got cache write %q=%q, want analytics:events:1=42", cache.setKey, cache.setValue)
			}
		})
	}
}

func TestTotalEventsSucceedsWhenCacheWriteFails(t *testing.T) {
	repo := &stubAnalytics{total: 17}
	cache := &stubAnalyticsCache{err: errors.New("cache miss"), setErr: errors.New("cache offline")}
	handler := middleware.APIKeyMiddleware(testProjectLookup{}, NewAnalyticsHandler(repo, cache).GetTotalEvents)
	req := httptest.NewRequest(http.MethodGet, "/analytics/events?project_id=1", nil)
	req.Header.Set("X-API-Key", "project-one-key")
	res := httptest.NewRecorder()

	handler(res, req)

	if res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != `{"total_events":17}` {
		t.Fatalf("got status %d, body %q; want 200 and the database count", res.Code, res.Body.String())
	}
	if repo.calls != 1 || cache.setKey != "analytics:events:1" || cache.setValue != "17" {
		t.Fatalf("got %d database calls and cache write %q=%q", repo.calls, cache.setKey, cache.setValue)
	}
}

func TestAnalyticsRejectsAmbiguousOrMalformedProjectQueries(t *testing.T) {
	h := NewAnalyticsHandler(nil, nil) // Invalid requests must never reach storage or cache.
	for _, path := range []struct {
		url     string
		handler http.HandlerFunc
	}{
		{"/analytics/events", h.GetTotalEvents},
		{"/analytics/pages", h.GetTopPages},
	} {
		for _, query := range []string{"", "?project_id=", "?project_id=0", "?project_id=-1",
			"?project_id=1&project_id=2", "?project_id=1&project_id=1", "?project_id=1&bad=%zz"} {
			t.Run(path.url+query, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, path.url+query, nil)
				req.Header.Set("X-API-Key", "project-one-key")
				res := httptest.NewRecorder()
				middleware.APIKeyMiddleware(testProjectLookup{}, path.handler)(res, req)
				if res.Code != http.StatusBadRequest {
					t.Fatalf("got %d, want 400", res.Code)
				}
			})
		}
	}
}
