package helpers

import "time"

const maxInsightRange = 366 * 24 * time.Hour

func InsightRange(from *time.Time) (time.Time, time.Time, string) {
	to := time.Now().UTC()
	start := to.AddDate(0, 0, -30)
	if from != nil && from.Before(to) {
		start = from.UTC()
	}
	if to.Sub(start) > maxInsightRange {
		start = to.Add(-maxInsightRange)
	}
	return start, to, InsightUnit(to.Sub(start))
}

func InsightUnit(span time.Duration) string {
	switch {
	case span <= 2*time.Hour:
		return "minute"
	case span <= 48*time.Hour:
		return "hour"
	case span <= 92*24*time.Hour:
		return "day"
	default:
		return "week"
	}
}
