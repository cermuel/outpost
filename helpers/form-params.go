package helpers

import (
	"encoding/json"
	"regexp"
	"strings"
)

const (
	hiddenFieldType = "hidden"
	maxHiddenAnswer = 500
)

var paramPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,49}$`)

func IsQuestionField(fieldType string) bool {
	return IsInputField(fieldType) && fieldType != hiddenFieldType
}

func validateParams(fields []schemaField) string {
	seen := map[string]bool{}
	for _, f := range fields {
		if f.Param == "" {
			if f.Type == hiddenFieldType {
				return "Every hidden field needs a URL parameter name"
			}
			continue
		}
		if !IsInputField(f.Type) || f.Type == "file" {
			return "This type of field can't be filled from the URL"
		}
		if !paramPattern.MatchString(f.Param) {
			return "URL parameter names must start with a letter and use up to 50 letters, numbers, dashes or underscores"
		}
		if isReservedParam(f.Param) {
			return "The URL parameter name \"" + f.Param + "\" is reserved"
		}
		if seen[f.Param] {
			return "Each URL parameter name can only be used once"
		}
		seen[f.Param] = true
	}
	return ""
}

func isReservedParam(name string) bool {
	name = strings.ToLower(name)
	return name == "ref" || strings.HasPrefix(name, "utm_")
}

func CleanHiddenAnswers(schema, answers json.RawMessage) json.RawMessage {
	hidden := hiddenFieldIDs(schema)
	if len(hidden) == 0 {
		return answers
	}
	var all map[string]json.RawMessage
	if json.Unmarshal(answers, &all) != nil {
		return answers
	}
	for _, id := range hidden {
		raw, ok := all[id]
		if !ok {
			continue
		}
		var value string
		if json.Unmarshal(raw, &value) != nil || strings.TrimSpace(value) == "" {
			delete(all, id)
			continue
		}
		all[id], _ = json.Marshal(truncateRunes(value, maxHiddenAnswer))
	}
	cleaned, err := json.Marshal(all)
	if err != nil {
		return answers
	}
	return cleaned
}

func hiddenFieldIDs(schema json.RawMessage) []string {
	var doc schemaFields
	_ = json.Unmarshal(schema, &doc)
	var ids []string
	for _, f := range doc.Fields {
		if f.Type == hiddenFieldType {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}
