package main

import (
	"math/rand"
	"slices"
)

// reservoir：前 k 个先进池，之后第 i 个元素以 k/(i+1) 的概率换掉池里随机一个位置。
// 这样每个位置最终留在池里的概率严格相等，内存只有 O(k)。
func reservoir(rng *rand.Rand, stream []int, k int) []int {
	pool := slices.Clone(stream[:k])
	for i := k; i < len(stream); i++ {
		if j := rng.Intn(i + 1); j < k {
			pool[j] = stream[i]
		}
	}
	return pool
}
