package main

import (
	"fmt"
	"os"
	"strings"
)

type adr struct {
	num, by             int
	title, status, body string
}

func check(a adr, nums map[int]bool) []string {
	var out []string
	valid := map[string]bool{"proposed": true, "accepted": true, "superseded": true, "deprecated": true}
	if !valid[a.status] { out = append(out, "FAIL 状态非法："+a.status) }
	for _, s := range []string{"背景", "决策", "后果", "替代方案"} {
		if strings.Contains(a.body, "## "+s) { continue }
		if s == "替代方案" && a.status == "proposed" { out = append(out, "WARN 缺「替代方案」段") } else { out = append(out, "FAIL 缺「"+s+"」段") }
	}
	if a.status == "superseded" && (a.by == 0 || !nums[a.by]) { out = append(out, "FAIL superseded 但替代编号无效") }
	if a.status != "superseded" && a.by != 0 { out = append(out, "FAIL 非 superseded 却写了替代编号") }
	return out
}

func main() {
	full := "## 背景\nx\n## 决策\nx\n## 后果\nx\n## 替代方案\nx"
	adrs := []adr{
		{1, 0, "消息队列选 Kafka", "accepted", full},
		{2, 0, "缓存改用 Redis Cluster", "accepted", "## 背景\nx\n## 决策\nx\n## 替代方案\nx"},
		{3, 0, "旧网关下线", "superseded", full},
		{4, 0, "数据库分库分表", "accepted", full},
		{4, 0, "重复编号", "proposed", ""},
		{5, 0, "支付网关换供应商", "proposed", "## 背景\nx\n## 决策\nx\n## 后果\nx"},
	}
	nums, seen := map[int]bool{}, map[int]string{}
	for _, a := range adrs { nums[a.num] = true }
	fails, warns := 0, 0
	for _, a := range adrs {
		fs := check(a, nums)
		if prev, dup := seen[a.num]; dup { fs = []string{"FAIL 编号重复（与「" + prev + "」冲突）"} } else { seen[a.num] = a.title }
		if len(fs) == 0 { fmt.Printf("ADR-%03d %s %s ok\n", a.num, a.title, a.status); continue }
		for _, f := range fs {
			fmt.Printf("ADR-%03d %s %s %s\n", a.num, a.title, a.status, f)
			if strings.HasPrefix(f, "FAIL") { fails++ } else { warns++ }
		}
	}
	fmt.Printf("\n汇总：%d 篇，FAIL %d，WARN %d\n", len(adrs), fails, warns)
	if fails > 0 {
		fmt.Println("结论：ADR 索引不可发布；先修 FAIL，再合并")
		os.Exit(1)
	}
}
