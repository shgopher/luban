package main
import (
	"fmt"
	"math"
)

func main() {
	ch := []string{"信息流", "联盟", "搜索", "私域"}
	h := []float64{0, 12, 20, 30} // 4 个触点距首次触达的小时数
	convAt, value := 31.0, 200.0
	var valid []int
	for i, t := range h {
		if convAt-t <= 168 { // 168 小时 = 7 天归因窗口
			valid = append(valid, i)
		}
	}
	for _, m := range []string{"last-click", "first-click", "linear", "time-decay", "position-based"} {
		c := make([]float64, len(ch))
		switch m {
		case "last-click":
			c[valid[len(valid)-1]] = 1
		case "first-click":
			c[valid[0]] = 1
		case "linear":
			for _, i := range valid { c[i] = 1 / float64(len(valid)) }
		case "time-decay":
			sum := 0.0
			for _, i := range valid {
				c[i] = math.Pow(0.5, (convAt-h[i])/48) // 半衰期 48 小时
				sum += c[i]
			}
			for _, i := range valid { c[i] /= sum }
		case "position-based":
			c[valid[0]], c[valid[len(valid)-1]] = 0.4, 0.4
			for _, i := range valid[1 : len(valid)-1] { c[i] = 0.2 / float64(len(valid)-2) }
		}
		fmt.Printf("%-14s", m)
		for i := range ch { fmt.Printf("%8.1f", c[i]*value) }
		fmt.Println()
	}
}