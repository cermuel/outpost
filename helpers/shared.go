package helpers

func MaxImageBytes(limit int) int {
	num := min(limit, 10)
	return num << 20
}
