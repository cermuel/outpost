package helpers

import "slices"

func Find[T any](items []T, match func(T) bool) *T {
	i := slices.IndexFunc(items, match)
	if i == -1 {
		return nil
	}
	return &items[i]
}
