// 43.4 原理版：一个进程内的消费组协调者 + 消费者，走完整的「加入—分配—撤销—再分配」。
//
// 不依赖任何中间件，只回答一个问题：同样的成员变动，为什么 Eager 让全组停、
// Cooperative 只停要搬家的那几个分区，差多少「分区·秒」和多少条重放。
//
// 模型里只有三个可调的时间常量，都标了它代表现实里的哪一步：
//
//	revokeSec  交还分区：最后一批位点提交 + OnPartitionsRevoked 回调跑完
//	assignSec  重新加入组 + 协调者算分配 + 拉回第一批消息
//	ratePerSec 每个分区每秒有多少条消息在等着被消费（决定重放多少）
//
// 时间是虚拟的（事件都发生在 x.5 秒），所以每次运行的数字完全一样，可以和正文手算对上。
package main

import (
	"fmt"
	"sort"
	"strings"
)

const (
	partitions  = 6   // 分区数 P
	ratePerSec  = 200 // 每个分区每秒写入 200 条
	revokeSec   = 0.5 // 撤销阶段的耗时
	assignSec   = 1.0 // 重新加入 + 分配 + 拉回第一批的耗时
	stopPerPart = revokeSec + assignSec
	totalSec    = 40.0 // 观察窗口：0~40 秒
)

// member 是一个消费者实例；owned 是它此刻持有的分区。
type member struct {
	id    string
	owned []int32
}

type sim struct {
	eager   bool
	members []*member
	gen     int
	// 累积账本
	stopPS     float64          // 停顿总量，单位「分区·秒」：一个分区停 1 秒 = 1
	replay     int              // 重放的消息条数
	partStop   map[int32]float64 // 每个分区各自停了多少秒
	partReplay map[int32]int     // 每个分区各重放了多少条
	events     []string
}

func newSim(eager bool) *sim {
	return &sim{
		eager:      eager,
		partStop:   map[int32]float64{},
		partReplay: map[int32]int{},
	}
}

func (s *sim) memberByID(id string) *member {
	for _, m := range s.members {
		if m.id == id {
			return m
		}
	}
	return nil
}

// ownerOf 返回分区 p 此刻的主人 ID。
func (s *sim) ownerOf(p int32) string {
	for _, m := range s.members {
		for _, q := range m.owned {
			if q == p {
				return m.id
			}
		}
	}
	return ""
}

// assign 算新分配：先让还活着的成员保住手里已有的分区（粘性），
// 缺口和空出来的分区再按顺序补给别人。这是 CooperativeSticky 的核心行为，
// Eager 也用它算目标，区别在于撤销的范围。
func (s *sim) assign() map[string][]int32 {
	n := len(s.members)
	out := map[string][]int32{}
	limit := map[string]int{}
	base, extra := partitions/n, partitions%n
	for i, m := range s.members {
		limit[m.id] = base
		if i < extra {
			limit[m.id]++
		}
	}
	taken := map[int32]string{}
	for _, m := range s.members { // 第一轮：能留的都留下
		for _, p := range m.owned {
			if len(out[m.id]) < limit[m.id] {
				out[m.id] = append(out[m.id], p)
				taken[p] = m.id
			}
		}
	}
	for p := int32(0); p < partitions; p++ { // 第二轮：把没主的补上
		if taken[p] != "" {
			continue
		}
		for _, m := range s.members {
			if len(out[m.id]) < limit[m.id] {
				out[m.id] = append(out[m.id], p)
				taken[p] = m.id
				break
			}
		}
	}
	for id := range out {
		sort.Slice(out[id], func(i, j int) bool { return out[id][i] < out[id][j] })
	}
	return out
}

// rebalance 在虚拟时刻 t 触发一次再均衡。改成员的动作由调用方先做完。
// count=false 用于初始分配：那时候还没有任何消息被处理，谈不上停顿和重放。
func (s *sim) rebalance(t float64, why string, count bool) {
	s.gen++
	// 距上一次提交过了多久，就有多少条已经处理但没提交——撤销时它们会被重放。
	uncommitted := int((t - float64(int(t))) * ratePerSec)

	next := s.assign()
	var stopped []int32
	for p := int32(0); p < partitions; p++ {
		oldOwner, newOwner := s.ownerOf(p), ownerOfIn(next, p)
		if s.eager || oldOwner != newOwner {
			stopped = append(stopped, p) // Eager：全部都算搬；Cooperative：只有换了主人的
		}
	}

	if !count {
		for _, m := range s.members {
			m.owned = next[m.id]
		}
		var layout []string
		for _, m := range s.members {
			layout = append(layout, fmt.Sprintf("%s→%v", m.id, next[m.id]))
		}
		s.events = append(s.events, fmt.Sprintf(
			"t=%4.1fs gen=%-2d %-24s 首次分配 %s（没有停顿，也没有重放）", t, s.gen, why, strings.Join(layout, " ")))
		return
	}

	for _, p := range stopped {
		s.partStop[p] += stopPerPart
		s.partReplay[p] += uncommitted
	}
	s.stopPS += float64(len(stopped)) * stopPerPart
	s.replay += uncommitted * len(stopped)

	// 落账：按新分配改成员手里的分区
	for _, m := range s.members {
		m.owned = next[m.id]
	}
	s.events = append(s.events, fmt.Sprintf(
		"t=%4.1fs gen=%-2d %-24s 变动分区=%v 停 %.1f 分区·秒 重放 %d 条",
		t, s.gen, why, stopped, float64(len(stopped))*stopPerPart, uncommitted*len(stopped)))
}

