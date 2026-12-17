// 59.1 DORA 四指标 · 原理版：从「提交时间线 + 部署记录」算出五个数。
// 输入：testdata/commits.tsv（sha、提交时间）与 testdata/deploys.jsonl（一行一次部署）。
// 跑法：go run ./principle
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

type deploy struct {
	TS          string  `json:"ts"`
	SHA         string  `json:"sha"`
	Status      string  `json:"status"`
	Planned     bool    `json:"planned"`
	RecoveredAt *string `json:"recovered_at"`
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

// pct 返回样本的 p 分位数：先排序，再在相邻两个数之间按位置线性插值。
// p=0.5 就是中位数——所以中位数和 P85 共用这一个函数。
func pct(xs []float64, p float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	k := float64(len(s)-1) * p
	lo := int(k)
	hi := min(lo+1, len(s)-1)
	return s[lo] + (s[hi]-s[lo])*(k-float64(lo))
}

func scan(path string, fn func(string)) {
	raw, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	for _, ln := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		fn(ln)
	}
}

func main() {
	var commits []time.Time
	order := map[string]int{} // sha → 第几个提交
	scan("testdata/commits.tsv", func(ln string) {
		f := strings.Split(ln, "\t")
		order[f[0]] = len(commits)
		commits = append(commits, at(f[1]))
	})
	var deploys []deploy
	scan("testdata/deploys.jsonl", func(ln string) {
		var d deploy
		if err := json.Unmarshal([]byte(ln), &d); err != nil {
			panic(err)
		}
		deploys = append(deploys, d)
	})
	sort.Slice(deploys, func(i, j int) bool { return deploys[i].TS < deploys[j].TS })

	start, end := at(deploys[0].TS), at(deploys[len(deploys)-1].TS)
	weeks := end.Sub(start).Hours() / 24 / 7

	// 前置时间：每个带新提交的计划内部署算一批，从「批内第一个提交」算到部署完成
	var lead, recover []float64
	prev := -1
	planned, failed, rework := 0, 0, 0
	for _, d := range deploys {
		if !d.Planned {
			rework++
		} else {
			planned++
			i := order[d.SHA]
			if prev+1 <= i { // 这一批有新提交才有样本；同 sha 重发跳过
				lead = append(lead, at(d.TS).Sub(commits[prev+1]).Hours())
			}
			prev = max(prev, i)
		}
		if d.Status == "failed" {
			failed++
			if d.RecoveredAt != nil {
				recover = append(recover, at(*d.RecoveredAt).Sub(at(d.TS)).Minutes())
			}
		}
	}
	total := float64(len(deploys))
	fmt.Printf("窗口 %s ~ %s（%.1f 周）；提交 %d，部署 %d（计划内 %d，计划外 %d，失败 %d）\n",
		start.Format("2006-01-02"), end.Format("2006-01-02"), weeks,
		len(commits), len(deploys), planned, rework, failed)
	fmt.Printf("部署频率 %.1f/周 | 前置时间 中位 %.1fh P85 %.1fh | CFR %.0f%% | 恢复 %.0fm | 返工率 %.0f%%\n",
		float64(planned)/weeks, pct(lead, 0.5), pct(lead, 0.85),
		float64(failed)/total*100, pct(recover, 0.5), float64(rework)/total*100)
}
