package jobs

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type ClearResponseArgs struct {
}

func (ClearResponseArgs) Kind() string {
	return "clear-responses"
}

func (ClearResponseArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 5,
		UniqueOpts:  river.UniqueOpts{ByPeriod: time.Hour * 1},
	}
}

type ClearResponseWorker struct {
	river.WorkerDefaults[ClearResponseArgs]
	pool *pgxpool.Pool
}

func (w *ClearResponseWorker) Work(ctx context.Context, job *river.Job[ClearResponseArgs]) error {
	log.Printf("Started worker to clear responses")
	tags, err := w.pool.Exec(ctx,
		`DELETE FROM responses r
 			USING forms f
 			WHERE r.form_id = f.id
 			AND f.settings ? 'retention_days'
 			AND r.started_at < now() - make_interval(days => (f.settings->>'retention_days')::int)`,
	)

	if err != nil {
		log.Printf("Error deleting responses: %s", err)
		return fmt.Errorf("Error deleting responses: %w", err)
	}
	log.Printf("Successfully deleted %d responses", tags.RowsAffected())
	return nil
}
