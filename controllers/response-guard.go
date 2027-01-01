package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/repositories"
	"github.com/gin-gonic/gin"
)

const (
	ReasonClosed           = "closed"
	ReasonNotOpenYet       = "not_open_yet"
	ReasonLimitReached     = "limit_reached"
	ReasonAlreadyResponded = "already_responded"
	ReasonFilesInvalid     = "files_invalid"
)

func respondReason(c *gin.Context, code int, message, reason string) {
	c.JSON(code, dto.ErrorResponse{Error: message, Details: map[string]string{"reason": reason}})
}

func respondUnavailable(c *gin.Context, status string, opensAt, closesAt *time.Time) {
	if helpers.FormNotOpenYet(status, opensAt, closesAt) {
		c.JSON(http.StatusGone, dto.ErrorResponse{
			Error:   "This form isn't open yet",
			Details: map[string]string{"reason": ReasonNotOpenYet, "opens_at": opensAt.UTC().Format(time.RFC3339)},
		})
		return
	}
	respondReason(c, http.StatusGone, "This form is closed", ReasonClosed)
}

func respondBlocked(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, codes.ErrResponseLimitReached):
		respondReason(c, http.StatusGone, "This form is no longer accepting responses", ReasonLimitReached)
	case errors.Is(err, codes.ErrAlreadyResponded):
		respondReason(c, http.StatusConflict, "You've already responded to this form", ReasonAlreadyResponded)
	default:
		return false
	}
	return true
}

func submitGuard(c *gin.Context, formId uuid.UUID, settings json.RawMessage, clientId string) dto.SubmitGuard {
	s := helpers.ParseFormSettings(settings)
	return dto.SubmitGuard{
		FormID:     formId,
		Limit:      s.ResponseLimit,
		OncePer:    s.OneResponsePerPerson,
		Respondent: helpers.RespondentKey(c),
		ClientID:   clientId,
	}
}

func checkGuard(ctx context.Context, repo *repositories.ResponseRepository, g dto.SubmitGuard) error {
	if g.Limit != nil {
		reached, err := repo.LimitReached(ctx, g.FormID, *g.Limit)
		if err != nil {
			return err
		}
		if reached {
			return codes.ErrResponseLimitReached
		}
	}
	if g.OncePer {
		done, err := repo.HasResponded(ctx, g.FormID, g.Respondent, g.ClientID)
		if err != nil {
			return err
		}
		if done {
			return codes.ErrAlreadyResponded
		}
	}
	return nil
}
