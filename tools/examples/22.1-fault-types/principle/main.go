// 22.1 原理版：同一组输入（id=7、真值 v=1、f=1）跑出四笔可手算的账。
package main

import "fmt"

type inbox struct {
	seen   map[int]bool
	writes int
	value  string
}

func (b *inbox) accept(id int, v string) bool {
	if b.seen[id] {
		return false
	}
	b.seen[id] = true
	b.writes++
	b.value = v
	return true
}

func main() {
	fmt.Println("=== 账 1：崩溃模型多数派 n / q / 2q>n / 可不相交 ===")
	for n := 3; n <= 7; n++ {
		q := n/2 + 1
		fmt.Printf("n=%d q=%d 2q>n=%v 可不相交=%v\n", n, q, 2*q > n, 2*q <= n)
	}
	fmt.Println("\n=== 账 2：拜占庭模型 f / n=3f+1 / q=2f+1 / 交集下界 ===")
	for f := 0; f <= 3; f++ {
		n, q := 3*f+1, 2*f+1
		fmt.Printf("f=%d n=%d q=%d 交集下界=%d\n", f, n, q, 2*q-n)
	}
	fmt.Println("反例：n=4 f=1 若 q=2 → {1,2} 与 {3,4} 不相交，可各说一套")

	fmt.Println("\n=== 账 3：五类故障下 id=7 的写入次数 ===")
	cases := []struct {
		name  string
		trace string
		late  bool
		ok    bool
		value string
	}{
		{"崩溃-停止", "无回复→v=1", false, true, "v=1"},
		{"崩溃-恢复", "无回复→v=1→v=1", false, true, "v=1"},
		{"遗漏", "无回复→无回复→v=1", false, true, "v=1"},
		{"时序", "迟到v=1→v=1", true, true, "v=1"},
		{"拜占庭(单节点)", "v=2", false, true, "v=2"},
	}
	for _, c := range cases {
		b := inbox{seen: map[int]bool{}, value: "-"}
		if c.late {
			b.accept(7, c.value) // 迟到的请求仍在服务端落库
		}
		if c.ok {
			b.accept(7, c.value) // 重试/重复投递按 id 去重
		}
		fmt.Printf("%-16s %-22s 去重后写=%d 最终值=%s\n", c.name, c.trace, b.writes, b.value)
	}

	fmt.Println("\n=== 账 4：拜占庭节点说谎，单点读 vs 多数读 ===")
	votes := []string{"v=1", "v=1", "v=2"}
	fmt.Printf("单点读 C = %s（被骗）；三点读 %v → v=1（2/3），拒绝 v=2\n", votes[2], votes)
	fmt.Println("n=3 q=2 也相交，但 f=1 的叛徒能两边说不同的话 → 需 n=3f+1=4、q=2f+1=3")
}
