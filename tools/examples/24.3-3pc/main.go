// 3PC 状态机的原理版：只模拟消息与超时规则，不访问真实数据库。
// 跑法：go run main.go [partition|normal|veto|2pc]
package main

import (
	"fmt"
	"os"
)

type participant struct {
	name  string
	state string
}

func main() {
	mode := "partition"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	ps := []*participant{{"A", "INIT"}, {"B", "INIT"}, {"C", "INIT"}}
	fmt.Println("模式：" + mode)

	// ① canCommit：只问可行性，不写日志、不持锁。
	veto := mode == "veto"
	for _, p := range ps {
		if veto && p.name == "C" {
			p.state = "ABORTED"
		} else {
			p.state = "CANCOMMIT"
		}
	}
	fmt.Printf("① canCommit：A=%s B=%s C=%s\n", ps[0].state, ps[1].state, ps[2].state)
	if veto {
		fmt.Println("有人回 no → 协调者直接 abort，没有进入持锁阶段")
		return
	}

	// ② preCommit：partition 模式丢掉发给 C 的消息。
	for _, p := range ps {
		if !(mode == "partition" && p.name == "C") {
			p.state = "PRECOMMIT"
		}
	}
	note := ""
	if mode == "partition" {
		note = "（分区下 C 没收到）"
	}
	fmt.Printf("② preCommit：A=%s B=%s C=%s%s\n",
		ps[0].state, ps[1].state, ps[2].state, note)

	// ③ 协调者失联，参与者按各自状态超时。
	fmt.Println("③ 协调者失联，各自超时：")
	for _, p := range ps {
		switch {
		case p.state == "PRECOMMIT" && mode == "2pc":
			p.state = "BLOCKED" // 2PC 没有“自行提交”规则
		case p.state == "PRECOMMIT":
			p.state = "COMMITTED" // 3PC 的赌注
		case p.state == "CANCOMMIT":
			p.state = "ABORTED" // 3PC 认为没人承诺过，回滚安全
		}
		fmt.Printf("   %s: → %s\n", p.name, p.state)
	}
	fmt.Printf("最终：A=%s B=%s C=%s\n", ps[0].state, ps[1].state, ps[2].state)
	if mode == "partition" {
		fmt.Println("← 一半提交、一半回滚：这就是 3PC 的一致性漏洞")
	} else if mode == "2pc" {
		fmt.Println("← 全体 BLOCKED：2PC 牺牲可用性，但没有出现部分提交")
	}
}
