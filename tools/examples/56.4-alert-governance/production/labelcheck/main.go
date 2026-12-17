// CI 元数据门禁：检查规则文件里每条 alert 是否都带 severity / team / runbook 标签。
// 语法简单，故意只做行级扫描：真实项目可换成 yaml.v3 解析，判据一样。
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: labelcheck <rules.yml>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	var alerts []map[string]string
	var cur map[string]string
	inLabels := false
	for _, line := range strings.Split(string(data), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "- alert:") {
			cur = map[string]string{"alert": strings.TrimSpace(strings.TrimPrefix(trim, "- alert:"))}
			alerts = append(alerts, cur)
			inLabels = false
			continue
		}
		if cur == nil {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if trim == "labels:" {
			inLabels = true
			cur["_labels_indent"] = fmt.Sprint(indent)
			continue
		}
		if inLabels {
			if indent <= atoi(cur["_labels_indent"]) || !strings.Contains(trim, ":") {
				inLabels = false
			} else {
				k, v, _ := strings.Cut(trim, ":")
				cur[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}

	fail := 0
	for _, a := range alerts {
		var missing []string
		for _, k := range []string{"severity", "team", "runbook"} {
			if a[k] == "" {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			fmt.Printf("FAIL alert=%s missing=%s\n", a["alert"], strings.Join(missing, ","))
			fail++
		} else {
			fmt.Printf("PASS alert=%s severity=%s team=%s\n", a["alert"], a["severity"], a["team"])
		}
	}
	if fail > 0 {
		fmt.Printf("RESULT: %d/%d alerts failed metadata gate\n", fail, len(alerts))
		os.Exit(1)
	}
	fmt.Printf("RESULT: all %d alerts passed metadata gate\n", len(alerts))
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	return n
}