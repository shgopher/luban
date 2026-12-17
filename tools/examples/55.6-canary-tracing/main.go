package main

import (
	"fmt"
	"math/rand"
)

// 一次 canary 请求要经过 10 跳。只有每一跳都原样转发染色头并继续按染色路由，
// 这次请求才全程落在 canary；任何一跳丢了标签，后面所有跳都回到 baseline。
var chain = []string{"gateway", "order", "inventory", "payment", "coupon",
	"user", "search", "notify", "risk", "report"}

// run 模拟 n 个已染色的请求走完 10 跳。
// forward 返回 true 表示这一跳把染色头正确带到了下一跳。
// 返回：全程 canary、混部（一段 canary 一段 baseline）、全程 baseline 的请求数。
func run(n int, seed int64, forward func(hop int, rng *rand.Rand) bool) (all, mixed, none int) {
	rng := rand.New(rand.NewSource(seed))
	for i := 0; i < n; i++ {
		canary, sawCanary, sawBaseline := true, false, false
		for hop := range chain {
			if !canary {
				sawBaseline = true
				continue
			}
			sawCanary = true
			if !forward(hop, rng) {
				canary = false // 标签在这一跳丢了，下游全部回 baseline
				sawBaseline = true
			}
		}
		switch {
		case sawCanary && !sawBaseline:
			all++
		case sawCanary && sawBaseline:
			mixed++
		default:
			none++
		}
	}
	return
}

func pct(x, n int) float64 { return float64(x) / float64(n) * 100 }

// fixed 让指定的跳（0 起）确定性丢失，其余跳都成功。
func fixed(drop ...int) func(int, *rand.Rand) bool {
	bad := map[int]bool{}
	for _, h := range drop {
		bad[h] = true
	}
	return func(hop int, _ *rand.Rand) bool { return !bad[hop] }
}

// prob 让每一跳以概率 p 成功转发。
func prob(p float64) func(int, *rand.Rand) bool {
	return func(_ int, rng *rand.Rand) bool { return rng.Float64() < p }
}

func main() {
	const n = 10000

	fmt.Println("① 10 跳链路：每跳的转发成功率决定全链路一致性（n=10000，seed=1）")
	fmt.Printf("   %-28s %10s %8s %10s\n", "scenario", "all-canary", "mixed", "baseline")
	for _, sc := range []struct {
		name string
		f    func(int, *rand.Rand) bool
	}{
		{"A 第4/7/10跳忘记转发", fixed(3, 6, 9)},
		{"B 每跳 99.9% 成功", prob(0.999)},
		{"C 每跳 99% 成功", prob(0.99)},
	} {
		all, mixed, none := run(n, 1, sc.f)
		fmt.Printf("   %-28s %9.1f%% %7.1f%% %9.1f%%\n", sc.name, pct(all, n), pct(mixed, n), pct(none, n))
	}
	fmt.Printf("   理论值：0.999^10 = %.4f（99.0%%）；0.99^10 = %.4f（90.4%%）\n\n", pow(0.999, 10), pow(0.99, 10))

	fmt.Println("② 一条混部请求长什么样（payment 是第 4 跳，它忘了转发）")
	path := ""
	for i, s := range chain {
		mode := "canary"
		if i > 3 {
			mode = "baseline"
		}
		if i == 3 {
			path += fmt.Sprintf("%s(canary, 未转发) → ", s)
			continue
		}
		path += fmt.Sprintf("%s(%s)", s, mode)
		if i != len(chain)-1 {
			path += " → "
		}
	}
	fmt.Println("   " + path + "\n")

	// ③ 伪造头：10000 个外部请求里 1%（每 100 个有 1 个）自带 x-canary: canary-20261217
	fmt.Println("③ 客户端伪造染色头：10000 个外部请求里 1% 自带 x-canary")
	forged := 0
	for i := 0; i < n; i++ {
		if i%100 == 0 {
			forged++
		}
	}
	// 入口清洗（Envoy 的 request_headers_to_remove）：外部带来的 x-canary 先被删掉，
	// 网关再按可信规则重打标，所以伪造头一个也进不了 canary。
	strippedLeak := 0
	// 入口不清洗：伪造头原样透传到下游，每个伪造请求都被当成 canary 请求。
	unstrippedLeak := forged
	fmt.Printf("   伪造请求 %d 个：入口清洗后误入 canary %d 个；不清洗误入 canary %d 个（占全部请求 %.1f%%）\n\n",
		forged, strippedLeak, unstrippedLeak, pct(unstrippedLeak, n))

	// ④ 版本矩阵：3 个服务各自独立 50% 随机切，只有全同才算一次“一致的灰度”
	fmt.Println("④ 3 个服务、各自独立 50% 随机切：10000 次请求的版本组合")
	consistent, mixedCombo := 0, 0
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < n; i++ {
		a, b, c := rng.Float64() < 0.5, rng.Float64() < 0.5, rng.Float64() < 0.5
		if a == b && b == c {
			consistent++
		} else {
			mixedCombo++
		}
	}
	fmt.Printf("   全同（全 v1 或全 v2）%d 次（%.1f%%）；混搭 %d 次（%.1f%%）\n",
		consistent, pct(consistent, n), mixedCombo, pct(mixedCombo, n))
	fmt.Printf("   理论值：全同 = 2×0.5^3 = %.1f%%，混搭 = %.1f%%；改用同一个版本链 ID 后混搭 = 0%%\n",
		2*pow(0.5, 3)*100, (1-2*pow(0.5, 3))*100)
}

func pow(x float64, n int) float64 {
	r := 1.0
	for i := 0; i < n; i++ {
		r *= x
	}
	return r
}