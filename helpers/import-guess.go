package helpers

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/cermuel/outpost/dto"
)

const (
	useField       = "field"
	useSubmittedAt = "submitted_at"
	useSkip        = "skip"

	sampleCount      = 3
	maxSampleLength  = 120
	maxGuessOptions  = 20
	maxOptionLength  = 80
	longAnswerLength = 120
)

var (
	emailCell       = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	urlCell         = regexp.MustCompile(`(?i)^https?://\S+$`)
	phoneCell       = regexp.MustCompile(`^\+?[\d\s().-]{6,20}$`)
	phoneHeader     = regexp.MustCompile(`(?i)phone|mobile|whatsapp|telephone`)
	recommendHeader = regexp.MustCompile(`(?i)recommend|how likely`)
	submittedHeader = regexp.MustCompile(`(?i)^(timestamp|submitted( at| on)?|submission (date|time)|submit date( \(utc\))?|date submitted|completed at|completion time)$`)
	ignoredHeader   = regexp.MustCompile(`(?i)^(#|(response|respondent|submission|network) id|token|score|max score|start time|start date( \(utc\))?|started at)$`)
)

func PreviewImport(table ImportTable, fields []dto.ImportTarget) []dto.ImportColumn {
	columns := make([]dto.ImportColumn, len(table.Header))
	submittedFound := false
	usedFields := map[string]bool{}

	for i, name := range table.Header {
		values := table.Values(i)
		column := dto.ImportColumn{Column: i, Name: name, Samples: samples(values), Use: useSkip, Options: []string{}}

		switch {
		case !submittedFound && submittedHeader.MatchString(name) && allMatch(values, isDateCell):
			column.Use = useSubmittedAt
			submittedFound = true
		case fields != nil:
			matchField(&column, fields, usedFields)
		case !ignoredHeader.MatchString(name):
			guessed := guessType(name, values)
			column.Use, column.Type = useField, &guessed
			if isChoiceField(guessed) {
				column.Options = importOptions(guessed, values)
			}
		}
		columns[i] = column
	}
	return columns
}

func matchField(column *dto.ImportColumn, fields []dto.ImportTarget, used map[string]bool) {
	for _, f := range fields {
		if used[f.ID] || !strings.EqualFold(strings.TrimSpace(f.Label), column.Name) {
			continue
		}
		used[f.ID] = true
		column.Use, column.Type, column.FieldID = useField, &f.Type, &f.ID
		return
	}
}

func PreviewDateOrder(table ImportTable, columns []dto.ImportColumn) (*string, bool) {
	var values []string
	for _, c := range columns {
		if c.Use == useSubmittedAt || (c.Type != nil && *c.Type == "date") {
			values = append(values, table.Values(c.Column)...)
		}
	}
	order, required := DetectDateOrder(values)
	if order == "" {
		return nil, required
	}
	return &order, false
}

func guessType(name string, values []string) string {
	switch {
	case len(values) == 0:
		return "short_text"
	case allMatch(values, emailCell.MatchString):
		return "email"
	case allMatch(values, urlCell.MatchString):
		return "url"
	case phoneHeader.MatchString(name) && allMatch(values, phoneCell.MatchString):
		return "phone"
	case allMatch(values, isYesNoCell):
		return "yes_no"
	case allMatch(values, isDayCell):
		return "date"
	case allMatch(values, isClockCell):
		return "time"
	case recommendHeader.MatchString(name) && allMatch(values, isScale(0, 10)):
		return "nps"
	case allMatch(values, isScale(1, 5)):
		return "rating"
	case allMatch(values, func(v string) bool { _, ok := convertNumber(v); return ok }):
		return "number"
	case looksLikeChoices(values):
		return "multiple_choice"
	case looksLikeOptions(values):
		return "single_choice"
	case slices.ContainsFunc(values, isLongCell):
		return "long_text"
	}
	return "short_text"
}

func allMatch(values []string, check func(string) bool) bool {
	return len(values) > 0 && !slices.ContainsFunc(values, func(v string) bool { return !check(v) })
}

func isDateCell(v string) bool {
	_, ok := looksLikeDate(v)
	return ok
}

func isDayCell(v string) bool {
	hasTime, ok := looksLikeDate(v)
	return ok && !hasTime
}

func isClockCell(v string) bool {
	_, _, _, _, ok := parseClock(v)
	return ok
}

func isYesNoCell(v string) bool {
	_, ok := convertYesNo(v)
	return ok
}

func isLongCell(v string) bool {
	return strings.Contains(v, "\n") || utf8.RuneCountInString(v) > longAnswerLength
}

func isScale(low, high int) func(string) bool {
	return func(v string) bool {
		_, ok := convertScale(v, low, high)
		return ok
	}
}

func looksLikeChoices(values []string) bool {
	if !slices.ContainsFunc(values, func(v string) bool { return strings.ContainsAny(v, choiceDividers) }) {
		return false
	}
	return repeats(splitAll(values))
}

func looksLikeOptions(values []string) bool {
	return repeats(values)
}

func repeats(values []string) bool {
	options := distinct(values)
	return len(options) > 1 && len(options) <= maxGuessOptions && len(values) >= 2*len(options) &&
		!slices.ContainsFunc(options, func(o string) bool { return utf8.RuneCountInString(o) > maxOptionLength })
}

func importOptions(fieldType string, values []string) []string {
	if fieldType == "multiple_choice" {
		values = splitAll(values)
	}
	return distinct(values)
}

func splitAll(values []string) []string {
	divider := ","
	if slices.ContainsFunc(values, func(v string) bool { return strings.Contains(v, ";") }) {
		divider = ";"
	}
	var parts []string
	for _, v := range values {
		for part := range strings.SplitSeq(v, divider) {
			if part = strings.TrimSpace(part); part != "" {
				parts = append(parts, part)
			}
		}
	}
	return parts
}

func distinct(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range values {
		key := strings.ToLower(v)
		if !seen[key] {
			seen[key] = true
			out = append(out, v)
		}
	}
	return out
}

func samples(values []string) []string {
	out := []string{}
	for _, v := range distinct(values[:min(len(values), 50)]) {
		if len(out) == sampleCount {
			break
		}
		out = append(out, truncateRunes(v, maxSampleLength))
	}
	return out
}
