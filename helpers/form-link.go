package helpers

import (
	"regexp"
	"strconv"
	"strings"
)

const MaxLinkRef = 100

var nonRefChars = regexp.MustCompile(`[^a-z0-9]+`)

func LinkRef(name string) string {
	ref := nonRefChars.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-")
	ref = strings.Trim(ref, "-")
	if len(ref) > MaxLinkRef {
		ref = strings.TrimRight(ref[:MaxLinkRef], "-")
	}
	return ref
}

func NextLinkRef(base string, taken map[string]bool) string {
	if !taken[base] {
		return base
	}
	for i := 2; ; i++ {
		suffix := "-" + strconv.Itoa(i)
		cut := min(len(base), MaxLinkRef-len(suffix))
		ref := base[:cut] + suffix
		if !taken[ref] {
			return ref
		}
	}
}
