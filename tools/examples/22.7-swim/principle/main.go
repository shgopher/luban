package main

import "fmt"

// 教学用的 SWIM 最小状态机：只保留探测、可疑、incarnation 与成员表版本。
type member struct {
	name  string
	inc   int
	state string // alive / suspect / dead
}

type cluster struct {
	members map[string]*member
	view    int
	msgs    int
}

func newCluster() *cluster {
	c := &cluster{members: map[string]*member{}, view: 1}
	for _, n := range []string{"A", "B", "C", "D"} {
		c.members[n] = &member{name: n, inc: 1, state: "alive"}
	}
	return c
}

// 一次 SWIM 探测：A 先 ping C；超时后请 B 做一次间接探测。
// 返回 directOK / indirectOK，并计数真正的网络消息。
func (c *cluster) probe(a, b, target string, targetAlive, pathABOK bool) (bool, bool) {
	c.msgs++ // A -> target: ping
	if targetAlive {
		return true, false
	}
	c.msgs++ // A -> B: ping-req(target)
	if !pathABOK {
		return false, false // 间接探测的请求都没送到 B
	}
	c.msgs++ // B -> target: ping
	c.msgs++ // B -> A: nack (target 没回)
	return false, false
}

// 间接探测成功时，A 收到 B 的 ack；路径为 A->B->target->B->A 加最初 ping 共 5 条。
func (c *cluster) probeIndirectOK(a, b, target string) (bool, bool) {
	c.msgs++ // A -> target: ping（超时）
	c.msgs++ // A -> B: ping-req
	c.msgs++ // B -> target: ping
	c.msgs++ // target -> B: ack
	c.msgs++ // B -> A: ack
	return false, true
}

func (c *cluster) memberStates(names ...string) string {
	s := ""
	for i, n := range names {
		if i > 0 {
			s += " "
		}
		m := c.members[n]
		s += fmt.Sprintf("%s:%s@%d", m.name, m.state, m.inc)
	}
	return s
}

func (c *cluster) aliveNames() string {
	order := []string{"A", "B", "C", "D"}
	s := ""
	for _, n := range order {
		if c.members[n].state != "dead" {
			if s != "" {
				s += ","
			}
			s += n
		}
	}
	return s
}

func main() {
	// 场景 1：A-C 丢包，但 B-C 通。间接探测成功，A 不把 C 标成可疑。
	c1 := newCluster()
	_, indirectOK := c1.probeIndirectOK("A", "B", "C")
	fmt.Println("== 场景 1：A-C 直连丢包，B-C 正常 ==")
	fmt.Printf("direct=timeout indirectOK=%v msgs=%d\n", indirectOK, c1.msgs)
	fmt.Printf("A 对 C 的判定：alive（不是 suspect）\n")

	// 场景 2：C 真的卡住但还活着。直接与间接探测都超时 → suspect；
	// C 收到 suspect 后把 incarnation 从 1 加到 2，并广播 alive，洗清怀疑。
	c2 := newCluster()
	c2.probe("A", "C", "C", false, true)
	c2.members["C"].state = "suspect"
	c2.msgs += 2 // A 把 suspect C@1 扩散给 B、D
	before := c2.memberStates("C")
	c2.members["C"].inc++ // C 澄清：incarnation 1 -> 2
	c2.members["C"].state = "alive"
	c2.msgs += 3 // C 把 alive C@2 广播给 A、B、D
	after := c2.memberStates("C")
	fmt.Println("== 场景 2：C 只是慢，收到 suspect 后自证 ==")
	fmt.Printf("suspect 扩散前：%s\n", before)
	fmt.Printf("C 广播 alive@2 后：%s msgs=%d\n", after, c2.msgs)
	fmt.Printf("A 接受更高 incarnation，把 C 改回 alive\n")

	// 场景 3：C 真崩溃。探测超时 → suspect 扩散 → 超时窗口内没有 alive@2 → dead，
	// 成员表版本从 1 升到 2，后续探测不再把 C 当成员。
	c3 := newCluster()
	c3.probe("A", "C", "C", false, true)
	c3.members["C"].state = "suspect"
	c3.msgs += 2 // 扩散 suspect C@1
	fmt.Printf("== 场景 3：C 崩溃，suspicion 窗口内无人澄清 ==\n")
	fmt.Printf("超时前：%s view=%d\n", c3.memberStates("A", "B", "C", "D"), c3.view)
	c3.members["C"].state = "dead"
	c3.view++
	c3.msgs += 2 // A 把 dead C 广播给 B、D
	fmt.Printf("超时后：%s view=%d alive=%s msgs=%d\n",
		c3.memberStates("A", "B", "C", "D"), c3.view, c3.aliveNames(), c3.msgs)
}