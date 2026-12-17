// 59.1 DORA 四指标 · 生产版：把采集器做成 Prometheus exporter。
// 只读真实 git 仓库（git log）与部署流水线写出的 deploy.jsonl，每次 /metrics 抓取时重算。
// 跑法：dora_exporter -repo /data/repo -deploys /data/deploy.jsonl -listen :9101
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

type deploy struct {
	ID          string  `json:"id"`
	TS          string  `json:"ts"`
	SHA         string  `json:"sha"`
	Status      string  `json:"status"`
	Planned     bool    `json:"planned"`
	RecoveredAt *string `json:"recovered_at"`
}

type snapshot struct {
	first, last                         time.Time
	commits                             int
	deploys, planned, unplanned, failed int
	recovered                           int
	distinctPlannedSHA                  int
	lead, recover                       []float64
}

func at(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("bad ts %q: %w", s, err)
	}
	return t, nil
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return (s[(len(s)-1)/2] + s[len(s)/2]) / 2
}

// pct 用线性插值：P85 = 排序后第 (n-1)*0.85 个位置上的值。
func pct(xs []float64, p float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	k := float64(len(s)-1) * p
	lo := int(k)
	hi := min(lo+1, len(s)-1)
	return s[lo] + (s[hi]-s[lo])*(k-float64(lo))
}

func collect(repo, deployFile string) (*snapshot, error) {
	// ① 真实 git 仓库：git log --reverse --format=%H %ct → 「sha 提交时间(Unix 秒)」
	out, err := exec.Command("git", "-C", repo, "log", "--reverse", "--format=%H %ct").Output()
	if err != nil {
		return nil, fmt.Errorf("git log: %w", err)
	}
	idx := map[string]int{}
	var commitTime []time.Time
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 {
			continue
		}
		sec, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			return nil, err
		}
		idx[f[0]] = len(commitTime)
		commitTime = append(commitTime, time.Unix(sec, 0).UTC())
	}
	if len(commitTime) == 0 {
		return nil, fmt.Errorf("git log 里没有提交：%s", repo)
	}

	// ② 部署记录：一行一次部署
	fh, err := os.Open(deployFile)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	var deploys []deploy
	sc2 := bufio.NewScanner(fh)
	for sc2.Scan() {
		if strings.TrimSpace(sc2.Text()) == "" {
			continue
		}
		var d deploy
		if err := json.Unmarshal(sc2.Bytes(), &d); err != nil {
			return nil, fmt.Errorf("deploy.jsonl: %w", err)
		}
		deploys = append(deploys, d)
	}
	if len(deploys) == 0 {
		return nil, fmt.Errorf("deploy.jsonl 是空的：%s", deployFile)
	}
	sort.Slice(deploys, func(i, j int) bool { return deploys[i].TS < deploys[j].TS })

	first, err := at(deploys[0].TS)
	if err != nil {
		return nil, err
	}
	last, err := at(deploys[len(deploys)-1].TS)
	if err != nil {
		return nil, err
	}
	s := &snapshot{first: first, last: last, commits: len(commitTime), deploys: len(deploys)}
	seen := map[string]bool{}

	// ③ 前置时间：每个带新提交的计划内部署算一批，从批内第一个提交算到部署完成
	prev := -1
	for _, d := range deploys {
		if !d.Planned {
			s.unplanned++
			continue
		}
		s.planned++
		seen[d.SHA] = true
		i, ok := idx[d.SHA]
		if !ok {
			return nil, fmt.Errorf("部署 %s 的 sha %s 不在 git 历史里", d.ID, d.SHA)
		}
		if prev+1 <= i {
			t, err := at(d.TS)
			if err != nil {
				return nil, err
			}
			s.lead = append(s.lead, t.Sub(commitTime[prev+1]).Hours())
		}
		prev = max(prev, i)
	}
	s.distinctPlannedSHA = len(seen)

	// ④ 稳定与返工
	for _, d := range deploys {
		if d.Status != "failed" {
			continue
		}
		s.failed++
		if d.RecoveredAt != nil {
			t, err := at(d.TS)
			if err != nil {
				return nil, err
			}
			r, err := at(*d.RecoveredAt)
			if err != nil {
				return nil, err
			}
			s.recover = append(s.recover, r.Sub(t).Minutes())
			s.recovered++
		}
	}
	return s, nil
}

func expose(w *strings.Builder, name string, v float64, help string) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n%s %g\n", name, help, name, name, v)
}

func render(s *snapshot, dedupe bool) string {
	var b strings.Builder
	weeks := s.last.Sub(s.first).Hours() / 24 / 7
	df := float64(s.planned) / weeks
	if dedupe {
		df = float64(s.distinctPlannedSHA) / weeks
	}
	expose(&b, "dora_deployment_frequency_per_week", df, "每周计划内部署次数")
	expose(&b, "dora_lead_time_median_hours", median(s.lead), "变更前置时间中位数（小时）")
	expose(&b, "dora_lead_time_p85_hours", pct(s.lead, 0.85), "变更前置时间 P85（小时）")
	expose(&b, "dora_lead_time_samples", float64(len(s.lead)), "前置时间样本数（带新提交的部署批次）")
	expose(&b, "dora_change_failure_rate_ratio", float64(s.failed)/float64(s.deploys), "变更失败率（失败部署/全部部署）")
	expose(&b, "dora_failed_deployment_recovery_median_minutes", median(s.recover), "失败部署恢复时长中位数（分钟）")
	expose(&b, "dora_recovered_samples", float64(s.recovered), "带 recovered_at 的失败部署数")
	expose(&b, "dora_rework_rate_ratio", float64(s.unplanned)/float64(s.deploys), "部署返工率（计划外部署/全部部署）")
	fmt.Fprintf(&b, "# HELP dora_deploys 部署次数\ndora_deploys{kind=\"planned\"} %d\ndora_deploys{kind=\"unplanned\"} %d\n", s.planned, s.unplanned)
	expose(&b, "dora_commits", float64(s.commits), "git 历史里的提交数")
	return b.String()
}

func main() {
	repo := flag.String("repo", "", "git 仓库路径")
	deploys := flag.String("deploys", "", "deploy.jsonl 路径")
	listen := flag.String("listen", ":9101", "HTTP 监听地址")
	dedupe := flag.Bool("dedupe", false, "部署频率按变更集（不同 sha）去重")
	once := flag.Bool("once", false, "只打印一次指标文本并退出")
	flag.Parse()
	if *repo == "" || *deploys == "" {
		log.Fatal("必须给 -repo 与 -deploys")
	}
	if *once {
		s, err := collect(*repo, *deploys)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Print(render(s, *dedupe))
		return
	}
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	http.HandleFunc("/metrics", func(w http.ResponseWriter, _ *http.Request) {
		s, err := collect(*repo, *deploys)
		if err != nil {
			// 采不到就明确报错：让 Prometheus 把这台 target 标成 down，而不是静默报 0
			log.Printf("collect: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprint(w, render(s, *dedupe))
	})
	log.Printf("dora_exporter listening on %s (repo=%s deploys=%s dedupe=%v)", *listen, *repo, *deploys, *dedupe)
	log.Fatal(http.ListenAndServe(*listen, nil))
}
