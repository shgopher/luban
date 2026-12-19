// 66.2 业务通知漏斗模型：事件 16600 条、5000 个用户，连续走「去重 → 频控/免打扰 → 通道选择 → 降级」。
// 合成数据与模型假设，不是厂商 SLA。go run main.go
package main

import (
	"fmt"
	"math/rand"
)

type event struct {
	uid  int
	kind int    // 0=transactional 1=system 2=marketing
	key  string // 业务去重键
}

func main() {
	rng := rand.New(rand.NewSource(42))
	const users, total = 5000, 16600
	weights := []float64{0.15, 0.45, 0.40}

	events := make([]event, 0, total)
	for i := 0; i < total; i++ {
		uid := rng.Intn(users)
		kind := weighted(rng, weights)
		key := fmt.Sprintf("evt-%d", i)
		if rng.Float64() < 0.10 {
			key = fmt.Sprintf("evt-%d", i/10)
		}
		events = append(events, event{uid, kind, key})
	}

	// 1) 业务键去重：重试/重放只算一次
	seen := map[string]bool{}
	dedup := make([]event, 0, total)
	for _, e := range events {
		if seen[e.key] {
			continue
		}
		seen[e.key] = true
		dedup = append(dedup, e)
	}
	dupHit := total - len(dedup)

	// 2) 频控（营销每用户每日 2 条）+ 免打扰（营销 25% 在夜间延后，系统 10% 静默）
	capCount := map[int]int{}
	out := make([]event, 0, len(dedup))
	quietMarketing, quietSystem := 0, 0
	for _, e := range dedup {
		switch e.kind {
		case 2:
			if rng.Float64() < 0.25 {
				quietMarketing++
				continue
			}
			if capCount[e.uid] >= 2 {
				continue
			}
			capCount[e.uid]++
		case 1:
			if rng.Float64() < 0.10 {
				quietSystem++
				continue
			}
		}
		out = append(out, e)
	}

	// 3) 通道选择 + 降级：营销只走站内信；事务 push 永久失效 5% 转短信
	permFail, sms, delivered := 0, 0, 0
	for _, e := range out {
		if e.kind == 2 {
			delivered++
			continue
		}
		if rng.Float64() < 0.05 {
			permFail++
			if e.kind == 0 {
				sms++
				delivered++
			}
			continue
		}
		delivered++
	}

	fmt.Printf("事件 %d → 去重命中 %d → 频控/免打扰后 %d\n", total, dupHit, len(out))
	fmt.Printf("夜间：营销延后 %d，系统静默 %d\n", quietMarketing, quietSystem)
	fmt.Printf("push 永久失效 %d，事务转短信 %d 条，模型送达 %d（%.2f%%）\n",
		permFail, sms, delivered, float64(delivered)/float64(len(out))*100)
	fmt.Printf("短信成本（0.04 元/条）≈ %.2f 元\n", float64(sms)*0.04)
}

// weighted 按权重抽一个类型（0/1/2）。
func weighted(rng *rand.Rand, w []float64) int {
	r := rng.Float64()
	sum := 0.0
	for i, x := range w {
		sum += x
		if r < sum {
			return i
		}
	}
	return len(w) - 1
}