package repositories

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"analytics-platform/internal/database"
	"analytics-platform/internal/models"
)

type ProjectRepository struct {
	DB *database.Database
}

func NewProjectRepository(db *database.Database) *ProjectRepository {
	return &ProjectRepository{
		DB: db,
	}
}

func (r *ProjectRepository) CreateProject(ctx context.Context, name string, userID int) (*models.Project, error) {

	query := `
	INSERT INTO projects(name, user_id, api_key)
	VALUES($1, $2, gen_random_uuid())
	RETURNING id, name, api_key, user_id, created_at
	`

	var project models.Project

	err := r.DB.Postgres.QueryRow(
		ctx,
		query,
		name,
		userID,
	).Scan(
		&project.ID,
		&project.Name,
		&project.APIKey,
		&project.UserID,
		&project.CreatedAt,
	)

	if err != nil {
		return nil, err
	}

	return &project, nil
}

func (r *ProjectRepository) GetByAPIKey(
	ctx context.Context,
	apiKey string,
) (*models.Project, error) {
	var key pgtype.UUID
	if err := key.Scan(apiKey); err != nil {
		return nil, pgx.ErrNoRows
	}

	query := `
	SELECT id, name, api_key, user_id, created_at
	FROM projects
	WHERE api_key = $1
	`

	var project models.Project

	err := r.DB.Postgres.QueryRow(
		ctx,
		query,
		key,
	).Scan(
		&project.ID,
		&project.Name,
		&project.APIKey,
		&project.UserID,
		&project.CreatedAt,
	)

	if err != nil {
		return nil, err
	}

	return &project, nil
}
