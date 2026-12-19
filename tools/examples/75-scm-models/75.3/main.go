package main

import (
	"fmt"
	"math/rand"
	"sort"
)

func main() {
	const skuN, orderN, zones, waveSize = 100, 500, 6, 8
	const walkMPS, pickSec, setupOrd, setupWav = 1.2, 8.0, 20.0, 30.0

	// Zipf 热度：前 20% 的 SKU 承担约 70% 的拣选行
	r := rand.New(rand.NewSource(2026))
	cum, sum := make([]float64, skuN), 0.0
	for i := range cum {
		sum += 1 / float64(i+1)
		cum[i] = sum
	}
	orders := make([][]int, orderN)
	for i := range orders {
		n, seen := 1+r.Intn(3), map[int]bool{}
		for len(orders[i]) < n {
			k := sort.SearchFloat64s(cum, r.Float64()*sum)
			if !seen[k] {
				seen[k] = true
				orders[i] = append(orders[i], k)
			}
		}
	}

	// 随机库位；ABC 库位（A 类 0-1 区、B 类 2-3 区、C 类 4-5 区）
	randBin, abcBin, rr := make([]int, skuN), make([]int, skuN), rand.New(rand.NewSource(7))
	for i := range randBin {
		randBin[i] = rr.Intn(zones)
		base := 0
		if i >= 50 {
			base = 4
		} else if i >= 20 {
			base = 2
		}
		abcBin[i] = base + i%2
	}

	// 单订单拣选 = 每单走一趟；波次 = waveSize 单合一波、重复 SKU 只拣一次
	run := func(name string, bin []int, wave int, setup float64) {
		var walkDist, lines float64
		for i := 0; i < orderN; i += wave {
			uniq, far := map[int]bool{}, 0.0
			for _, o := range orders[i:min(i+wave, orderN)] {
				for _, s := range o {
					uniq[s] = true
					d := 10 + 25*float64(bin[s]) // 0 区最近 10 m，每往内一区 +25 m
					if d > far {
						far = d
					}
				}
			}
			walkDist += 2 * far
			lines += float64(len(uniq))
		}
		walk := walkDist / orderN / walkMPS
		sec := walk + lines/orderN*pickSec + setup
		fmt.Printf("%-24s 行走 %5.1f m/单  行数 %.1f  秒/单 %5.1f  单/人时 %5.1f  行走占比 %2.0f%%\n",
			name, walkDist/orderN, lines/orderN, sec, 3600/sec, walk/sec*100)
	}
	run("① 随机库位 + 单订单拣选", randBin, 1, setupOrd)
	run("② ABC 库位 + 单订单拣选", abcBin, 1, setupOrd)
	run("③ ABC 库位 + 8 单波次", abcBin, waveSize, setupWav/waveSize)
	run("④ 随机库位 + 8 单波次", randBin, waveSize, setupWav/waveSize)
}
