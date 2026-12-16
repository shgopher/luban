package main

// 生产版：评审前的翻译门禁。读 CSV 清单，按四类问题给真实退出码；
// 默认只诊断（-observe），加 -apply 才写 review-decision.md。
import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
)

var (
	fuzzyWords = []string{"快", "稳", "高并发", "实时", "海量", "安全"}
	hasNum     = regexp.MustCompile(`[0-9]`)
	hasPct     = regexp.MustCompile(`P[0-9]{2}|分位|平均`)
	hasLoad    = regexp.MustCompile(`@|QPS|TPS|并发|峰值`)
)

type row struct{ id, text, kind, owner, due string }

func judge(r row) (string, int) {
	hit := []string{}
	for _, w := range fuzzyWords {
		if strings.Contains(r.text, w) {
			hit = append(hit, w)
		}
	}
	if len(hit) > 0 && !hasNum.MatchString(r.text) {
		return "✗ 模糊词「" + strings.Join(hit, "/") + "」无数字", 2
	}
	if hasPct.MatchString(r.text) && !hasLoad.MatchString(r.text) {
		return "⚠ 有分位却没负载", 3
	}
	if r.kind == "硬边界" && strings.TrimSpace(r.owner) == "" {
		return "✗ 硬边界没 owner", 4
	}
	if r.kind == "待定" && (strings.TrimSpace(r.owner) == "" || strings.TrimSpace(r.due) == "") {
		return "✗ 待定项没 owner 或截止日", 5
	}
	return "ok", 0
}

func main() {
	file := flag.String("file", "requirements.csv", "需求清单 CSV")
	observe := flag.Bool("observe", true, "只诊断，不写决策记录")
	apply := flag.Bool("apply", false, "写 review-decision.md")
	flag.Parse()
	if *apply {
		*observe = false
	}
	mode := "观察"
	if !*observe {
		mode = "落盘"
	}

	f, err := os.Open(*file)
	if err != nil {
		fmt.Printf("打不开清单 %s：%v\n", *file, err)
		os.Exit(9)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		fmt.Printf("清单格式错 %s：%v\n", *file, err)
		os.Exit(9)
	}

	fmt.Printf("文件=%s 模式=%s\n", *file, mode)
	bad, warn, hardNo, openNo, metric, hard, open := 0, 0, 0, 0, 0, 0, 0
	lines := []string{fmt.Sprintf("文件=%s 模式=%s", *file, mode)}
	for i, c := range rows {
		if i == 0 || len(c) < 5 {
			continue
		}
		r := row{c[0], c[1], c[2], c[3], c[4]}
		switch r.kind {
		case "硬边界":
			hard++
		case "待定":
			open++
		default:
			metric++
		}
		verdict, code := judge(r)
		fmt.Printf("  %s %s %s\n", r.id, r.kind, verdict)
		lines = append(lines, fmt.Sprintf("%s %s %s", r.id, r.kind, verdict))
		switch code {
		case 2:
			bad++
		case 3:
			warn++
		case 4:
			hardNo++
		case 5:
			openNo++
		}
	}
	total := metric + hard + open
	fmt.Printf("汇总：条目=%d 指标=%d 硬边界=%d 待定=%d 不可判定=%d 缺负载=%d 无主=%d\n",
		total, metric, hard, open, bad, warn, hardNo+openNo)
	lines = append(lines, fmt.Sprintf("汇总：条目=%d 不可判定=%d 缺负载=%d 无主=%d", total, bad, warn, hardNo+openNo))

	code := 0
	verdict := "通过"
	switch {
	case bad > 0:
		code, verdict = 2, "打回：先补数字"
	case warn > 0:
		code, verdict = 3, "打回：补负载前提"
	case hardNo > 0:
		code, verdict = 4, "打回：硬边界没 owner"
	case openNo > 0:
		code, verdict = 5, "打回：待定项没人拍板"
	}
	fmt.Printf("判定=%s 退出码=%d\n", verdict, code)
	lines = append(lines, fmt.Sprintf("判定=%s 退出码=%d", verdict, code))
	if !*observe {
		if err := os.WriteFile("review-decision.md", []byte(strings.Join(lines, "\n")+"\n"), 0644); err != nil {
			fmt.Printf("写决策记录失败：%v\n", err)
			os.Exit(9)
		}
		fmt.Println("已写 review-decision.md")
	}
	os.Exit(code)
}
