package main

import "fmt"

const (
	epsilonMs = 7.0 // TrueTime 不确定窗口（量级，实际取决于部署）
	raftMs    = 1.0 // 区域内一次 Raft 复制（量级）
)

type arch struct {
	name  string
	clock string
	// commitWait: 提交前必须等的时间；replicaRTT: 复制往返；tsoRTT: 取时间戳往返
	commitWait float64
	replicaRTT float64
	tsoRTT     float64
}

var archs = []arch{
	{"Spanner", "TrueTime", 2 * epsilonMs, raftMs, 0},
	{"TiDB", "中心 TSO", 0, raftMs, 0.2},
	{"CockroachDB", "HLC", 0, raftMs, 0},
	{"Aurora", "无全局时间戳", 0, raftMs / 2, 0}, // 只等存储多数派
}

func main() {
	fmt.Printf("模型：TrueTime ε=%.0fms（提交等待 2ε）、区域复制 %.1fms、TSO 往返 %.1fms\n\n",
		epsilonMs, raftMs, 0.2)
	fmt.Printf("%-14s %-16s %-12s %-14s %s\n", "系统", "时钟", "单区域写", "跨区域写(+50ms)", "故障时")

	for _, a := range archs {
		single := a.commitWait + a.tsoRTT + a.replicaRTT
		cross := single + 50 // 跨区域多一次广域往返（示意）
		fail := "选主 Raft，RPO=0"
		switch a.name {
		case "Spanner":
			fail = "Paxos 选主，RPO=0，靠 TrueTime 防脑裂"
		case "TiDB":
			fail = "PD 调度 + Raft，RPO=0；TSO 需高可用"
		case "CockroachDB":
			fail = "Raft，RPO=0；冲突多时事务重启"
		case "Aurora":
			fail = "存储层 6 副本，跨 AZ 可写；无跨区域强一致"
		}
		fmt.Printf("%-14s %-16s %-12s %-14s %s\n", a.name, a.clock,
			fmt.Sprintf("%.1fms", single), fmt.Sprintf("%.1fms", cross), fail)
	}

	fmt.Println("\n=== ε 对提交延迟的直接影响（Spanner 型）===")
	for _, e := range []float64{1, 4, 7, 10} {
		fmt.Printf("ε=%-4.0fms → 提交等待 %5.1fms，单区域写延迟 %5.1fms\n",
			e, 2*e, 2*e+raftMs)
	}
	fmt.Println("\n（模型只含主要项；真实延迟还受队列、锁冲突、跨分片 2PC 影响）")
}
