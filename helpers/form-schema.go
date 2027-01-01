package helpers

import (
	"encoding/json"
	"strings"
)

const (
	maxDraftFields   = 500
	maxRatingScale   = 10
	draftShapeErrMsg = "Form content is not valid"
)

type schemaOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type schemaField struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Param   string          `json:"param"`
	Scale   *int            `json:"scale"`
	Options *[]schemaOption `json:"options"`
}

type schemaDoc struct {
	Fields []schemaField `json:"fields"`
}

func ValidateFormDraft(raw json.RawMessage) string {
	_, msg := parseFormSchema(raw)
	return msg
}

func ValidateFormPublish(raw json.RawMessage) string {
	doc, msg := parseFormSchema(raw)
	if msg != "" {
		return msg
	}
	if !hasQuestion(doc.Fields) {
		return "Add at least one question before publishing"
	}
	for _, f := range doc.Fields {
		if isChoiceField(f.Type) && (f.Options == nil || len(*f.Options) == 0) {
			return "Every choice question needs at least one option"
		}
	}
	return validateParams(doc.Fields)
}

func parseFormSchema(raw json.RawMessage) (schemaDoc, string) {
	var doc schemaDoc
	if !IsJSONObject(raw) || json.Unmarshal(raw, &doc) != nil {
		return doc, draftShapeErrMsg
	}
	if len(doc.Fields) > maxDraftFields {
		return doc, "Forms can have up to 500 fields"
	}
	return doc, validateFields(doc.Fields)
}

func validateFields(fields []schemaField) string {
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		id := strings.TrimSpace(f.ID)
		if id == "" || strings.TrimSpace(f.Type) == "" {
			return "Every field needs an id and a type"
		}
		if seen[id] {
			return "Field ids must be unique"
		}
		seen[id] = true
		if msg := validateField(f); msg != "" {
			return msg
		}
	}
	return ""
}

func validateField(f schemaField) string {
	if f.Scale != nil && (*f.Scale < 0 || *f.Scale > maxRatingScale) {
		return "Rating scale must be between 1 and 10"
	}
	if f.Options == nil {
		return ""
	}
	return validateOptions(*f.Options)
}

func validateOptions(options []schemaOption) string {
	seen := make(map[string]bool, len(options))
	for _, o := range options {
		id := strings.TrimSpace(o.ID)
		if id == "" {
			return "Every option needs an id"
		}
		if seen[id] {
			return "Option ids must be unique within a question"
		}
		seen[id] = true
	}
	return ""
}

func isChoiceField(fieldType string) bool {
	switch fieldType {
	case "single_choice", "multiple_choice", "dropdown":
		return true
	}
	return false
}

var displayFieldTypes = map[string]bool{
	"statement":  true,
	"button":     true,
	"media":      true,
	"page_break": true,
}

const NonQuestionTypesSQL = "('statement', 'button', 'media', 'page_break', 'hidden')"

func IsInputField(fieldType string) bool {
	return !displayFieldTypes[fieldType]
}

func hasQuestion(fields []schemaField) bool {
	for _, f := range fields {
		if IsQuestionField(f.Type) {
			return true
		}
	}
	return false
}
