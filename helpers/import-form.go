package helpers

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/cermuel/outpost/dto"
)

const (
	maxImportOptions = 200
	maxFormTitle     = 200
	defaultScale     = 5
)

func ImportTitle(title, fileName string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = strings.TrimSpace(strings.TrimSuffix(fileName, filepath.Ext(fileName)))
	}
	return truncateRunes(title, maxFormTitle)
}

func BuildImportForm(table ImportTable, title string, questions []dto.ImportQuestion) (json.RawMessage, []dto.ImportMatch, string) {
	fields := make([]map[string]any, len(questions))
	matches := make([]dto.ImportMatch, len(questions))

	for i, q := range questions {
		if q.Column >= len(table.Header) {
			return nil, nil, "A question points to a column that isn't in the file"
		}
		options, msg := buildOptions(q, table.Values(q.Column))
		if msg != "" {
			return nil, nil, msg
		}
		id := NewPublicId()
		fields[i] = importField(id, q, options, importScale(q.Type, table.Values(q.Column)))
		matches[i] = dto.ImportMatch{Column: q.Column, FieldID: id}
	}

	schema, err := json.Marshal(map[string]any{"title": title, "fields": fields})
	if err != nil {
		return nil, nil, draftShapeErrMsg
	}
	return schema, matches, ValidateFormPublish(schema)
}

func buildOptions(q dto.ImportQuestion, values []string) ([]csvOption, string) {
	options := []csvOption{}
	if !isChoiceField(q.Type) {
		return options, ""
	}
	labels := importOptions(q.Type, values)
	if len(labels) > maxImportOptions {
		return nil, "\"" + q.Label + "\" has too many different answers to be a choice question"
	}
	if len(labels) == 0 {
		return nil, "\"" + q.Label + "\" has no answers to make options from"
	}
	for _, label := range labels {
		options = append(options, csvOption{ID: NewPublicId(), Label: label})
	}
	return options, ""
}

func importScale(fieldType string, values []string) int {
	scale := defaultScale
	if fieldType != "rating" {
		return scale
	}
	for _, v := range values {
		if n, ok := scaleNumber(v); ok && n <= maxRatingScale {
			scale = max(scale, n)
		}
	}
	return scale
}

func importField(id string, q dto.ImportQuestion, options []csvOption, scale int) map[string]any {
	anyDate := map[string]any{"kind": "any", "days": 1, "date": ""}
	return map[string]any{
		"id":          id,
		"type":        q.Type,
		"label":       strings.TrimSpace(q.Label),
		"description": "",
		"required":    q.Required,
		"placeholder": "",
		"options":     options,
		"scale":       scale,
		"lowLabel":    "",
		"highLabel":   "",
		"minDate":     anyDate,
		"maxDate":     anyDate,
		"button":      map[string]any{"label": "Book a call", "icon": "arrow"},
		"href":        "",
		"logic":       nil,
	}
}
