package helpers

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cermuel/outpost/dto"
)

type csvOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type csvField struct {
	ID      string      `json:"id"`
	Type    string      `json:"type"`
	Label   string      `json:"label"`
	Scale   int         `json:"scale"`
	Options []csvOption `json:"options"`
}

type csvDoc struct {
	Fields []csvField `json:"fields"`
}

func ResponsesCSV(draft json.RawMessage, responses []dto.ResponseSummary) ([]byte, error) {
	var doc csvDoc
	_ = json.Unmarshal(draft, &doc)
	fields := inputFields(doc.Fields)
	answers := decodeAnswers(responses)
	extra := extraAnswerIDs(fields, answers)
	scored := hasScores(responses)

	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&buf)
	w.UseCRLF = true

	if err := w.Write(csvHeader(fields, extra, scored)); err != nil {
		return nil, err
	}
	for i, r := range responses {
		if err := w.Write(csvRow(r, answers[i], fields, extra, scored)); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func inputFields(all []csvField) []csvField {
	var out []csvField
	for _, f := range all {
		if IsInputField(f.Type) {
			out = append(out, f)
		}
	}
	return out
}

func decodeAnswers(responses []dto.ResponseSummary) []map[string]any {
	out := make([]map[string]any, len(responses))
	for i, r := range responses {
		_ = json.Unmarshal(r.Answers, &out[i])
	}
	return out
}

func extraAnswerIDs(fields []csvField, answers []map[string]any) []string {
	known := map[string]bool{}
	for _, f := range fields {
		known[f.ID] = true
	}
	var extra []string
	for _, a := range answers {
		for id := range a {
			if !known[id] {
				known[id] = true
				extra = append(extra, id)
			}
		}
	}
	return extra
}

func csvHeader(fields []csvField, extra []string, scored bool) []string {
	header := []string{"Submitted at"}
	for _, f := range fields {
		label := strings.TrimSpace(f.Label)
		if label == "" {
			label = "Untitled question"
		}
		header = append(header, csvCell(label))
	}
	for _, id := range extra {
		header = append(header, csvCell(id))
	}
	if scored {
		header = append(header, "Score", "Max score")
	}
	return append(header, "Response ID")
}

func csvRow(r dto.ResponseSummary, answers map[string]any, fields []csvField, extra []string, scored bool) []string {
	row := []string{csvTime(r.SubmittedAt)}
	for _, f := range fields {
		row = append(row, csvCell(answerText(&f, answers[f.ID])))
	}
	for _, id := range extra {
		row = append(row, csvCell(answerText(nil, answers[id])))
	}
	if scored {
		row = append(row, csvNumber(r.Score), csvNumber(r.MaxScore))
	}
	return append(row, r.ID.String())
}

func hasScores(responses []dto.ResponseSummary) bool {
	return slices.ContainsFunc(responses, func(r dto.ResponseSummary) bool { return r.Score != nil })
}

func csvNumber(n *float64) string {
	if n == nil {
		return ""
	}
	return strconv.FormatFloat(*n, 'f', -1, 64)
}

func csvTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func csvCell(value string) string {
	if value != "" && strings.ContainsAny(value[:1], "=+-@\t\r") {
		return "'" + value
	}
	return value
}

func answerText(f *csvField, value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		if f != nil && (f.Type == "single_choice" || f.Type == "dropdown") {
			return optionLabel(f, v)
		}
		return v
	case float64:
		return numberText(f, v)
	case bool:
		return strconv.FormatBool(v)
	case []any:
		return listText(f, v)
	case map[string]any:
		if url, ok := v["url"].(string); ok {
			return url
		}
	}
	b, _ := json.Marshal(value)
	return string(b)
}

func numberText(f *csvField, v float64) string {
	n := strconv.FormatFloat(v, 'f', -1, 64)
	if f == nil {
		return n
	}
	switch f.Type {
	case "rating":
		return fmt.Sprintf("%s / %d", n, ratingScale(f.Scale))
	case "nps":
		return n + " / 10"
	}
	return n
}

func listText(f *csvField, items []any) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok && f != nil {
			parts = append(parts, optionLabel(f, s))
			continue
		}
		parts = append(parts, answerText(nil, item))
	}
	return strings.Join(parts, ", ")
}

func optionLabel(f *csvField, id string) string {
	for _, o := range f.Options {
		if o.ID == id && o.Label != "" {
			return o.Label
		}
	}
	return id
}

func ratingScale(scale int) int {
	if scale <= 0 {
		return 5
	}
	return scale
}
