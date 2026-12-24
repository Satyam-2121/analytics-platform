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
		createDemoData(db)
	}
	return server.Start(ctx, db)
}

func createDemoData(db *database.Database) {
	userRepo := repositories.NewUserRepository(db)

	email := fmt.Sprintf("test%d@example.com", time.Now().UnixNano())

	user, err := userRepo.CreateUser(email)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("User created: %+v\n", user)

	projectRepo := repositories.NewProjectRepository(db)

	project, err := projectRepo.CreateProject(
		"My Analytics App",
		user.ID,
	)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("Project created: %+v\n", project)

	eventRepo := repositories.NewEventRepository(db)

	err = eventRepo.CreateEvent(context.Background(), models.Event{
		Event:     "page_view",
		Page:      "/pricing",
		UserID:    "u123",
		ProjectID: project.ID,
		Timestamp: time.Now(),
	})
	if err != nil {
		log.Fatal(err)
	}

	log.Println("Event inserted successfully")

	analyticsRepo := repositories.NewAnalyticsRepository(db)

	total, err := analyticsRepo.GetTotalEvents(context.Background(), project.ID)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("Total Events: %d\n", total)

	_, err = analyticsRepo.GetTopPages(context.Background(), project.ID)
	if err != nil {
		log.Fatal(err)
	}
	log.Println("Demo data created")
}
