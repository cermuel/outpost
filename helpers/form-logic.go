package helpers

import (
	"math"
	"strconv"
	"strings"
)

type logicCondition struct {
	FieldID  string `json:"fieldId"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

type fieldLogic struct {
	Match      string           `json:"match"`
	Conditions []logicCondition `json:"conditions"`
}

type logicField struct {
	ID    string      `json:"id"`
	Type  string      `json:"type"`
	Logic *fieldLogic `json:"logic"`
}

func visibleFieldIDs(fields []logicField, answers map[string]any) map[string]bool {
	types := make(map[string]string, len(fields))
	for _, f := range fields {
		types[f.ID] = f.Type
	}
	shown := make(map[string]bool, len(fields))
	for _, f := range fields {
		if logicAllows(f.Logic, types, answers, shown) {
			shown[f.ID] = true
		}
	}
	return shown
}

func logicAllows(logic *fieldLogic, types map[string]string, answers map[string]any, shown map[string]bool) bool {
	if logic == nil {
		return true
	}
	checked, matched := 0, 0
	for _, c := range logic.Conditions {
		fieldType, exists := types[c.FieldID]
		if !exists {
			continue
		}
		var value any
		if shown[c.FieldID] {
			value = answers[c.FieldID]
		}
		checked++
		if conditionMatches(c, fieldType, value) {
			matched++
		}
	}
	if checked == 0 {
		return true
	}
	if logic.Match == "all" {
		return matched == checked
	}
	return matched > 0
}

func conditionMatches(c logicCondition, fieldType string, value any) bool {
	empty := isEmptyAnswer(value)
	switch c.Operator {
	case "answered":
		return !empty
	case "empty":
		return empty
	}
	if empty {
		return c.Operator == "is_not" || c.Operator == "not_contains" || c.Operator == "excludes"
	}
	if isNumberField(fieldType) {
		return numberMatches(c, value)
	}
	if list, ok := value.([]any); ok {
		return listContains(list, c.Value) == (c.Operator == "includes")
	}
	return textMatches(c, value)
}

func isEmptyAnswer(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	}
	return false
}

func isNumberField(fieldType string) bool {
	return fieldType == "number" || fieldType == "rating" || fieldType == "nps"
}

func numberMatches(c logicCondition, value any) bool {
	a, b := toNumber(plainAnswer(value)), toNumber(c.Value)
	switch c.Operator {
	case "gt":
		return a > b
	case "lt":
		return a < b
	case "is":
		return a == b
	}
	return a != b
}

func toNumber(text string) float64 {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	n, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return math.NaN()
	}
	return n
}

func listContains(list []any, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func textMatches(c logicCondition, value any) bool {
	a := strings.ToLower(strings.TrimSpace(plainAnswer(value)))
	b := strings.ToLower(strings.TrimSpace(c.Value))
	switch c.Operator {
	case "is":
		return a == b
	case "is_not":
		return a != b
	case "contains":
		return strings.Contains(a, b)
	case "not_contains":
		return !strings.Contains(a, b)
	case "before":
		return a < b
	case "after":
		return a > b
	}
	return true
}

func plainAnswer(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}
