package app

// Split 把整数按正负分成两堆，负数进 left，非负数进 right。
func Split(nums []int) (left, right []int) {
	for _, n := range nums {
		if n < 0 {
			left = append(left, n)
		} else {
			right = append(right, n)
		}
	}
	return
}

// Sum 返回所有整数之和。
func Sum(nums []int) int {
	total := 0
	for _, n := range nums {
		total += n
	}
	return total
}

// Max 返回切片中最大的数，空切片返回 0。
func Max(nums []int) int {
	m := 0
	for _, n := range nums {
		if n > m {
			m = n
		}
	}
	return m
}
