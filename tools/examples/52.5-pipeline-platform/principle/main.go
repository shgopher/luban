package main

// 质量门禁求值器：规则（rules.json）与执行结果（report.json）分离。
// 用法: go run main.go rules.json report.json
// 退出码: 0 放行 / 1 阻断 / 2 配置错误
import (
	"encoding/json"
	"fmt"
	"os"
)

type Rule struct {
	ID     string  `json:"id"`
	Metric string  `json:"metric"`
	Op     string  `json:"op"`
	Value  float64 `json:"value"`
	Level  string  `json:"level"`
}

type RuleFile struct {
	Rules []Rule `json:"rules"`
}

var ops = map[string]func(float64, float64) bool{
	">=": func(v, t float64) bool { return v >= t },
	"<=": func(v, t float64) bool { return v <= t },
	"==": func(v, t float64) bool { return v == t },
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "用法: gate rules.json report.json")
		os.Exit(2)
	}
	rb, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "读规则失败:", err)
		os.Exit(2)
	}
	pb, err := os.ReadFile(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, "读结果失败:", err)
		os.Exit(2)
	}
	var rf RuleFile
	if err := json.Unmarshal(rb, &rf); err != nil {
		fmt.Fprintln(os.Stderr, "规则格式错:", err)
		os.Exit(2)
	}
	var report map[string]float64
	if err := json.Unmarshal(pb, &report); err != nil {
		fmt.Fprintln(os.Stderr, "结果格式错:", err)
		os.Exit(2)
	}

	fails, warns := 0, 0
	for _, r := range rf.Rules {
		op, ok := ops[r.Op]
		if !ok { // 不认识的运算符 = 配置错，不能悄悄放行
			fmt.Printf("CONF %-14s 未知运算符 %s\n", r.ID, r.Op)
			fails++
			continue
		}
		v, reported := report[r.Metric]
		if !reported { // 没上报 = 没检查 = 失败
			fmt.Printf("MISS %-14s 指标 %s 未上报，按失败处理\n", r.ID, r.Metric)
			fails++
			continue
		}
		switch {
		case op(v, r.Value):
			fmt.Printf("PASS %-14s %-6.1f %s %-5.1f\n", r.ID, v, r.Op, r.Value)
		case r.Level == "warn":
			fmt.Printf("WARN %-14s %-6.1f %s %-5.1f （只告警，不阻断）\n", r.ID, v, r.Op, r.Value)
			warns++
		default:
			fmt.Printf("FAIL %-14s %-6.1f %s %-5.1f\n", r.ID, v, r.Op, r.Value)
			fails++
		}
	}
	verdict := "放行"
	if fails > 0 {
		verdict = "门禁阻断"
	}
	fmt.Printf("结果：%d 条失败、%d 条告警 → %s\n", fails, warns, verdict)
	if fails > 0 {
		os.Exit(1)
	}
}
