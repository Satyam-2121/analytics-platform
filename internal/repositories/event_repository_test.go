package repositories

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"analytics-platform/internal/models"
)

type fakeEventStore struct {
	args  []any
	query string
}

func (s *fakeEventStore) Exec(ctx context.Context, query string, args ...any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.query, s.args = query, args
	return nil
}

func TestCreateEventPreservesClientTimestamp(t *testing.T) {
	store := &fakeEventStore{}
	repo := &EventRepository{CH: store}
	want := time.Date(2026, time.November, 7, 9, 30, 0, 0, time.UTC)

	err := repo.CreateEvent(context.Background(), models.Event{
		Event: "page_view", Page: "/pricing", UserID: "u123",
		ProjectID: 1, Timestamp: want,
	})
	if err != nil {
		t.Fatalf("CreateEvent returned %v", err)
	}
	if got := store.args[4].(time.Time); !got.Equal(want) {
		t.Fatalf("stored timestamp %v, want %v", got, want)
	}
}

func TestCreateEventDefaultsMissingTimestamp(t *testing.T) {
	store := &fakeEventStore{}
	repo := &EventRepository{CH: store}
	before := time.Now()

	if err := repo.CreateEvent(context.Background(), models.Event{ProjectID: 1}); err != nil {
		t.Fatalf("CreateEvent returned %v", err)
	}
	after := time.Now()
	got := store.args[4].(time.Time)
	if got.Before(before) || got.After(after) {
		t.Fatalf("default timestamp %v is outside [%v, %v]", got, before, after)
	}
}

func TestCreateEventPassesCancellationToStorage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	store := &fakeEventStore{}
	repo := &EventRepository{CH: store}
	if err := repo.CreateEvent(ctx, models.Event{ProjectID: 1}); !errors.Is(err, context.Canceled) {
		t.Fatalf("CreateEvent returned %v, want context.Canceled", err)
	}
}

func TestCreateEventBindsAllFieldsInColumnOrder(t *testing.T) {
	store := &fakeEventStore{}
	repo := &EventRepository{CH: store}
	event := models.Event{Event: "view's name", Page: "/pricing?filter=one", UserID: "用户", ProjectID: 42, Timestamp: time.Date(2027, 1, 2, 9, 30, 0, 0, time.UTC)}
	if err := repo.CreateEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	want := []any{event.Event, event.Page, event.UserID, event.ProjectID, event.Timestamp}
	if !reflect.DeepEqual(store.args, want) {
		t.Fatalf("bound arguments %#v, want %#v", store.args, want)
	}
	query := strings.Join(strings.Fields(store.query), " ")
	if query != "INSERT INTO events ( event, page, user_id, project_id, timestamp ) VALUES ( ?, ?, ?, ?, ? )" {
		t.Fatalf("unexpected insert columns or placeholders: %q", query)
	}
}
