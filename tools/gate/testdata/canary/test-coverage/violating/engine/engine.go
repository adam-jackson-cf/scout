package engine

func Total(xs []int) int {
	sum := 0
	for _, x := range xs {
		sum += x
	}
	return sum
}

func Mean(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	return Total(xs) / len(xs)
}
