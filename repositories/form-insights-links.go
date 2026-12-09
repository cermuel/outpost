package repositories

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/cermuel/outpost/dto"
	"github.com/jackc/pgx/v5"
)

func (fr *FormRepository) insightLinks(ctx context.Context, formId uuid.UUID, start, to time.Time) ([]dto.InsightsLink, error) {
	rows, err := fr.pool.Query(ctx,
		`SELECT l.ref, l.name,
		        count(r.id),
		        count(r.id) FILTER (WHERE r.answers <> '{}'::jsonb),
		        count(r.id) FILTER (WHERE r.submitted_at IS NOT NULL)
		 FROM form_links l
		 LEFT JOIN responses r ON r.form_id = l.form_id AND r.meta->>'ref' = l.ref AND r.deleted_at IS NULL
		      AND r.started_at >= $2 AND r.started_at < $3
		 WHERE l.form_id = $1
		 GROUP BY l.id
		 ORDER BY 3 DESC, l.created_at DESC`,
		formId, start, to)
	if err != nil {
		return nil, fmt.Errorf("Error getting link insights: %w", err)
	}
	links, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dto.InsightsLink])
	if err != nil {
		return nil, fmt.Errorf("Error reading link insights: %w", err)
	}
	if links == nil {
		links = []dto.InsightsLink{}
	}
	return links, nil
}
