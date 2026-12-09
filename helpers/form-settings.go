package helpers

import (
	"encoding/json"
	"net/mail"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/cermuel/outpost/model"
)

const (
	MaxResponseLimit   = 1_000_000
	maxClosedMessage   = 500
	maxNotifyEmails    = 5
	settingsTypeErrMsg = "Settings have a value of the wrong type"
)

var retentionDays = []int{30, 90, 180, 365}

func ParseFormSettings(raw json.RawMessage) model.FormSettings {
	var s model.FormSettings
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

func ValidateFormSettings(raw json.RawMessage) string {
	var s model.FormSettings
	if err := json.Unmarshal(raw, &s); err != nil {
		return settingsTypeErrMsg
	}
	if s.ResponseLimit != nil && (*s.ResponseLimit < 1 || *s.ResponseLimit > MaxResponseLimit) {
		return "Response limit must be between 1 and 1,000,000"
	}
	if utf8.RuneCountInString(s.ClosedMessage) > maxClosedMessage {
		return "Closed message must be 500 characters or less"
	}
	if s.RetentionDays != nil && !slices.Contains(retentionDays, *s.RetentionDays) {
		return "Retention must be 30, 90, 180 or 365 days"
	}
	return validateNotifyEmails(s.NotifyEmails)
}

func validateNotifyEmails(emails []string) string {
	if len(emails) > maxNotifyEmails {
		return "You can notify up to 5 email addresses"
	}
	for _, e := range emails {
		addr, err := mail.ParseAddress(strings.TrimSpace(e))
		if err != nil || addr.Address != strings.TrimSpace(e) {
			return "Notify emails must be valid email addresses"
		}
	}
	return ""
}
