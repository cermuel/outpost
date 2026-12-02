package validation

import (
	"fmt"
	"reflect"

	"github.com/go-playground/validator/v10"
)

func message(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required", "required_if", "required_with", "required_without":
		return "is required"
	case "email":
		return "must be a valid email address"
	case "http_url":
		return "must be a valid http or https URL"
	case "url":
		return "must be a valid URL"
	case "hexcolor":
		return "must be a hex color like #4F46E5"
	case "alphanum":
		return "must contain only letters and numbers"
	case "uuid":
		return "must be a valid UUID"
	case "oneof":
		return "must be one of: " + fe.Param()
	case "unique":
		return "must not contain duplicates"
	case "excluded_with":
		return "cannot be combined with " + fe.Param()
	case "gt":
		if fe.Param() == "" {
			return "must be in the future"
		}
		return "must be greater than " + fe.Param()
	case "gte":
		return "must be at least " + fe.Param()
	case "lte":
		return "must be at most " + fe.Param()
	case "eqfield":
		return "doesn't match"
	case "notreserved":
		return "is reserved, choose another"
	case "min", "max", "len":
		return sizeMessage(fe)
	}
	return "is invalid"
}

func sizeMessage(fe validator.FieldError) string {
	words := map[string]string{"min": "at least", "max": "at most", "len": "exactly"}
	amount := words[fe.Tag()] + " " + fe.Param()

	switch fe.Kind() {
	case reflect.String:
		return fmt.Sprintf("must be %s characters long", amount)
	case reflect.Slice, reflect.Map, reflect.Array:
		return fmt.Sprintf("must have %s items", amount)
	default:
		return "must be " + amount
	}
}
