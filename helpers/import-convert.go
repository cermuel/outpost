package helpers

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	outOfScale     = regexp.MustCompile(`^(\d+)\s*/\s*\d+$`)
	groupedNumber  = regexp.MustCompile(`^-?\d{1,3}(,\d{3})+(\.\d+)?$`)
	maxNpsAnswer   = 10
	choiceDividers = ",;"
)

type cellReader struct {
	order string
	loc   *time.Location
}

func (r cellReader) convert(f csvField, text string) (any, bool) {
	switch f.Type {
	case "number":
		return convertNumber(text)
	case "rating":
		return convertScale(text, 1, ratingScale(f.Scale))
	case "nps":
		return convertScale(text, 0, maxNpsAnswer)
	case "yes_no":
		return convertYesNo(text)
	case "date":
		m, ok := parseMoment(text, r.order, r.loc)
		if !ok {
			return text, false
		}
		return m.at.Format(time.DateOnly), true
	case "time":
		hour, minute, _, _, ok := parseClock(text)
		if !ok {
			return text, false
		}
		return time.Date(0, 1, 1, hour, minute, 0, 0, time.UTC).Format("15:04"), true
	case "single_choice", "dropdown":
		if id := findOption(f.Options, text); id != "" {
			return id, true
		}
		return text, false
	case "multiple_choice":
		return convertChoices(f.Options, text)
	}
	return text, true
}

func convertNumber(text string) (any, bool) {
	plain := text
	if groupedNumber.MatchString(text) {
		plain = strings.ReplaceAll(text, ",", "")
	}
	if !isPlainNumber(plain) {
		return text, false
	}
	return plain, true
}

func isPlainNumber(text string) bool {
	if strings.Trim(text, "0123456789.-") != "" {
		return false
	}
	_, err := strconv.ParseFloat(text, 64)
	return err == nil
}

func convertScale(text string, low, high int) (any, bool) {
	n, ok := scaleNumber(text)
	if !ok || n < low || n > high {
		return text, false
	}
	return n, true
}

func scaleNumber(text string) (int, bool) {
	if m := outOfScale.FindStringSubmatch(text); m != nil {
		text = m[1]
	}
	n, err := strconv.ParseFloat(text, 64)
	if err != nil || n != float64(int(n)) {
		return 0, false
	}
	return int(n), true
}

func convertYesNo(text string) (any, bool) {
	switch strings.ToLower(text) {
	case "yes", "y", "true":
		return "Yes", true
	case "no", "n", "false":
		return "No", true
	}
	return text, false
}

func findOption(options []csvOption, text string) string {
	for _, o := range options {
		if strings.EqualFold(strings.TrimSpace(o.Label), text) || o.ID == text {
			return o.ID
		}
	}
	return ""
}

func convertChoices(options []csvOption, text string) (any, bool) {
	longestFirst := slices.Clone(options)
	slices.SortStableFunc(longestFirst, func(a, b csvOption) int { return cmp.Compare(len(b.Label), len(a.Label)) })

	picked := []string{}
	allKnown := true
	for rest := strings.Trim(text, choiceDividers+" \n"); rest != ""; rest = strings.TrimLeft(rest, choiceDividers+" \n") {
		id, length := leadingOption(longestFirst, rest)
		if id == "" {
			length = strings.IndexAny(rest, choiceDividers)
			if length < 0 {
				length = len(rest)
			}
			id = strings.TrimSpace(rest[:length])
			allKnown = false
		}
		if !slices.Contains(picked, id) {
			picked = append(picked, id)
		}
		rest = rest[length:]
	}
	return picked, allKnown
}

func leadingOption(options []csvOption, text string) (string, int) {
	for _, o := range options {
		label := strings.TrimSpace(o.Label)
		if label == "" || len(text) < len(label) || !strings.EqualFold(text[:len(label)], label) {
			continue
		}
		after := strings.TrimLeft(text[len(label):], " \n")
		if after == "" || strings.ContainsAny(after[:1], choiceDividers) {
			return o.ID, len(label)
		}
	}
	return "", 0
}
