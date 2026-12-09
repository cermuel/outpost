package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ResponseFileRepository struct {
	pool *pgxpool.Pool
}

func NewResponseFileRepository(pool *pgxpool.Pool) *ResponseFileRepository {
	return &ResponseFileRepository{pool: pool}
}

func (fr *ResponseFileRepository) CountForField(parent context.Context, responseId uuid.UUID, fieldId string) (int, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var count int
	err := fr.pool.QueryRow(ctx,
		`SELECT count(*) FROM response_files WHERE response_id = $1 AND field_id = $2`,
		responseId, fieldId).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("Error counting response files: %w", err)
	}
	return count, nil
}

func (fr *ResponseFileRepository) Create(parent context.Context, file model.ResponseFile) (model.ResponseFile, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	err := fr.pool.QueryRow(ctx,
		`INSERT INTO response_files (response_id, field_id, public_id, resource_type, url, name, mime, size)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING id, created_at`,
		file.ResponseID, file.FieldID, file.PublicID, file.ResourceType, file.URL, file.Name, file.Mime, file.Size,
	).Scan(&file.ID, &file.CreatedAt)
	if err != nil {
		return file, fmt.Errorf("Error saving response file: %w", err)
	}
	return file, nil
}

func (fr *ResponseFileRepository) DeleteUnsubmitted(parent context.Context, responseId, fileId uuid.UUID) (model.ResponseFile, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	var file model.ResponseFile
	err := fr.pool.QueryRow(ctx,
		`DELETE FROM response_files rf
		 USING responses r
		 WHERE rf.id = $2 AND rf.response_id = $1 AND r.id = rf.response_id AND r.submitted_at IS NULL
		 RETURNING rf.public_id, rf.resource_type`,
		responseId, fileId).Scan(&file.PublicID, &file.ResourceType)
	if errors.Is(err, pgx.ErrNoRows) {
		return file, codes.ErrResponseFileNotFound
	}
	if err != nil {
		return file, fmt.Errorf("Error deleting response file: %w", err)
	}
	return file, nil
}

func (fr *ResponseFileRepository) AllOwned(parent context.Context, responseId uuid.UUID, refs []dto.FileRef) (bool, error) {
	if len(refs) == 0 {
		return true, nil
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	fields := make([]string, len(refs))
	files := make([]string, len(refs))
	for i, r := range refs {
		fields[i], files[i] = r.FieldID, r.FileID
	}

	var owned int
	err := fr.pool.QueryRow(ctx,
		`SELECT count(DISTINCT rf.id)
		 FROM unnest($2::text[], $3::text[]) AS a(field_id, file_id)
		 JOIN response_files rf ON rf.response_id = $1 AND rf.field_id = a.field_id AND rf.id::text = a.file_id`,
		responseId, fields, files).Scan(&owned)
	if err != nil {
		return false, fmt.Errorf("Error checking response files: %w", err)
	}
	return owned == len(refs), nil
}
