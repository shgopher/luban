// 依赖许可证门禁：按 SPDX 表达式判定 allow / warn / deny。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type dep struct {
	Module  string `json:"module"`
	Version string `json:"version"`
	License string `json:"license"`
}

var allow = map[string]bool{"MIT": true, "Apache-2.0": true, "BSD-2-Clause": true, "BSD-3-Clause": true, "ISC": true}
var warn = map[string]bool{"MPL-2.0": true, "LGPL-2.1-only": true, "LGPL-3.0-only": true}
var deny = map[string]bool{"GPL-2.0-only": true, "GPL-3.0-only": true, "AGPL-3.0-only": true, "SSPL-1.0": true}

func eval(expr string) string {
	orParts := strings.Split(expr, " OR ") // 任一支可接受即可
	for _, orPart := range orParts {
		andParts := strings.Split(orPart, " AND ") // 必须全部可接受
		worst := "ALLOW"
		for _, p := range andParts {
			id := strings.TrimSpace(p)
			switch {
			case deny[id]:
				worst = "DENY"
			case warn[id]:
				if worst != "DENY" {
					worst = "WARN"
				}
			case !allow[id]:
				worst = "DENY"
			}
		}
		if worst == "ALLOW" {
			return "ALLOW"
		}
		if worst == "WARN" {
			return "WARN"
		}
	}
	return "DENY"
}

func main() {
	b, err := os.ReadFile("deps.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "read deps.json:", err)
		os.Exit(2)
	}
	var deps []dep
	if err := json.Unmarshal(b, &deps); err != nil {
		fmt.Fprintln(os.Stderr, "parse deps.json:", err)
		os.Exit(2)
	}
	counts := map[string]int{}
	for _, d := range deps {
		v := eval(d.License)
		counts[v]++
		fmt.Printf("%-8s %-40s %-12s %s\n", v, d.Module, d.Version, d.License)
	}
	fmt.Printf("汇总: ALLOW=%d WARN=%d DENY=%d\n", counts["ALLOW"], counts["WARN"], counts["DENY"])
	if counts["DENY"] > 0 {
		fmt.Println("许可证门禁: FAIL（存在 DENY 依赖，阻断合并）")
		os.Exit(1)
	}
	fmt.Println("许可证门禁: PASS")
}
