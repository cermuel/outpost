package repositories

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/model"
	"github.com/jackc/pgx/v5"
)

// frequencySQL builds the lookup order for a preference: the form's, then the
// workspace's, then the fallback. Arguments are SQL expressions, never user input.
func frequencySQL(user, workspace, form, event, channel, fallback string) string {
	match := `SELECT p.frequency FROM notification_preferences p
		WHERE p.user_id = ` + user + ` AND p.workspace_id = ` + workspace + `
		AND p.event = ` + event + ` AND p.channel = ` + channel

	return `COALESCE((` + match + ` AND p.form_id = ` + form + `), (` + match + ` AND p.form_id IS NULL), ` + fallback + `)`
}

// Check returns how often a user wants an event on a channel.
func (r *NotificationRepository) Check(parent context.Context, p dto.CheckNotiPayload) (model.NotificationFrequency, error) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	var frequency model.NotificationFrequency
	err := r.pool.QueryRow(ctx,
		`SELECT `+frequencySQL("$1", "$2", "$3::uuid", "$4", "$5", "$6::notification_frequency"),
		p.UserID, p.WorkspaceID, p.FormID, p.Event, p.Channel, model.DefaultFrequency(p.Event, p.Channel)).Scan(&frequency)
	if err != nil {
		return "", fmt.Errorf("Error checking notification preference: %w", err)
	}
	return frequency, nil
}

// Preferences returns every event and channel with defaults filled in. With a
// formId it includes that form's overrides.
func (r *NotificationRepository) Preferences(parent context.Context, userId, workspaceId uuid.UUID, formId *uuid.UUID) ([]dto.ResolvedPreference, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	if err := r.checkForm(ctx, workspaceId, formId); err != nil {
		return nil, err
	}

	rows, _ := r.pool.Query(ctx, `SELECT * FROM notification_preferences
		WHERE user_id = $1 AND workspace_id = $2 AND (form_id IS NULL OR form_id = $3::uuid)
		ORDER BY form_id NULLS FIRST`, userId, workspaceId, formId)
	saved, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.NotificationPreference])
	if err != nil {
		return nil, fmt.Errorf("Error getting notification preferences: %w", err)
	}

	resolved := make([]dto.ResolvedPreference, 0, len(model.NotificationEvents)*len(model.NotificationChannels))
	for _, event := range model.NotificationEvents {
		for _, channel := range model.NotificationChannels {
			resolved = append(resolved, resolvePreference(saved, event, channel))
		}
	}
	return resolved, nil
}

// resolvePreference expects workspace rows before form rows, so forms win.
func resolvePreference(saved []model.NotificationPreference, event model.NotificationEvent, channel model.NotificationChannel) dto.ResolvedPreference {
	resolved := dto.ResolvedPreference{
		Event:     event,
		Channel:   channel,
		Frequency: model.DefaultFrequency(event, channel),
		Source:    dto.SourceDefault,
	}
	for _, p := range saved {
		if p.Event != event || p.Channel != channel {
			continue
		}
		resolved.Frequency = p.Frequency
		resolved.Source = dto.SourceWorkspace
		if p.FormID != nil {
			resolved.Source = dto.SourceForm
		}
	}
	return resolved
}

func (r *NotificationRepository) SavePreferences(parent context.Context, userId, workspaceId uuid.UUID, formId *uuid.UUID, preferences []dto.NotificationPreferenceInput) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	if err := r.checkForm(ctx, workspaceId, formId); err != nil {
		return err
	}

	// Each target matches one of the table's two partial unique indexes.
	conflict := `(user_id, workspace_id, event, channel) WHERE form_id IS NULL`
	if formId != nil {
		conflict = `(user_id, workspace_id, form_id, event, channel) WHERE form_id IS NOT NULL`
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, p := range preferences {
		_, err := tx.Exec(ctx, `INSERT INTO notification_preferences (user_id, workspace_id, form_id, event, channel, frequency)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT `+conflict+`
			DO UPDATE SET frequency = EXCLUDED.frequency, updated_at = now()`,
			userId, workspaceId, formId, p.Event, p.Channel, p.Frequency)
		if err != nil {
			return fmt.Errorf("Error saving notification preference: %w", err)
		}
	}

	return tx.Commit(ctx)
}

// ResetFormPreferences removes a form's overrides so it follows the workspace.
func (r *NotificationRepository) ResetFormPreferences(parent context.Context, userId, workspaceId, formId uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	if err := r.checkForm(ctx, workspaceId, &formId); err != nil {
		return err
	}

	_, err := r.pool.Exec(ctx, `DELETE FROM notification_preferences WHERE user_id = $1 AND workspace_id = $2 AND form_id = $3`,
		userId, workspaceId, formId)
	if err != nil {
		return fmt.Errorf("Error resetting notification preferences: %w", err)
	}
	return nil
}

func (r *NotificationRepository) checkForm(ctx context.Context, workspaceId uuid.UUID, formId *uuid.UUID) error {
	if formId == nil {
		return nil
	}

	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM forms WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL)`,
		*formId, workspaceId).Scan(&exists)
	if err != nil {
		return fmt.Errorf("Error checking form: %w", err)
	}
	if !exists {
		return codes.ErrFormNotFound
	}
	return nil
}
