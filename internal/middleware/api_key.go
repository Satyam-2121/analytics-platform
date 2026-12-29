package middleware

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"analytics-platform/internal/models"
)

type projectIDKey struct{}

type projectLookup interface {
	GetByAPIKey(ctx context.Context, apiKey string) (*models.Project, error)
}

// ProjectID returns the project authenticated by APIKeyMiddleware.
func ProjectID(ctx context.Context) (int, bool) {
	id, ok := ctx.Value(projectIDKey{}).(int)
	return id, ok
}

func APIKeyMiddleware(
	projectRepo projectLookup,
	next http.HandlerFunc,
) http.HandlerFunc {

	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")

		keys := r.Header.Values("X-API-Key")
		if len(keys) == 0 || (len(keys) == 1 && keys[0] == "") {
			http.Error(w, "missing api key", http.StatusUnauthorized)
			return
		}
		// Reject repeated or proxy-combined credentials rather than accepting
		// whichever value happened to be listed first.
		if len(keys) != 1 || strings.Contains(keys[0], ",") {
			http.Error(w, "invalid api key", http.StatusUnauthorized)
			return
		}
		apiKey := keys[0]

		project, err := projectRepo.GetByAPIKey(r.Context(), apiKey)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				http.Error(w, "invalid api key", http.StatusUnauthorized)
			} else {
				log.Printf("api key lookup failed: %v", err)
				http.Error(w, "authentication temporarily unavailable", http.StatusServiceUnavailable)
			}
			return
		}

		ctx := context.WithValue(r.Context(), projectIDKey{}, project.ID)
		next(w, r.WithContext(ctx))
	}
}
