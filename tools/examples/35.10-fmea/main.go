// 35.10 FMEA 的配套演示：把一张 FMEA 表读进来、打分、排序、查红线、查表单质量。
//
// 三段输出：
//
//	① 按「严重 × 概率」排序的结果，以及排序带来的那个陷阱
//	② 致命项红线：不看概率，只看影响面
//	③ 表单自检：功能点是不是用户视角、故障模式有没有数字、高风险有没有后续规划
//
// 与正文样例同源：fmea-demo.csv 就是正文第五节那张表，fmea-bad.csv 是故意填坏的对照。
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

// 严重程度和故障概率都只分档：绝对概率算不出来，分档足够排序。
var (
	sevScore  = map[string]int{"致命": 5, "高": 4, "中": 3, "低": 2, "无": 1}
	probScore = map[string]int{"高": 3, "中": 2, "低": 1}
)

// 功能点必须是用户视角；出现这些词说明填表的人把部件当成了功能。
var componentWords = []string{
	"mysql", "redis", "memcache", "mc", "kafka", "nginx", "pod", "db",
	"数据库", "缓存", "中间件", "服务器",
}

type row struct {
	fn, mode, impact, sev, reason, prob, have, avoid, fix, plan string
}

func (r row) risk() int { return sevScore[r.sev] * probScore[r.prob] }

func main() {
	csvPath := flag.String("csv", "fmea-demo.csv", "FMEA 表（UTF-8 CSV，11 列，表头见正文）")
	checkOnly := flag.Bool("check", false, "只做表单自检，不排序")
	flag.Parse()

	rows, err := load(*csvPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取 %s 失败：%v\n", *csvPath, err)
		os.Exit(1)
	}

	if *checkOnly {
		runCheck(*csvPath, rows)
		return
	}

	sort.SliceStable(rows, func(i, j int) bool { return rows[i].risk() > rows[j].risk() })

	fmt.Printf("=== ① 按风险程度排序（%d 行）===\n", len(rows))
	for _, r := range rows {
		fmt.Printf("风险 %2d | %s | %s | 严重=%s 概率=%s | 已有=%s -> %s\n",
			r.risk(), r.fn, r.mode, r.sev, r.prob, r.have, r.plan)
	}
	fmt.Println("\n=== ② 致命项红线（影响 ≥ 70% 用户，不看概率）===")
	fatal := 0
	for _, r := range rows {
		if r.sev == "致命" {
			fatal++
			fmt.Printf("红线 | %s | %s | 概率=%s 风险=%d | 措施或书面接受：%s\n",
				r.fn, r.mode, r.prob, r.risk(), r.plan)
		}
	}
	fmt.Printf("\n致命项 %d 条；其中分数低于最高分的 %d 条——这就是只看乘法的盲区。\n",
		fatal, countBelowTop(rows))
}

// countBelowTop 数一下有多少致命项的分数低于全表最高分。
func countBelowTop(rows []row) int {
	top := 0
	for _, r := range rows {
		if r.risk() > top {
			top = r.risk()
		}
	}
	n := 0
	for _, r := range rows {
		if r.sev == "致命" && r.risk() < top {
			n++
		}
	}
	return n
}

func runCheck(path string, rows []row) {
	bad := 0
	for i, r := range rows {
		line := i + 2 // CSV 第 1 行是表头
		report := func(msg string) {
			bad++
			fmt.Printf("第 %d 行：%s\n", line, msg)
		}
		low := strings.ToLower(r.fn)
		for _, w := range componentWords {
			if strings.Contains(low, w) {
				report(fmt.Sprintf("功能点「%s」不是用户视角：部件（%s）不能当功能点，换成登录 / 注册 / 下单", r.fn, w))
				break
			}
		}
		if !hasDigit(r.mode) {
			report(fmt.Sprintf("故障模式「%s」没有数字：写「响应 > 5 秒」「30%% 请求失败」，不写「服务挂了」", r.mode))
		}
		if !strings.Contains(r.impact, "%") && r.impact != "用户无感知" {
			report(fmt.Sprintf("故障影响「%s」没有比例：写「60%% 用户登录缓慢」，不写「大部分用户」", r.impact))
		}
		if _, ok := sevScore[r.sev]; !ok {
			report(fmt.Sprintf("严重程度「%s」不在档位里：致命 / 高 / 中 / 低 / 无", r.sev))
		}
		if _, ok := probScore[r.prob]; !ok {
			report(fmt.Sprintf("故障概率「%s」不在档位里：高 / 中 / 低", r.prob))
		}
		if strings.TrimSpace(r.plan) == "" {
			report("后续规划为空：每条都要写「谁、什么时候、做什么」，接受风险也要写理由")
		}
		if r.risk() >= 8 && strings.TrimSpace(r.have) == "" {
			report("高风险行的「已有措施」为空：没有措施就写「无」，空白等于没分析")
		}
	}
	if bad == 0 {
		fmt.Printf("✓ %s：%d 行全部通过（功能点用户视角、故障模式带数字、影响带比例、档位合法、后续规划非空）\n", path, len(rows))
		return
	}
	fmt.Printf("\n✗ %s：%d 行里发现 %d 处不合格\n", path, len(rows), bad)
	os.Exit(1)
}

func hasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

func load(path string) ([]row, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	rd := csv.NewReader(f)
	rd.FieldsPerRecord = -1
	records, err := rd.ReadAll()
	if err != nil {
		return nil, err
	}
	var rows []row
	for i, rec := range records {
		if i == 0 && len(rec) > 0 && rec[0] == "功能点" {
			continue
		}
		rec = pad(rec, 11)
		rows = append(rows, row{
			fn: rec[0], mode: rec[1], impact: rec[2], sev: rec[3], reason: rec[4],
			prob: rec[5], have: rec[7], avoid: rec[8], fix: rec[9], plan: rec[10],
		})
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("没有数据行")
	}
	return rows, nil
}

func pad(rec []string, n int) []string {
	for len(rec) < n {
		rec = append(rec, "")
	}
	return rec
}
