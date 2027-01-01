package helpers

import (
	"encoding/json"
	"html"
	"regexp"
	"strconv"
	"strings"
)

const (
	scoreToken      = "score"
	maxEmailSubject = 200
	emptySubject    = "(No subject)"
)

var recallToken = regexp.MustCompile(`\{\{([\w-]+)\}\}`)

type Recall struct {
	fields  map[string]csvField
	answers map[string]any
	score   *float64
}

func NewRecall(schema json.RawMessage, answers map[string]any, score *float64) Recall {
	var doc csvDoc
	_ = json.Unmarshal(schema, &doc)
	fields := make(map[string]csvField, len(doc.Fields))
	for _, f := range doc.Fields {
		fields[f.ID] = f
	}
	return Recall{fields: fields, answers: answers, score: score}
}

func (r Recall) Text(text string) string {
	return recallToken.ReplaceAllStringFunc(text, func(token string) string {
		return r.value(strings.Trim(token, "{}"))
	})
}

func (r Recall) HTML(text string) string {
	return recallToken.ReplaceAllStringFunc(text, func(token string) string {
		value := html.EscapeString(r.value(strings.Trim(token, "{}")))
		return strings.ReplaceAll(value, "\n", "<br>")
	})
}

func (r Recall) Subject(text string) string {
	subject := strings.Join(strings.Fields(r.Text(text)), " ")
	if subject == "" {
		return emptySubject
	}
	return truncateRunes(subject, maxEmailSubject)
}

func (r Recall) value(id string) string {
	if id == scoreToken {
		if r.score == nil {
			return ""
		}
		return strconv.FormatFloat(*r.score, 'f', -1, 64)
	}
	f, ok := r.fields[id]
	if !ok {
		return ""
	}
	return recallAnswer(f, r.answers[id])
}

func recallAnswer(f csvField, value any) string {
	list, ok := value.([]any)
	if !ok {
		if isChoiceField(f.Type) {
			return knownOptionLabel(f, plainAnswer(value))
		}
		return plainAnswer(value)
	}
	var parts []string
	for _, item := range list {
		if text := recallItem(f, item); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, ", ")
}

func recallItem(f csvField, item any) string {
	if file, ok := item.(map[string]any); ok {
		name, _ := file["name"].(string)
		return name
	}
	return knownOptionLabel(f, plainAnswer(item))
}

func knownOptionLabel(f csvField, id string) string {
	for _, o := range f.Options {
		if o.ID == id {
			return o.Label
		}
	}
	return ""
}
