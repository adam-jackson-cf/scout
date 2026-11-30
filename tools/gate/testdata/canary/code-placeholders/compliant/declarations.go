package billing

func now() int64

func Total(values []int) int {
	if len(values) == 0 {
		panic("total of no values")
	}
	sum := 0
	for _, v := range values {
		sum += v
	}
	return sum
}