func ownerOfIn(assign map[string][]int32, p int32) string {
	for id, ps := range assign {
		for _, q := range ps {
			if q == p {
				return id
			}
		}
	}
	return ""
}

func (s *sim) join(t float64, id string) {
	s.members = append(s.members, &member{id: id})
	sort.Slice(s.members, func(i, j int) bool { return s.members[i].id < s.members[j].id })
	s.rebalance(t, id+" 加入", true)
}

func (s *sim) leave(t float64, id string) {
	for i, m := range s.members {
		if m.id == id {
			s.members = append(s.members[:i], s.members[i+1:]...)
			break
		}
	}
	s.rebalance(t, id+" 离开（崩溃）", true)
}

func (s *sim) layout() string {
	var parts []string
	for _, m := range s.members {
		parts = append(parts, fmt.Sprintf("%s→%v", m.id, m.owned))
	}
	return strings.Join(parts, "  ")
}

// scenario 跑同一串事件，返回这个协议的账本。
// 起点是两个成员已经分好区（第 1 代），之后才发生成员变动——初始分配不算再均衡。
func scenario(eager bool) *sim {
	s := newSim(eager)
	s.members = []*member{{id: "m1"}, {id: "m2"}}
	s.rebalance(0, "m1 m2 初始加入", false)
	s.join(10.5, "m3")  // 发布会：先扩一个成员
	s.leave(20.5, "m2") // 崩溃
	s.join(30.5, "m2'") // 重启换了实例，成员 ID 是新的
	return s
}

func main() {
	fmt.Printf("场景：%d 个分区，2 个成员起步，%0.1f 秒内发生 3 次成员变动\n", partitions, totalSec)
	fmt.Printf("模型：每个分区每秒 %d 条；撤销 %.1fs + 重新分配 %.1fs；位点每秒提交一次\n\n",
		ratePerSec, revokeSec, assignSec)

	eager := scenario(true)
	coop := scenario(false)

	for i, name := range []string{"Eager（Range）", "Cooperative（CooperativeSticky）"} {
		s := eager
		if i == 1 {
			s = coop
		}
		fmt.Printf("=== %s ===\n", name)
		for _, e := range s.events {
			fmt.Println("  " + e)
		}
		fmt.Printf("  最终分配：%s\n\n", s.layout())
	}

	fmt.Println("=== 账本对比 ===")
	fmt.Printf("%-26s %-14s %-14s\n", "指标", "Eager", "Cooperative")
	fmt.Printf("%-26s %-14s %-14s\n", "总停顿（分区·秒）",
		fmt.Sprintf("%.1f", eager.stopPS), fmt.Sprintf("%.1f", coop.stopPS))
	fmt.Printf("%-26s %-14s %-14s\n", "折算成「全组停了多久」",
		fmt.Sprintf("%.1fs", eager.stopPS/float64(partitions)), fmt.Sprintf("%.1fs", coop.stopPS/float64(partitions)))
	fmt.Printf("%-26s %-14s %-14s\n", "分区可用率",
		fmt.Sprintf("%.1f%%", 100*(1-eager.stopPS/(partitions*totalSec))),
		fmt.Sprintf("%.1f%%", 100*(1-coop.stopPS/(partitions*totalSec))))
	fmt.Printf("%-26s %-14d %-14d\n", "重放条数", eager.replay, coop.replay)

	fmt.Println("\n=== 每个分区各自停了多少秒 ===")
	fmt.Printf("%-6s %-10s %-14s\n", "分区", "Eager", "Cooperative")
	for p := int32(0); p < partitions; p++ {
		fmt.Printf("p%-5d %-10.1f %-14.1f\n", p, eager.partStop[p], coop.partStop[p])
	}
}
