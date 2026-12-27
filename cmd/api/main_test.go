package main

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"analytics-platform/internal/models"
	"analytics-platform/internal/repositories"
)

type seedFixture struct {
	t         *testing.T
	ctx       context.Context
	failureAt string
	calls     []string
}

var seedFailure = errors.New("fixture failure")

func (s *seedFixture) step(ctx context.Context, name string) error {
	s.t.Helper()
	if ctx != s.ctx {
		s.t.Fatal("seed operation did not use startup context")
	}
	s.calls = append(s.calls, name)
	if name == s.failureAt {
		return seedFailure
	}
	return nil
}
func (s *seedFixture) CreateUser(ctx context.Context, _ string) (*models.User, error) {
	return &models.User{ID: 2}, s.step(ctx, "user")
}
func (s *seedFixture) CreateProject(ctx context.Context, _ string, userID int) (*models.Project, error) {
	if userID != 2 {
		s.t.Fatal("wrong user ID")
	}
	return &models.Project{ID: 3}, s.step(ctx, "project")
}
func (s *seedFixture) CreateEvent(ctx context.Context, event models.Event) error {
	if event.ProjectID != 3 || event.Page != "/pricing" {
		s.t.Fatal("wrong demo event")
	}
	return s.step(ctx, "event")
}
func (s *seedFixture) GetTotalEvents(ctx context.Context, projectID int) (uint64, error) {
	if projectID != 3 {
		s.t.Fatal("wrong project ID")
	}
	return 1, s.step(ctx, "total")
}
func (s *seedFixture) GetTopPages(ctx context.Context, projectID int) ([]repositories.PageStat, error) {
	if projectID != 3 {
		s.t.Fatal("wrong project ID")
	}
	return nil, s.step(ctx, "pages")
}

func TestSeedDemoReturnsErrorsInsteadOfExiting(t *testing.T) {
	steps := []string{"user", "project", "event", "total", "pages"}
	for i, failAt := range steps {
		t.Run(failAt, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			f := &seedFixture{t: t, ctx: ctx, failureAt: failAt}
			if err := createDemoData(ctx, f, f, f, f); !errors.Is(err, seedFailure) {
				t.Fatalf("expected wrapped seed failure, got %v", err)
			}
			if !reflect.DeepEqual(f.calls, steps[:i+1]) {
				t.Fatalf("unexpected calls: %v", f.calls)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &seedFixture{t: t, ctx: ctx}
	if err := createDemoData(ctx, f, f, f, f); err != nil || !reflect.DeepEqual(f.calls, steps) {
		t.Fatalf("success: calls %v, err %v", f.calls, err)
	}
}
