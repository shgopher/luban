package main

import (
	"fmt"
	"hash/fnv"
	"math/rand"
)

const (
	users  = 1000
	reqs   = 10
	weight = 10 // 新版本权重 10%
	salt   = "order-api-v2"
)

// bucket 把任意字符串哈希到 0..99 的桶，同一个字符串永远同一个桶
func bucket(s string) int {
	h := fnv.New32a()
	h.Write([]byte(s))
	return int(h.Sum32() % 100)
}

func main() {
	rng := rand.New(rand.NewSource(42))

	// 策略 A：每个请求独立随机 10%
	exposedA, mixedA, newReqsA := 0, 0, 0
	for u := 0; u < users; u++ {
		newCnt := 0
		for r := 0; r < reqs; r++ {
			if rng.Float64() < float64(weight)/100 {
				newCnt++
				newReqsA++
			}
		}
		if newCnt > 0 {
			exposedA++
		}
		if newCnt > 0 && newCnt < reqs {
			mixedA++
		}
	}

	// 策略 B：按用户哈希取桶，同一用户永远落在同一侧
	exposedB, newReqsB := 0, 0
	for u := 0; u < users; u++ {
		if bucket(fmt.Sprintf("%s-%d", salt, u)) < weight {
			exposedB++
			newReqsB += reqs
		}
	}

	fmt.Println("| 策略 | 新版本请求占比 | 被卷入新版本的用户 | 同一用户看到两版 | 用户观感 |")
	fmt.Println("|---|---|---|---|---|")
	fmt.Printf("| 按请求随机 | %.1f%% | %d/%d（%.1f%%） | %d（%.1f%%） | 刷新一次换一个版本 |\n",
		float64(newReqsA)/(users*reqs)*100, exposedA, users, float64(exposedA)/users*100,
		mixedA, float64(mixedA)/users*100)
	fmt.Printf("| 按用户哈希 | %.1f%% | %d/%d（%.1f%%） | %d | 每个用户稳定在一个版本 |\n",
		float64(newReqsB)/(users*reqs)*100, exposedB, users, float64(exposedB)/users*100, 0)

	fmt.Printf("\n按请求随机时，一个用户 10 次请求全落旧版的概率 0.9^10 = %.4f\n", pow(0.9, 10))
	fmt.Printf("所以至少命中一次新版的比例 = 1 - 0.9^10 = %.4f，即 %.1f%%\n", 1-pow(0.9, 10), (1-pow(0.9, 10))*100)
}

func pow(b float64, n int) float64 {
	r := 1.0
	for i := 0; i < n; i++ {
		r *= b
	}
	return r
}
