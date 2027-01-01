package helpers

import (
	"strings"
	"unicode/utf8"
)

const (
	minFormPassword      = 4
	maxFormPasswordBytes = 72
)

func ValidateFormPassword(password *string) string {
	if password == nil {
		return ""
	}
	if strings.TrimSpace(*password) == "" || utf8.RuneCountInString(*password) < minFormPassword {
		return "Password must be at least 4 characters"
	}
	if len(*password) > maxFormPasswordBytes {
		return "Password is too long"
	}
	return ""
}
