package main

import (
	"fmt"
	"hash/fnv"
)

// bucket 把 userID 稳定映射到 0..99：同一个 userID 每次算出的数都一样。
func bucket(user string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(user))
	return int(h.Sum32() % 100)
}

// sees 回答：当新版本放量到 percent% 时，这个用户看到哪个版本。
func sees(user string, percent int) string {
	if bucket(user) < percent {
		return "v2"
	}
	return "v1"
}

// rolling 模拟 total 个副本按 maxSurge=1 / maxUnavailable=0 逐批替换。
func rolling(total, surge, unavailable int) {
	old, next := total, 0
	fmt.Printf("start   old=%d new=%d total=%d\n", old, next, old+next)
	for old > 0 {
		if old+next < total+surge {
			next++
			fmt.Printf("add     old=%d new=%d total=%d\n", old, next, old+next)
		}
		if old+next > total-unavailable && old > 0 {
			old--
			fmt.Printf("remove  old=%d new=%d total=%d\n", old, next, old+next)
		}
	}
	fmt.Printf("done    old=%d new=%d total=%d\n", old, next, old+next)
}

func main() {
	users := []string{"quinn", "mia", "ken", "victor", "ivan", "erin", "grace", "alice"}
	fmt.Println("== 稳定分桶 ==")
	for _, u := range users {
		fmt.Printf("%-6s bucket=%2d\n", u, bucket(u))
	}
	fmt.Println("== 金丝雀放量（同一用户重复调用，结果不变）==")
	for _, pct := range []int{10, 25, 100} {
		hits, line := 0, ""
		for _, u := range users {
			v := sees(u, pct)
			if v == "v2" {
				hits++
			}
			line += fmt.Sprintf("%s:%s ", u, v)
		}
		fmt.Printf("%3d%%  v2=%d/8  %s\n", pct, hits, line)
	}
	fmt.Println("== 滚动替换 8 个副本 ==")
	rolling(8, 1, 0)
}
