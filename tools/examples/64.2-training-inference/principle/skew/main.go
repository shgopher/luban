// 原理版三：训练/服务偏斜（train-serving skew）。
// 同一条原始记录，离线训练用「均值 30」补缺失年龄，线上服务误用了 0 补；
// 模型 score = 0.03*age + 0.02*clicks，score >= 0.9 判为「会退订」。
package main

import "fmt"

type record struct {
	user   string
	age    int // 0 表示年龄缺失
	clicks int
}

var records = []record{
	{"u1", 25, 10},
	{"u2", 0, 10},
	{"u3", 31, 20},
	{"u4", 0, 5},
	{"u5", 40, 2},
}

func score(age, clicks int) float64 { return 0.03*float64(age) + 0.02*float64(clicks) }

func main() {
	fmt.Println("=== 同一批请求、两条预处理：离线补均值 30 vs 线上误补 0 ===")
	fmt.Printf("%-4s %-4s %-6s %-12s %-12s %-6s %s\n", "user", "age", "clicks", "offline", "online", "skew?", "label变化")
	mismatch := 0
	for _, r := range records {
		offAge, onAge := r.age, r.age
		if r.age == 0 {
			offAge = 30 // 离线：用训练集均值填充
			onAge = 0   // 线上 bug：漏了填充，直接用 0
		}
		off := score(offAge, r.clicks)
		on := score(onAge, r.clicks)
		offLabel := off >= 0.9
		onLabel := on >= 0.9
		bad := offLabel != onLabel
		if bad {
			mismatch++
		}
		fmt.Printf("%-4s %-4d %-6d %-12.2f %-12.2f %-6v %v → %v\n",
			r.user, r.age, r.clicks, off, on, bad, offLabel, onLabel)
	}
	fmt.Printf("\n5 条请求中 %d 条判定翻转（%.0f%%）：离线看模型没问题，线上已经悄悄换了个模型。\n",
		mismatch, float64(mismatch)/5*100)
}