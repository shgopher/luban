package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

type report struct {
	Tests []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"tests"`
}

func load(s string) map[string]string {
	var r report
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		panic(err)
	}
	m := map[string]string{}
	for _, t := range r.Tests {
		m[t.Name] = t.Status
	}
	return m
}

func main() {
	// 上一次 last green 与本次结果；真实项目里从 JUnit 读，这里内嵌便于手算
	base := load(`{"tests":[{"name":"TestPay","status":"failed"},{"name":"TestCoupon","status":"failed"},{"name":"TestLogin","status":"passed"}]}`)
	cur := load(`{"tests":[{"name":"TestPay","status":"failed"},{"name":"TestCoupon","status":"passed"},{"name":"TestLogin","status":"passed"},{"name":"TestCart","status":"failed"}]}`)
	var newFail, still, fixed []string
	for n, st := range cur {
		switch {
		case st == "failed" && base[n] != "failed":
			newFail = append(newFail, n)
		case st == "failed":
			still = append(still, n)
		case base[n] == "failed" && st == "passed":
			fixed = append(fixed, n)
		}
	}
	sort.Strings(newFail)
	sort.Strings(still)
	sort.Strings(fixed)
	fmt.Printf("新增失败 %v / 仍失败 %v / 已修复 %v\n", newFail, still, fixed)
	if len(newFail) > 0 {
		fmt.Println("门禁阻断：exit 1")
		os.Exit(1)
	}
	fmt.Println("门禁放行：exit 0")
}
