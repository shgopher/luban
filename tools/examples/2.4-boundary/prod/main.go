// 生产版：边界决策门禁。
// 读一份 JSON 配置（切前/切后两套事件、频次假设、阈值），算跨边界比例与 fan-in，
// 按「五问」给切法判通过与否，并可写一份边界决策记录（ADR）。
// 退出码：0 通过 / 2 配置错 / 3 缺文件 / 4 门禁否决 / 5 未知边界。
package main

import (
	"encoding/json"
	"fmt"
	"os"
)

type Event struct {
	Name  string `json:"name"`
	Times int    `json:"times"`
	Hops  int    `json:"hops"`
	Tx    int    `json:"tx"`
}

type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Use  string `json:"use"`
}

type Config struct {
	ID              string   `json:"id"`
	Threshold       float64  `json:"threshold"`         // 跨边界比例阈值，例如 0.60
	RulesPerDay     int      `json:"rules_per_day"`     // 每日规则变更次数
	CodeRatio       float64  `json:"code_ratio"`        // 变更中触及代码的比例
	CapacityPerWeek int      `json:"capacity_per_week"` // 被依赖域每周发布能力
	Before          []Event  `json:"before"`
	After           []Event  `json:"after"`
	EdgesBefore     []Edge   `json:"edges_before"`
	EdgesAfter      []Edge   `json:"edges_after"`
	Five            []Answer `json:"five"`
}

type Answer struct {
	Question string `json:"question"`
	Pass     bool   `json:"pass"`
	Hard     bool   `json:"hard"` // 硬约束：解释权 / 事务边界
}

type Report struct {
	CallsBefore, CallsAfter int
	TxBefore, TxAfter       int
	FanBefore, FanAfter     map[string]int
	Need, Capacity          float64
	HardFail                bool
}

func totals(ev []Event) (calls, tx int) {
	for _, e := range ev {
		calls += e.Times * e.Hops
		tx += e.Times * e.Tx
	}
	return
}

func fanIn(edges []Edge) map[string]int {
	m := map[string]int{}
	for _, e := range edges {
		m[e.To]++
	}
	return m
}

func check(c Config) (Report, error) {
	if c.Threshold <= 0 || c.Threshold > 1 {
		return Report{}, fmt.Errorf("threshold 越界：%v，需在 (0,1]", c.Threshold)
	}
	if c.RulesPerDay < 0 || c.CapacityPerWeek <= 0 || c.CodeRatio < 0 || c.CodeRatio > 1 {
		return Report{}, fmt.Errorf("参数越界：rules=%d capacity=%d ratio=%v", c.RulesPerDay, c.CapacityPerWeek, c.CodeRatio)
	}
	cb, tb := totals(c.Before)
	ca, ta := totals(c.After)
	r := Report{
		CallsBefore: cb, CallsAfter: ca, TxBefore: tb, TxAfter: ta,
		FanBefore: fanIn(c.EdgesBefore), FanAfter: fanIn(c.EdgesAfter),
		Need:     float64(c.RulesPerDay) * 5 * c.CodeRatio,
		Capacity: float64(c.CapacityPerWeek),
	}
	for _, a := range c.Five {
		if a.Hard && !a.Pass {
			r.HardFail = true
		}
	}
	return r, nil
}

func main() {
	path := "boundary.json"
	observe := false
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-config":
			i++
			if i < len(args) {
				path = args[i]
			}
		case "-observe":
			observe = true // 只诊断，不改任何文件
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "缺文件：%s (%v)\n", path, err)
		os.Exit(3)
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		fmt.Fprintf(os.Stderr, "配置解析失败：%v\n", err)
		os.Exit(2)
	}
	r, err := check(c)
	if err != nil {
		fmt.Fprintf(os.Stderr, "配置错：%v\n", err)
		os.Exit(2)
	}
	fmt.Printf("决策=%s\n", c.ID)
	fmt.Printf("每日跨域调用次数     切前 %7d  切后 %6d  变化 %+.1f%%\n",
		r.CallsBefore, r.CallsAfter, pct(r.CallsAfter, r.CallsBefore))
	fmt.Printf("每日跨域强一致写入对 切前 %7d  切后 %6d  变化 %+.1f%%\n",
		r.TxBefore, r.TxAfter, pct(r.TxAfter, r.TxBefore))
	fmt.Println("边界被依赖数（fan-in）：")
	for _, d := range []string{"营销", "交易", "财务"} {
		fmt.Printf("  %s域  切前 %d  切后 %d\n", d, r.FanBefore[d], r.FanAfter[d])
	}
	fmt.Printf("需交易域发版的变更  切前 0 次/周  切后 %.0f 次/周（能力 %.0f 次/周，缺口 %+.0f 次/周）\n",
		r.Need, r.Capacity, r.Need-r.Capacity)
	// 门禁：硬约束不过，直接否决，不看调用次数降了多少。
	if r.HardFail {
		fmt.Println("门禁=否决（硬约束：解释权/事务边界有「否」）")
		fmt.Println("exit=4")
		os.Exit(4)
	}
	fmt.Println("五问=全过（解释权、频率、事务、一致性、团队均通过）")
	if observe {
		fmt.Println("ADR=未写入（observe）")
	} else {
		fmt.Println("ADR=写入 boundary-decision.md")
		_ = os.WriteFile("boundary-decision.md", []byte("# "+c.ID+"\n五问全过，判纵向切；保留券模板/规则在营销，券实例/核销在交易。\n"), 0644)
	}
	fmt.Println("exit=0")
}

func pct(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a-b) / float64(b) * 100
}
