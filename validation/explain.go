package validation

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
)

func Explain(err error) (string, map[string]string) {
	var fieldErrors validator.ValidationErrors
	if errors.As(err, &fieldErrors) {
		details := make(map[string]string, len(fieldErrors))
		for _, fe := range fieldErrors {
			details[fieldPath(fe)] = message(fe)
		}
		return "validation failed", details
	}

	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return "validation failed", map[string]string{typeErr.Field: "has the wrong type"}
	}

	var timeErr *time.ParseError
	if errors.As(err, &timeErr) {
		return "invalid date: use a format like 2026-12-31T23:59:59Z", nil
	}

	if errors.Is(err, io.EOF) {
		return "request body is empty", nil
	}

	return "invalid JSON", nil
}

func fieldPath(fe validator.FieldError) string {
	_, path, found := strings.Cut(fe.Namespace(), ".")
	if !found {
		return fe.Field()
	}
	return path
}
