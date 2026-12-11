package main

import (
	"fmt"
	"hash/fnv"
	"math"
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
			exposedA++ // 这个用户至少撞上一次新版
		}
		if newCnt > 0 && newCnt < reqs {
			mixedA++ // 这个用户同时见过两个版本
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

	fmt.Printf("按请求随机：请求 %.1f%%，被卷入 %d/%d，跨版本 %d\n",
		float64(newReqsA)/(users*reqs)*100, exposedA, users, mixedA)
	fmt.Printf("按用户哈希：请求 %.1f%%，被卷入 %d/%d，跨版本 %d\n",
		float64(newReqsB)/(users*reqs)*100, exposedB, users, 0)
	fmt.Printf("1-0.9^10 = %.1f%%\n", (1-math.Pow(0.9, 10))*100)
}
