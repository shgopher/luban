package main

import (
	"fmt"
	"strings"
)

// lcg 是线性同余伪随机数（Linear Congruential Generator）：给定同一个种子，
// 每次运行产生同一串 0~1 的小数，保证正文数字可以复现。
func lcg(seed uint64) func() float64 {
	x := seed
	return func() float64 {
		x = x*6364136223846793005 + 1442695040888963407
		return float64(x>>11) / float64(1<<53)
	}
}

func count(b []bool) int {
	n := 0
	for _, v := range b {
		if v {
			n++
		}
	}
	return n
}

func label(b []bool) string {
	var parts []string
	for i, v := range b {
		if v {
			parts = append(parts, fmt.Sprint(i))
		}
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// tiny 对应正文里的 8 台设备手算表：先跑它，读者可以逐行对账。
func tiny() {
	a := make([]bool, 9) // 下标就是设备编号 1..8
	b := make([]bool, 9)
	e := make([]bool, 9)
	for _, id := range []int{1, 2, 3, 4, 5} {
		a[id] = true // 兴趣标签：母婴
	}
	for _, id := range []int{4, 5, 6, 7} {
		b[id] = true // 广告主上传的老客 ID
	}
	for _, id := range []int{5, 7} {
		e[id] = true // 排除包：30 天内已购买
	}
	inter := make([]bool, 9)
	union := make([]bool, 9)
	deliver := make([]bool, 9)
	for i := 1; i <= 8; i++ {
		inter[i] = a[i] && b[i]
		union[i] = a[i] || b[i]
		deliver[i] = union[i] && !e[i]
	}

	fmt.Println("=== 手算例子：8 台设备（正文时间线）===")
	fmt.Printf("标签包 A             = %s（%d 台）\n", label(a), count(a))
	fmt.Printf("上传包 B             = %s（%d 台）\n", label(b), count(b))
	fmt.Printf("交集 A ∩ B           = %s（%d 台）\n", label(inter), count(inter))
	fmt.Printf("并集 A ∪ B           = %s（%d 台）\n", label(union), count(union))
	fmt.Printf("排除包 E             = %s（%d 台）\n", label(e), count(e))
	fmt.Printf("可投放 (A ∪ B) − E   = %s（%d 台）\n", label(deliver), count(deliver))
	fmt.Printf("匹配率 60%% 时可触达  = int(%d × 0.60) = %d 台\n\n",
		count(deliver), int(float64(count(deliver))*0.60))
}

func main() {
	tiny()

	const universe = 1_000_000
	r := lcg(20261122)
	tag := make([]bool, universe)    // 兴趣标签：母婴
	upload := make([]bool, universe) // 广告主上传的 ID 包
	for i := 0; i < universe; i++ {
		if r() < 0.12 {
			tag[i] = true
		}
		if r() < 0.08 {
			upload[i] = true
		}
	}
	exclude := make([]bool, universe) // 排除包：上传包中 30 天内已购买
	for i := 0; i < universe; i++ {
		if upload[i] && r() < 0.25 {
			exclude[i] = true
		}
	}

	tagN, uploadN := count(tag), count(upload)
	interN, unionN, deliverN := 0, 0, 0
	for i := 0; i < universe; i++ {
		if tag[i] && upload[i] {
			interN++
		}
		if tag[i] || upload[i] {
			unionN++
		}
		if (tag[i] || upload[i]) && !exclude[i] {
			deliverN++
		}
	}
	exN := count(exclude)

	fmt.Println("=== 74.2 人群集合运算（仿真，universe = 100 万设备，种子 20261122）===")
	fmt.Printf("兴趣标签包                %7d（%.1f%%）\n", tagN, float64(tagN)/universe*100)
	fmt.Printf("上传 ID 包                 %7d（%.1f%%）\n", uploadN, float64(uploadN)/universe*100)
	fmt.Printf("交集（标签 ∩ 上传）        %7d（%.2f%%）\n", interN, float64(interN)/universe*100)
	fmt.Printf("并集（标签 ∪ 上传）       %7d（%.1f%%）\n", unionN, float64(unionN)/universe*100)
	fmt.Printf("排除包（上传包 × 25%%）     %7d（%.1f%%）\n", exN, float64(exN)/universe*100)
	fmt.Printf("可投放人群（并集 − 排除） %7d（%.1f%%）\n", deliverN, float64(deliverN)/universe*100)
	fmt.Printf("校验：可投放 == 并集 − 排除 → %v\n\n", deliverN == unionN-exN)

	fmt.Println("=== lookalike 扩量（种子 = 交集 9622 人；精度为仿真假设）===")
	type step struct {
		mult      int
		precision float64
	}
	for _, s := range []step{{1, 0.45}, {3, 0.28}, {10, 0.16}, {30, 0.09}, {100, 0.05}} {
		reach := interN * s.mult
		if reach > deliverN {
			reach = deliverN // 扩量不能超过可投放人群
		}
		fmt.Printf("%3d 倍 → 覆盖 %7d 人，精度 %.2f，有效真目标 %7d 人\n",
			s.mult, reach, s.precision, int(float64(reach)*s.precision))
	}

	fmt.Println("\n=== 匹配率：人群包能不能在媒体侧落地（量级以官方文档为准）===")
	for _, m := range []struct {
		id   string
		rate float64
	}{
		{"手机号哈希", 0.55},
		{"OAID / Android", 0.70},
		{"IDFA / iOS（ATT 后）", 0.15},
		{"设备号 + IP 兜底", 0.35},
	} {
		fmt.Printf("%-22s 匹配率 %2.0f%% → 最终可投 %7d 人\n",
			m.id, m.rate*100, int(float64(deliverN)*m.rate))
	}
}