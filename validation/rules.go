package validation

import (
	"strings"

	"github.com/go-playground/validator/v10"
)

var reservedCodes = map[string]bool{
	"cermuel": true,
	"samuel":  true,
	"api":     true,
	"admin":   true,
	"health":  true,
	"ping":    true,
	"static":  true,
}

func isNotReserved(fl validator.FieldLevel) bool {
	return !reservedCodes[strings.ToLower(fl.Field().String())]
}
