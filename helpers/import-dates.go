package helpers

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	DayFirst   = "dmy"
	MonthFirst = "mdy"
)

var (
	isoDate     = regexp.MustCompile(`^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})(.*)$`)
	numericDate = regexp.MustCompile(`^(\d{1,2})[-/.](\d{1,2})[-/.](\d{4}|\d{2})(?:([ T,].*))?$`)
	clockTime   = regexp.MustCompile(`(?i)^(\d{1,2}):(\d{2})(?::(\d{2})(?:\.\d+)?)?\s*(am|pm)?\s*(z|(?:gmt|utc)?\s*[+-]\d{1,2}(?::?\d{2})?|[a-z]{2,5})?$`)
	zoneOffset  = regexp.MustCompile(`([+-])(\d{1,2}):?(\d{2})?$`)
)

var namedDateLayouts = []string{"Jan 2, 2006", "January 2, 2006", "2 Jan 2006", "2 January 2006"}

type moment struct {
	at      time.Time
	hasTime bool
}

func parseMoment(text, order string, loc *time.Location) (moment, bool) {
	text = strings.TrimSpace(text)
	if m := isoDate.FindStringSubmatch(text); m != nil {
		return buildMoment(m[1], m[2], m[3], m[4], loc)
	}
	if m := numericDate.FindStringSubmatch(text); m != nil {
		day, month := m[1], m[2]
		if order == MonthFirst {
			day, month = month, day
		}
		year := m[3]
		if len(year) == 2 {
			year = "20" + year
		}
		return buildMoment(year, month, day, m[4], loc)
	}
	return parseNamedDate(text, loc)
}

func parseNamedDate(text string, loc *time.Location) (moment, bool) {
	date, clock := text, ""
	if i := strings.IndexByte(text, ':'); i > 0 {
		if space := strings.LastIndexAny(text[:i], " ,"); space > 0 {
			date, clock = strings.Trim(text[:space], " ,"), text[space:]
		}
	}
	for _, layout := range namedDateLayouts {
		if t, err := time.Parse(layout, date); err == nil {
			return withClock(t.Year(), t.Month(), t.Day(), clock, loc)
		}
	}
	return moment{}, false
}

func buildMoment(year, month, day, clock string, loc *time.Location) (moment, bool) {
	y, _ := strconv.Atoi(year)
	m, _ := strconv.Atoi(month)
	d, _ := strconv.Atoi(day)
	date := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if m < 1 || m > 12 || date.Day() != d || date.Month() != time.Month(m) {
		return moment{}, false
	}
	return withClock(y, time.Month(m), d, clock, loc)
}

func withClock(year int, month time.Month, day int, clock string, loc *time.Location) (moment, bool) {
	clock = strings.TrimSpace(strings.TrimLeft(clock, "T, "))
	if clock == "" {
		return moment{at: time.Date(year, month, day, 0, 0, 0, 0, loc)}, true
	}
	hour, minute, second, zone, ok := parseClock(clock)
	if !ok {
		return moment{}, false
	}
	if fixed := zoneLocation(zone); fixed != nil {
		loc = fixed
	}
	return moment{at: time.Date(year, month, day, hour, minute, second, 0, loc), hasTime: true}, true
}

func parseClock(text string) (hour, minute, second int, zone string, ok bool) {
	m := clockTime.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return 0, 0, 0, "", false
	}
	hour, _ = strconv.Atoi(m[1])
	minute, _ = strconv.Atoi(m[2])
	second, _ = strconv.Atoi(m[3])
	if m[4] != "" {
		if hour < 1 || hour > 12 {
			return 0, 0, 0, "", false
		}
		hour %= 12
		if strings.EqualFold(m[4], "pm") {
			hour += 12
		}
	}
	if hour > 23 || minute > 59 || second > 59 {
		return 0, 0, 0, "", false
	}
	return hour, minute, second, m[5], true
}

func zoneLocation(zone string) *time.Location {
	zone = strings.ToUpper(strings.TrimSpace(zone))
	if zone == "Z" || zone == "GMT" || zone == "UTC" {
		return time.UTC
	}
	m := zoneOffset.FindStringSubmatch(zone)
	if m == nil {
		return nil
	}
	hours, _ := strconv.Atoi(m[2])
	minutes, _ := strconv.Atoi(m[3])
	offset := hours*3600 + minutes*60
	if m[1] == "-" {
		offset = -offset
	}
	return time.FixedZone(zone, offset)
}

func looksLikeDate(text string) (hasTime, ok bool) {
	for _, order := range []string{DayFirst, MonthFirst} {
		if m, parsed := parseMoment(text, order, time.UTC); parsed {
			return m.hasTime, true
		}
	}
	return false, false
}

func DetectDateOrder(values []string) (order string, required bool) {
	dayFirst, monthFirst, found := false, false, false
	for _, v := range values {
		m := numericDate.FindStringSubmatch(strings.TrimSpace(v))
		if m == nil {
			continue
		}
		found = true
		first, _ := strconv.Atoi(m[1])
		second, _ := strconv.Atoi(m[2])
		dayFirst = dayFirst || first > 12
		monthFirst = monthFirst || second > 12
	}
	switch {
	case dayFirst && !monthFirst:
		return DayFirst, false
	case monthFirst && !dayFirst:
		return MonthFirst, false
	}
	return "", found
}
