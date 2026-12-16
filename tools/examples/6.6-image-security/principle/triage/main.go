// 原理版：把「分诊三问」写成可跑的判断，输入是一份简化过的 trivy JSON。
// 有补丁吗 → 在运行镜像里吗 → 路径可达吗；三问决定动作，不靠 severity 一个数字。
package main

import (
	"encoding/json"
	"fmt"
	"os"
)

type vuln struct {
	ID        string `json:"id"`
	Severity  string `json:"severity"`
	Fixed     string `json:"fixed"` // 空串 = 无修复版本
	Where     string `json:"where"` // runtime / builder
	Reachable bool   `json:"reachable"`
}

func main() {
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var vs []vuln
	if err := json.Unmarshal(b, &vs); err != nil {
		panic(err)
	}
	high := map[string]bool{"HIGH": true, "CRITICAL": true}
	n := map[string]int{}
	for _, v := range vs {
		d := ""
		switch {
		case v.Where != "runtime":
			d = "BUILDER_先排期"
		case !high[v.Severity]:
			d = "GATE_忽略_按基线修"
		case v.Fixed == "":
			d = "MITIGATE_评估可达性"
		case !v.Reachable:
			d = "SCHEDULE_不可达"
		default:
			d = "FIX_NOW_7天"
		}
		n[d]++
		fmt.Printf("%-16s %-8s %-8s %-5v -> %s\n", v.ID, v.Severity, v.Where, v.Reachable, d)
	}
	fmt.Printf("FIX_NOW=%d SCHEDULE=%d MITIGATE=%d BUILDER=%d GATE_IGNORE=%d\n",
		n["FIX_NOW_7天"], n["SCHEDULE_不可达"], n["MITIGATE_评估可达性"],
		n["BUILDER_先排期"], n["GATE_忽略_按基线修"])
}
