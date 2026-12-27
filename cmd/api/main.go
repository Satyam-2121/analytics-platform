package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"analytics-platform/internal/database"
	"analytics-platform/internal/models"
	"analytics-platform/internal/repositories"
	"analytics-platform/internal/server"
)

func main() {
	seedDemo := flag.Bool("seed-demo", false, "create a demo user, project, and event for local development")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *seedDemo); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, seedDemo bool) error {
	postgres, err := database.ConnectPostgres()
	if err != nil {
		return err
	}
	defer postgres.Close()

	clickhouseConn, err := database.ConnectClickHouse()
	if err != nil {
		return err
	}
	defer clickhouseConn.Close()

	db := &database.Database{
		Postgres: postgres,
		Redis:    database.NewRedisClient(),
		CH:       clickhouseConn,
	}

	defer db.Redis.Close()
	if seedDemo {
		if err := createDemoData(ctx, repositories.NewUserRepository(db), repositories.NewProjectRepository(db), repositories.NewEventRepository(db), repositories.NewAnalyticsRepository(db)); err != nil {
			return fmt.Errorf("seed demo data: %w", err)
		}
	}
	return server.Start(ctx, db)
}

type demoUsers interface {
	CreateUser(context.Context, string) (*models.User, error)
}
type demoProjects interface {
	CreateProject(context.Context, string, int) (*models.Project, error)
}
type demoEvents interface {
	CreateEvent(context.Context, models.Event) error
}
type demoAnalytics interface {
	GetTotalEvents(context.Context, int) (uint64, error)
	GetTopPages(context.Context, int) ([]repositories.PageStat, error)
}

func createDemoData(ctx context.Context, userRepo demoUsers, projectRepo demoProjects, eventRepo demoEvents, analyticsRepo demoAnalytics) error {

	email := fmt.Sprintf("test%d@example.com", time.Now().UnixNano())

	user, err := userRepo.CreateUser(ctx, email)
	if err != nil {
		return fmt.Errorf("create demo user: %w", err)
	}

	log.Printf("User created: %+v\n", user)

	project, err := projectRepo.CreateProject(
		ctx,
		"My Analytics App",
		user.ID,
	)
	if err != nil {
		return fmt.Errorf("create demo project: %w", err)
	}

	log.Printf("Project created: %+v\n", project)

	err = eventRepo.CreateEvent(ctx, models.Event{
		Event:     "page_view",
		Page:      "/pricing",
		UserID:    "u123",
		ProjectID: project.ID,
		Timestamp: time.Now(),
	})
	if err != nil {
		return fmt.Errorf("insert demo event: %w", err)
	}

	log.Println("Event inserted successfully")

	total, err := analyticsRepo.GetTotalEvents(ctx, project.ID)
	if err != nil {
		return fmt.Errorf("count demo events: %w", err)
	}

	log.Printf("Total Events: %d\n", total)

	_, err = analyticsRepo.GetTopPages(ctx, project.ID)
	if err != nil {
		return fmt.Errorf("query demo pages: %w", err)
	}
	log.Println("Demo data created")
	return nil
}
