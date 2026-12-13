package repositories

import (
	"context"

	"analytics-platform/internal/database"
)

type PageStat struct {
	Page  string `json:"page"`
	Count uint64 `json:"count"`
}

type AnalyticsRepository struct {
	DB *database.Database
}

func NewAnalyticsRepository(db *database.Database) *AnalyticsRepository {
	return &AnalyticsRepository{
		DB: db,
	}
}

func (r *AnalyticsRepository) GetTotalEvents(ctx context.Context, projectID int) (uint64, error) {
	var count uint64

	err := r.DB.CH.QueryRow(
		ctx,
		`
		SELECT count(*)
		FROM events
		WHERE project_id = ?
		`,
		projectID,
	).Scan(&count)

	if err != nil {
		return 0, err
	}

	return count, nil
}

func (r *AnalyticsRepository) GetTopPages(ctx context.Context, projectID int) ([]PageStat, error) {

	rows, err := r.DB.CH.Query(
		ctx,
		`
		SELECT page, count(*)
		FROM events
		WHERE project_id = ?
		GROUP BY page
		ORDER BY count(*) DESC, page ASC
		`,
		projectID,
	)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	return collectPageStats(rows)
}

type pageRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func collectPageStats(rows pageRows) ([]PageStat, error) {
	var stats []PageStat

	for rows.Next() {

		var stat PageStat

		err := rows.Scan(&stat.Page, &stat.Count)
		if err != nil {
			return nil, err
		}

		stats = append(stats, stat)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return stats, nil
}
