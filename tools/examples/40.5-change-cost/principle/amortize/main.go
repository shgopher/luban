package main

// 单独演示摊薄：把固定成本 c 除以批量 B。
// 用 go run amortize.go 单独跑（不要和 main.go 一起 go run，两个 main 会冲突）。
import "fmt"

func main() {
	c := 2000.0
	for _, b := range []int{1, 5, 10} {
		fmt.Printf("B=%d 时每变更摊 %.0f 元\n", b, c/float64(b))
	}
}
