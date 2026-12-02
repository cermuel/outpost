package helpers

import (
	"math/rand/v2"
	"strings"
)

const slugAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

func Slugify(name string, maxLen int) string {
	var b strings.Builder
	lastDash := true

	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}

	s := strings.Trim(b.String(), "-")
	if len(s) > maxLen {
		s = strings.TrimRight(s[:maxLen], "-")
	}

	return s
}

func WithSuffix(base string, maxLen, n int) string {
	suffix := make([]byte, n)
	for i := range suffix {
		suffix[i] = slugAlphabet[rand.IntN(len(slugAlphabet))]
	}

	tail := "-" + string(suffix)
	keep := min(len(base), maxLen-len(tail))

	return strings.TrimRight(base[:keep], "-") + tail
}
