package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"

	"analytics-platform/internal/middleware"
	"analytics-platform/internal/repositories"
)

type analyticsReader interface {
	GetTotalEvents(ctx context.Context, projectID int) (uint64, error)
	GetTopPages(ctx context.Context, projectID int) ([]repositories.PageStat, error)
}

type analyticsCache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
}

type AnalyticsHandler struct {
	AnalyticsRepo analyticsReader
	CacheService  analyticsCache
}

func NewAnalyticsHandler(
	repo analyticsReader,
	cache analyticsCache,
) *AnalyticsHandler {
	return &AnalyticsHandler{
		AnalyticsRepo: repo,
		CacheService:  cache,
	}
}

// Reject malformed and ambiguous queries instead of silently taking the first value.
func readProjectID(rawQuery string) (int, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return 0, err
	}
	values := query["project_id"]
	if len(values) != 1 {
		return 0, fmt.Errorf("expected exactly one project_id")
	}
	id, err := strconv.Atoi(values[0])
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid project_id")
	}
	return id, nil
}

func (h *AnalyticsHandler) GetTotalEvents(
	w http.ResponseWriter,
	r *http.Request,
) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	projectID, err := readProjectID(r.URL.RawQuery)
	if err != nil {
		http.Error(w, "invalid project_id", http.StatusBadRequest)
		return
	}
	if authenticatedID, ok := middleware.ProjectID(r.Context()); !ok || projectID != authenticatedID {
		http.Error(w, "project does not match api key", http.StatusForbidden)
		return
	}

	cacheKey := fmt.Sprintf(
		"analytics:events:%d",
		projectID,
	)

	ctx := r.Context()
	cached, err := h.CacheService.Get(ctx, cacheKey)

	if err == nil {
		if total, parseErr := strconv.ParseUint(cached, 10, 64); parseErr == nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]uint64{"total_events": total})
			return
		}
	}

	total, err := h.AnalyticsRepo.GetTotalEvents(ctx, projectID)
	if err != nil {
		log.Printf("total events query failed: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	h.CacheService.Set(
		ctx,
		cacheKey,
		strconv.FormatUint(total, 10),
	)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]uint64{
		"total_events": total,
	})
}

func (h *AnalyticsHandler) GetTopPages(
	w http.ResponseWriter,
	r *http.Request,
) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	projectID, err := readProjectID(r.URL.RawQuery)
	if err != nil {
		http.Error(w, "invalid project_id", http.StatusBadRequest)
		return
	}
	if authenticatedID, ok := middleware.ProjectID(r.Context()); !ok || projectID != authenticatedID {
		http.Error(w, "project does not match api key", http.StatusForbidden)
		return
	}

	pages, err := h.AnalyticsRepo.GetTopPages(r.Context(), projectID)
	if err != nil {
		log.Printf("top pages query failed: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if pages == nil {
		pages = []repositories.PageStat{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(pages)
}
