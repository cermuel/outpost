package helpers

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/services"
)

type ImportPlan struct {
	schema       json.RawMessage
	columns      []plannedColumn
	submittedAt  *int
	submittedLoc *time.Location
	reader       cellReader
}

type plannedColumn struct {
	index int
	field csvField
}

type ImportedRows struct {
	Rows      []dto.ImportRow
	Undated   int
	Unmatched []dto.UnmatchedColumn
}

func ImportTargets(schema json.RawMessage) []dto.ImportTarget {
	targets := []dto.ImportTarget{}
	for _, f := range importableFields(schema) {
		targets = append(targets, dto.ImportTarget{ID: f.ID, Type: f.Type, Label: f.Label})
	}
	return targets
}

func importableFields(schema json.RawMessage) []csvField {
	var doc csvDoc
	_ = json.Unmarshal(schema, &doc)
	var fields []csvField
	for _, f := range inputFields(doc.Fields) {
		if f.Type != "file" {
			fields = append(fields, f)
		}
	}
	return fields
}

func PlanImport(table ImportTable, schema json.RawMessage, matches []dto.ImportMatch, dates dto.ImportDates) (ImportPlan, string) {
	plan := ImportPlan{schema: schema, submittedAt: dates.SubmittedAtColumn}
	usedColumns, usedFields := map[int]bool{}, map[string]bool{}

	if plan.submittedAt != nil {
		if *plan.submittedAt >= len(table.Header) {
			return plan, "The submitted date points to a column that isn't in the file"
		}
		usedColumns[*plan.submittedAt] = true
	}

	fields := map[string]csvField{}
	for _, f := range importableFields(schema) {
		fields[f.ID] = f
	}
	for _, m := range matches {
		field, exists := fields[m.FieldID]
		switch {
		case m.Column >= len(table.Header):
			return plan, "A question points to a column that isn't in the file"
		case !exists:
			return plan, "A column is matched to a question that can't be imported"
		case usedColumns[m.Column]:
			return plan, "Each column can only be used once"
		case usedFields[m.FieldID]:
			return plan, "Each question can only be matched once"
		}
		usedColumns[m.Column], usedFields[m.FieldID] = true, true
		plan.columns = append(plan.columns, plannedColumn{index: m.Column, field: field})
	}

	loc, err := time.LoadLocation(dates.Timezone)
	if err != nil || dates.Timezone == "Local" {
		return plan, "That timezone isn't valid"
	}
	plan.reader = cellReader{order: dates.DateOrder, loc: loc}
	plan.submittedLoc = loc
	if plan.submittedAt != nil && strings.Contains(strings.ToUpper(table.Header[*plan.submittedAt]), "(UTC)") {
		plan.submittedLoc = time.UTC
	}
	return plan, ""
}

func (p *ImportPlan) ResolveDateOrder(table ImportTable) bool {
	if p.reader.order != "" {
		return true
	}
	var values []string
	if p.submittedAt != nil {
		values = table.Values(*p.submittedAt)
	}
	for _, c := range p.columns {
		if c.field.Type == "date" {
			values = append(values, table.Values(c.index)...)
		}
	}
	order, required := DetectDateOrder(values)
	p.reader.order = order
	return !required
}

func (p ImportPlan) Rows(table ImportTable) (ImportedRows, error) {
	now := time.Now()
	result := ImportedRows{Rows: make([]dto.ImportRow, 0, len(table.Rows)), Unmatched: []dto.UnmatchedColumn{}}
	unmatched := map[int]int{}
	seen := map[string]int{}

	for i, cells := range table.Rows {
		answers := map[string]any{}
		for _, c := range p.columns {
			text := table.Cell(i, c.index)
			if text == "" {
				continue
			}
			value, ok := p.reader.convert(c.field, text)
			if !ok {
				unmatched[c.index]++
			}
			answers[c.field.ID] = value
		}
		raw, err := json.Marshal(answers)
		if err != nil {
			return result, fmt.Errorf("Error building imported answers: %w", err)
		}
		raw = CleanHiddenAnswers(p.schema, raw)

		submittedAt, dated := p.submitted(table, i, now)
		if !dated {
			result.Undated++
		}
		hash := rowHash(cells)
		seen[hash]++
		result.Rows = append(result.Rows, dto.ImportRow{
			Answers:     raw,
			Score:       ScoreAnswers(p.schema, raw),
			SubmittedAt: submittedAt,
			Hash:        hash + "-" + strconv.Itoa(seen[hash]),
		})
	}

	for _, c := range p.columns {
		if count := unmatched[c.index]; count > 0 {
			result.Unmatched = append(result.Unmatched, dto.UnmatchedColumn{Column: c.index, Name: table.Header[c.index], Count: count})
		}
	}
	return result, nil
}

func (p ImportPlan) submitted(table ImportTable, row int, now time.Time) (time.Time, bool) {
	if p.submittedAt == nil {
		return now, false
	}
	m, ok := parseMoment(table.Cell(row, *p.submittedAt), p.reader.order, p.submittedLoc)
	if !ok || m.at.After(now) {
		return now, false
	}
	return m.at, true
}

func rowHash(cells []string) string {
	raw, _ := json.Marshal(cells)
	return services.HashToken(string(raw))
}
