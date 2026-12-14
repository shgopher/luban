package main

import (
	"fmt"
	"math/rand"
)

// ver[i] 是第 i 个副本已收到的最新写序号；q 是在途复制消息。
func run(mode string, seed int64) (ryw, mr int) {
	rng, ver, q := rand.New(rand.NewSource(seed)), [3]int{}, [][2]int{}
	token, seen := 0, 0
	for w := 1; w <= 400; w++ {
		ver[0] = w // 客户端写 0 号副本（leader）
		q = append(q, [2]int{1, w}, [2]int{2, w})
		var left [][2]int // 每条在途消息每步 1/4 概率落地
		for _, m := range q {
			if rng.Intn(4) == 0 && m[1] > ver[m[0]] {
				ver[m[0]] = m[1]
			} else {
				left = append(left, m)
			}
		}
		q = left
		r := rng.Intn(3) // random：随便挑一个副本
		if mode == "sticky" {
			r = 1 // sticky：固定读 1 号副本
		} else if mode == "token" {
			for r = 0; r < 3 && ver[r] < token; r++ {
			}
			if r == 3 {
				r = 0 // 都没追上，回 leader
			}
		}
		got := ver[r]
		if got < w {
			ryw++ // 读不到自己的写
		}
		if got < seen {
			mr++ // 比之前读到的还旧
		}
		if got > seen {
			seen = got
		}
		if got > token {
			token = got
		}
		if w > token {
			token = w // 写自己也进令牌
		}
	}
	return
}

func main() {
	for _, mode := range []string{"random", "sticky", "token"} {
		ryw, mr := 0, 0
		for s := int64(1); s <= 50; s++ {
			a, b := run(mode, s)
			ryw, mr = ryw+a, mr+b
		}
		fmt.Printf("%-8s 写后读不到 %5.2f%%  读版本倒退 %5.2f%%\n",
			mode, float64(ryw)*100/20000, float64(mr)*100/20000)
	}
}
