package main

import "fmt"

func main() {
	const orders, freight = 10000, 8.0
	claims := []struct {
		name string
		n    int
		each float64
	}{
		{"丢件", 10, 300},
		{"破损", 20, 100 * 0.8},
		{"超时", 20, 5},
	}
	total := 0.0
	for _, c := range claims {
		sub := float64(c.n) * c.each
		total += sub
		fmt.Printf("%s %d 单 × %.0f 元 = %.0f 元\n", c.name, c.n, c.each, sub)
	}
	fwd := orders * freight
	fmt.Printf("合计 %.0f 元；正向运费 8 元/单 × %d 单 = %.0f 元，占 %.1f%%\n",
		total, orders, fwd, 100*total/fwd)
}
