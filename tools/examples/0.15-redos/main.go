// 0.15 正则的代价：Go 侧的三个对照实验。
//
// 1. 线性：换成交错引擎 RE2 之后，同一条「灾难正则」在长输入上仍是微秒级。
// 2. 不支持的语法：RE2 是子集，(?>)、反向引用、lookbehind 会在编译期被拒绝。
// 3. 超时守卫：给一次「可能跑不完」的匹配套上截止时间，并保证不泄漏 goroutine。
package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

func main() {
	sectionLinear()
	sectionUnsupported()
	sectionGuard()
}

// sectionLinear：同一条 (a+)+$，输入从 28 个 a 涨到 20000 个 a。
func sectionLinear() {
	fmt.Println("== 1. RE2：同一条 (a+)+$，只随长度线性增长 ==")
	rx := regexp.MustCompile(`(a+)+$`)
	for _, n := range []int{28, 200, 2000, 20000} {
		text := strings.Repeat("a", n) + "!" // 结尾的 ! 保证失配，逼出最坏情况
		t0 := time.Now()
		ok := rx.MatchString(text)
		fmt.Printf("  输入 %5d 字符  匹配=%v  耗时=%v\n", n, ok, time.Since(t0))
	}
}

// sectionUnsupported：RE2 不支持回溯引擎的那些「增强语法」。
func sectionUnsupported() {
	fmt.Println("\n== 2. RE2 是子集：这些写法编译期就失败 ==")
	for _, pat := range []string{`(?>a+)+$`, `(a)\1`, `(?<=x)a`, `a*+`} {
		_, err := regexp.Compile(pat)
		status := "编译通过"
		if err != nil {
			status = "拒绝：" + err.Error()
		}
		fmt.Printf("  %-12s -> %s\n", pat, status)
	}
}

// withTimeout 给任何一次「可能跑不完」的计算套一个截止时间。
// err 非空表示「到点还没算完」，调用方按超时处理。
func withTimeout(fn func() bool, d time.Duration) (bool, error) {
	// 缓冲 1：即使超时后主流程已经离开，工作 goroutine 也能把结果写进去再退出，
	// 不会永远阻塞在 send 上——这是「不泄漏」的关键一行。
	done := make(chan bool, 1)
	go func() { done <- fn() }()
	select {
	case ok := <-done:
		return ok, nil
	case <-time.After(d):
		return false, fmt.Errorf("超过 %v 仍未返回，放弃", d)
	}
}

func sectionGuard() {
	fmt.Println("\n== 3. 超时守卫：到点就放弃，且不留下僵住的 goroutine ==")
	rx := regexp.MustCompile(`a+$`)

	// 结局 A：按时返回。
	ok, err := withTimeout(func() bool { return rx.MatchString("aaa") }, 200*time.Millisecond)
	fmt.Printf("  结局 A  正常匹配  结果=%v err=%v\n", ok, err)

	// 结局 B：一次跑不完的匹配（用 sleep 代替，只验证守卫本身）。
	slow := func() bool { time.Sleep(500 * time.Millisecond); return false }
	start := time.Now()
	_, err = withTimeout(slow, 100*time.Millisecond)
	fmt.Printf("  结局 B  守卫 %v 后返回  err=%v\n", time.Since(start).Round(10*time.Millisecond), err)

	// 守卫已经返回，慢任务还在后台跑；它跑完会写进缓冲为 1 的 channel 然后退出。
	time.Sleep(450 * time.Millisecond)
	fmt.Println("  守卫返回 450ms 后：工作 goroutine 已退出，没有阻塞在 send 上")
}
