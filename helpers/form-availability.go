package helpers

import (
	"time"

	"github.com/cermuel/outpost/model"
)

func FormIsOpen(status string, opensAt, closesAt *time.Time) bool {
	return status == string(model.Published) && !hasPassed(closesAt) && !isUpcoming(opensAt)
}

func FormNotOpenYet(status string, opensAt, closesAt *time.Time) bool {
	return status == string(model.Published) && !hasPassed(closesAt) && isUpcoming(opensAt)
}

func ValidateFormSchedule(opensAt, closesAt *time.Time) string {
	if opensAt != nil && closesAt != nil && !opensAt.Before(*closesAt) {
		return "The opening time must be before the closing time"
	}
	return ""
}

func hasPassed(t *time.Time) bool {
	return t != nil && !t.After(time.Now())
}

func isUpcoming(t *time.Time) bool {
	return t != nil && t.After(time.Now())
}
