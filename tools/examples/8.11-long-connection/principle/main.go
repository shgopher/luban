package main

import (
	"fmt"
	"math/rand"
)

func main() {
	// 账一：指数退避 + 抖动。base=1000ms，cap=8000ms，固定种子保证两端逐字一致。
	r := rand.New(rand.NewSource(7))
	for attempt := 1; attempt <= 6; attempt++ {
		raw := 1000
		for i := 1; i < attempt; i++ {
			raw *= 2
		}
		if raw > 8000 {
			raw = 8000
		}
		jitter := 0.5 + r.Float64()
		delay := int(float64(raw) * jitter)
		if delay > 8000 {
			delay = 8000
		}
		fmt.Printf("attempt=%d raw=%4dms jitter=%.4f delay=%4dms\n", attempt, raw, jitter, delay)
	}

	// 账二：10 个客户端同时断线，第一次重连落在第 1 秒的个数。
	r2 := rand.New(rand.NewSource(7))
	spread := 0
	for c := 0; c < 10; c++ {
		if int(1000*(0.5+r2.Float64())) < 1000 {
			spread++
		}
	}
	fmt.Printf("固定1s: 第1秒握手=10; 退避+抖动: 第1秒握手=%d\n", spread)

	// 账三：客户端已交付到 4；重连时续传点回退一格，服务端重发 3..8，客户端去重。
	last, have := 4, map[int]bool{}
	for _, seq := range []int{3, 4, 5, 6, 7, 8} {
		if seq <= last {
			fmt.Printf("丢弃重复 seq=%d\n", seq)
			continue
		}
		have[seq] = true
		for have[last+1] {
			last++
			delete(have, last)
			fmt.Printf("交付 seq=%d\n", last)
		}
	}
	fmt.Printf("最后交付=%d 仍在手=%d\n", last, len(have))
}
