package main

import (
	"fmt"
	"sort"
)

func main() {
	const slots, steps, stepMs, maxWait = 4, 10, 50, 1
	names := []string{"闭环4用户", "闭环8用户", "开环80/s", "开环160/s"}
	for i, sc := range [][2]int{{4, 0}, {8, 0}, {0, 80}, {0, 160}} {
		var q, flying, lat []int
		errs := 0
		for s := 0; s < steps; s++ {
			n := sc[1] * stepMs / 1000
			if s == 0 {
				n += sc[0]
			}
			for j := 0; j < n; j++ {
				q = append(q, s)
			}
			for _, at := range flying {
				lat = append(lat, s-at)
				if sc[0] > 0 {
					q = append(q, s)
				}
			}
			flying = nil
			for len(q) > 0 && len(flying) < slots {
				at := q[0]
				q = q[1:]
				if s-at > maxWait {
					errs++
				} else {
					flying = append(flying, at)
				}
			}
		}
		sort.Ints(lat)
		fmt.Printf("%-10s 完成 %2d  失败 %2d  P99 %3dms\n", names[i], len(lat), errs, lat[(len(lat)*99-1)/100]*stepMs)
	}
}
