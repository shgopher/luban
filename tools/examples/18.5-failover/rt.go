// 18.5 开篇数字：RTT 均值 50ms 的指数分布，2 万次采样，单次往返超过超时即误判。
// 运行：GO111MODULE=off go run rt.go
package main

import (
	"fmt"
	"math/rand"
)

func main() {
	const trials = 20000
	r := rand.New(rand.NewSource(20261031))
	for _, timeout := range []float64{100, 250} {
		late := 0
		for i := 0; i < trials; i++ {
			if r.ExpFloat64()*50 > timeout {
				late++
			}
		}
		fmt.Printf("超时 %.0fms：%d/%d = %.2f%%\n", timeout, late, trials, 100*float64(late)/trials)
	}
}
