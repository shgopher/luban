// Package main 用纯 Go 演示 Basic Paxos 的两个不变量：
// 1) 阶段 1 必须继承最高编号的已接受值；2) 两个 proposer 交替抢编号可以选不出值。
package main

import "fmt"

type acceptor struct {
	name     string
	promised int // 承诺过的最大编号
	an       int // 已接受提案的编号；0 表示还没接受过
	av       string
}

func (a *acceptor) prepare(n int) (bool, int, string) {
	if n <= a.promised {
		return false, 0, ""
	}
	a.promised = n
	return true, a.an, a.av
}

func (a *acceptor) accept(n int, v string) bool {
	if n < a.promised { // n == promised 也必须能接受
		return false
	}
	a.promised = n
	a.an, a.av = n, v
	return true
}

func majority(n int) int { return n/2 + 1 }

func fresh() []*acceptor {
	return []*acceptor{{name: "A1"}, {name: "A2"}, {name: "A3"}}
}

// phase1 返回：是否拿到多数派承诺、最高已接受编号及其值、承诺票数。
func phase1(as []*acceptor, n int) (bool, int, string, int) {
	bestN, bestV, promises := 0, "", 0
	for _, a := range as {
		if ok, an, av := a.prepare(n); ok {
			promises++
			if an > bestN {
				bestN, bestV = an, av
			}
		}
	}
	return promises >= majority(len(as)), bestN, bestV, promises
}

func phase2(as []*acceptor, n int, v string) (bool, int) {
	accepted := 0
	for _, a := range as {
		if a.accept(n, v) {
			accepted++
		}
	}
	return accepted >= majority(len(as)), accepted
}

func propose(as []*acceptor, n int, want string) (bool, string) {
	ok, an, inherited, promises := phase1(as, n)
	if !ok {
		fmt.Printf("  n=%d 提案 %q：阶段1 只拿到 %d/3 承诺 → 放弃\n", n, want, promises)
		return false, ""
	}
	actual := want
	if an > 0 {
		actual = inherited // 继承已接受的最高编号提案值
	}
	ok2, accepted := phase2(as, n, actual)
	fmt.Printf("  n=%d 原提案=%q 继承(an=%d,av=%q)→实提=%q 承诺=%d/3 接受=%d/3 chosen=%v\n",
		n, want, an, inherited, actual, promises, accepted, ok2)
	return ok2, actual
}

func duel(as []*acceptor) {
	steps := []struct {
		who, kind string
		n         int
		v         string
	}{
		{"P1", "prepare", 2, ""},
		{"P2", "prepare", 3, ""},
		{"P1", "accept", 2, "X"},
		{"P1", "prepare", 4, ""},
		{"P2", "accept", 3, "Y"},
		{"P2", "prepare", 5, ""},
		{"P1", "accept", 4, "X"},
	}
	for _, s := range steps {
		if s.kind == "prepare" {
			_, an, av, p := phase1(as, s.n)
			fmt.Printf("  %s prepare n=%d → 承诺 %d/3（继承 an=%d av=%q）\n", s.who, s.n, p, an, av)
			continue
		}
		ok, acc := phase2(as, s.n, s.v)
		fmt.Printf("  %s accept  n=%d v=%q → 接受 %d/3 chosen=%v\n", s.who, s.n, s.v, acc, ok)
	}
}

func main() {
	fmt.Println("场景 1：第一次提案，3 个 acceptor 中 2 个同意即选定")
	as := fresh()
	propose(as, 1, "A")
	fmt.Println()

	fmt.Println("场景 2：另一个 proposer 想改值（n=2 v=B），阶段 1 会强制继承 A")
	propose(as, 2, "B")
	fmt.Println()

	fmt.Println("场景 3：两个 proposer 交替抢编号，安全性没破但选不出值")
	duel(fresh())
}
