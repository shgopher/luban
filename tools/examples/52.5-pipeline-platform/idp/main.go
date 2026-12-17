// 扫描服务目录里的 catalog-info.yaml，按 Golden Path 清单打分。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var goldenPath = []string{"owner", "runbook", "dashboard", "rollout", "oncall"}

func parse(path string) map[string]string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	m := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return m
}

func main() {
	root := "idp/services"
	entries, err := os.ReadDir(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read services:", err)
		os.Exit(1)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	pass, total := 0, 0
	for _, name := range names {
		svc := parse(filepath.Join(root, name, "catalog-info.yaml"))
		if svc == nil {
			fmt.Printf("%-14s FAIL 缺 catalog-info.yaml\n", name)
			total++
			continue
		}
		req := append([]string{}, goldenPath...)
		if svc["tier"] == "core" {
			req = append(req, "slo")
		}
		var missing []string
		for _, k := range req {
			if svc[k] == "" {
				missing = append(missing, k)
			}
		}
		total++
		score := (len(req) - len(missing)) * 100 / len(req)
		if len(missing) == 0 {
			pass++
			fmt.Printf("%-14s PASS %3d%%  owner=%s tier=%s\n", name, score, svc["owner"], svc["tier"])
		} else {
			fmt.Printf("%-14s FAIL %3d%%  缺: %s\n", name, score, strings.Join(missing, ","))
		}
	}
	fmt.Printf("Golden Path 符合率: %d/%d (%.0f%%)\n", pass, total, float64(pass)*100/float64(total))
}
