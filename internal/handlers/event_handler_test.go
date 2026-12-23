package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"analytics-platform/internal/middleware"
	"analytics-platform/internal/models"
)

type stubEventWriter struct {
	events []models.Event
}

func TestCreateEventAdvertisesSupportedMethod(t *testing.T) {
	repo := &stubEventWriter{}
	req := httptest.NewRequest(http.MethodGet, "/events", nil)
	res := httptest.NewRecorder()
	NewEventHandler(repo).CreateEvent(res, req)
	if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("got status %d and Allow %q", res.Code, res.Header().Get("Allow"))
	}
}

func TestCreateEventRejectsOversizedBodies(t *testing.T) {
	for _, body := range []string{
		`{"event":"` + strings.Repeat("a", maxEventBodyBytes) + `","project_id":1}`,
		`{"event":"view","project_id":1}` + strings.Repeat(" ", maxEventBodyBytes),
	} {
		repo := &stubEventWriter{}
		req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body))
		req.Header.Set("X-API-Key", "project-one-key")
		res := httptest.NewRecorder()
		middleware.APIKeyMiddleware(testProjectLookup{}, NewEventHandler(repo).CreateEvent)(res, req)
		if res.Code != http.StatusRequestEntityTooLarge || len(repo.events) != 0 {
			t.Errorf("got status %d and %d stored events", res.Code, len(repo.events))
		}
	}
}

func TestCreateEventRequiresEventName(t *testing.T) {
	for _, body := range []string{
		`{"project_id":1}`,
		`{"event":"","project_id":1}`,
		`{"event":"  \t ","project_id":1}`,
	} {
		repo := &stubEventWriter{}
		req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body))
		req.Header.Set("X-API-Key", "project-one-key")
		res := httptest.NewRecorder()
		middleware.APIKeyMiddleware(testProjectLookup{}, NewEventHandler(repo).CreateEvent)(res, req)
		if res.Code != http.StatusBadRequest || len(repo.events) != 0 {
			t.Errorf("body %s: got status %d and %d stored events", body, res.Code, len(repo.events))
		}
	}
}

func (s *stubEventWriter) CreateEvent(_ context.Context, event models.Event) error {
	s.events = append(s.events, event)
	return nil
}

func TestCreateEventRequiresSingleJSONValue(t *testing.T) {
	const event = `{"event":"page_view","page":"/pricing","user_id":"u123","project_id":1}`
	tests := []struct {
		name, body string
		wantStatus int
	}{
		{"single event", event, http.StatusCreated},
		{"null event", "null", http.StatusBadRequest},
		{"trailing whitespace", event + " \n\t", http.StatusCreated},
		{"second event", event + "\n" + event, http.StatusBadRequest},
		{"trailing null", event + " null", http.StatusBadRequest},
		{"trailing garbage", event + " garbage", http.StatusBadRequest},
		{"malformed first event", `{"event":`, http.StatusBadRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &stubEventWriter{}
			handler := NewEventHandler(repo)
			req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(tc.body))
			req.Header.Set("X-API-Key", "project-one-key")
			res := httptest.NewRecorder()
			middleware.APIKeyMiddleware(testProjectLookup{}, handler.CreateEvent)(res, req)
			if res.Code != tc.wantStatus {
				t.Fatalf("got status %d, want %d: %s", res.Code, tc.wantStatus, res.Body.String())
			}
			if tc.wantStatus == http.StatusCreated {
				if got := res.Header().Get("Content-Type"); got != "application/json" {
					t.Errorf("got Content-Type %q, want application/json", got)
				}
				want := models.Event{Event: "page_view", Page: "/pricing", UserID: "u123", ProjectID: 1}
				if len(repo.events) != 1 || repo.events[0] != want {
					t.Fatalf("got persisted events %#v, want one %#v", repo.events, want)
				}
			} else if len(repo.events) != 0 {
				t.Fatalf("invalid body persisted %d event(s)", len(repo.events))
			}
		})
	}
}

func TestInvalidEventDoesNotEchoPayload(t *testing.T) {
	repo := &stubEventWriter{}
	body := `{"event":"page_view","project_id":1,"timestamp":"invalid-date-marker"}`
	req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body))
	req.Header.Set("X-API-Key", "project-one-key")
	res := httptest.NewRecorder()
	middleware.APIKeyMiddleware(testProjectLookup{}, NewEventHandler(repo).CreateEvent)(res, req)
	if res.Code != http.StatusBadRequest || res.Body.String() != "invalid event JSON\n" {
		t.Fatalf("got status %d and response %q", res.Code, res.Body.String())
	}
	if len(repo.events) != 0 {
		t.Fatalf("invalid event persisted")
	}
}

func TestCreateEventPreservesExplicitEventTime(t *testing.T) {
	repo := &stubEventWriter{}
	handler := middleware.APIKeyMiddleware(testProjectLookup{}, NewEventHandler(repo).CreateEvent)
	body := `{"event":"page_view","page":"/pricing","project_id":1,"timestamp":"2026-12-17T15:00:00+05:30"}`
	req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body))
	req.Header.Set("X-API-Key", "project-one-key")
	res := httptest.NewRecorder()

	handler(res, req)

	if res.Code != http.StatusCreated || len(repo.events) != 1 {
		t.Fatalf("got status %d and %d stored events", res.Code, len(repo.events))
	}
	want := time.Date(2026, time.December, 17, 9, 30, 0, 0, time.UTC)
	if got := repo.events[0].Timestamp; !got.Equal(want) {
		t.Fatalf("stored timestamp = %v, want instant %v", got, want)
	}
}

// MaxBytesReader must admit an event exactly at the advertised limit, not
// reject it early or permit an extra byte after the JSON document.
func TestCreateEventEnforcesExactBodyLimit(t *testing.T) {
	const event = `{"event":"view","project_id":1}`
	for _, tc := range []struct {
		extra, status, stored int
	}{
		{0, http.StatusCreated, 1},
		{1, http.StatusRequestEntityTooLarge, 0},
	} {
		repo := &stubEventWriter{}
		body := event + strings.Repeat(" ", maxEventBodyBytes-len(event)+tc.extra)
		req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body))
		req.Header.Set("X-API-Key", "project-one-key")
		res := httptest.NewRecorder()
		middleware.APIKeyMiddleware(testProjectLookup{}, NewEventHandler(repo).CreateEvent)(res, req)
		if res.Code != tc.status || len(repo.events) != tc.stored {
			t.Errorf("body size %d: got status %d and %d writes, want %d and %d", len(body), res.Code, len(repo.events), tc.status, tc.stored)
		}
	}
}
