package server

import (
	"log"
	"net/http"
	"time"

	"analytics-platform/internal/database"
	"analytics-platform/internal/handlers"
	"analytics-platform/internal/middleware"
	"analytics-platform/internal/repositories"
	"analytics-platform/internal/services"
)

func registerHealth(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("OK"))
	})
}

func Start(db *database.Database) {
	mux := http.NewServeMux()
	registerHealth(mux)

	// Repositories

	projectRepo := repositories.NewProjectRepository(db)
	eventRepo := repositories.NewEventRepository(db)
	analyticsRepo := repositories.NewAnalyticsRepository(db)

	// Services

	cacheService := services.NewCacheService(
		db.Redis,
	)

	// Handlers

	eventHandler := handlers.NewEventHandler(eventRepo)

	analyticsHandler := handlers.NewAnalyticsHandler(
		analyticsRepo,
		cacheService,
	)

	// Protected Routes

	mux.HandleFunc(
		"/events",
		middleware.APIKeyMiddleware(
			projectRepo,
			eventHandler.CreateEvent,
		),
	)

	mux.HandleFunc(
		"/analytics/events",
		middleware.APIKeyMiddleware(
			projectRepo,
			analyticsHandler.GetTotalEvents,
		),
	)

	mux.HandleFunc(
		"/analytics/pages",
		middleware.APIKeyMiddleware(
			projectRepo,
			analyticsHandler.GetTopPages,
		),
	)

	log.Println("REGISTERED: /events")
	log.Println("REGISTERED: /analytics/events")
	log.Println("REGISTERED: /analytics/pages")
	log.Println("Server running on :8080")

	server := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	err := server.ListenAndServe()
	if err != nil {
		log.Fatal(err)
	}
}
