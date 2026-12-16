// Command selector 把一次技术选型评审算成可复核的决策记录。
// 顺序固定：校验权重锁 → 跑一票否决 → 加权打分 → 敏感度 → 平手裁决 → 写 ADR。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

type Dimension struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
}

type Weights struct {
	DecisionID    string      `json:"decision_id"`
	DecisionDate  string      `json:"decision_date"`
	Scale         float64     `json:"scale"`
	TieGapRatio   float64     `json:"tie_gap_ratio"`
	ExitCondition string      `json:"exit_condition"`
	Dimensions    []Dimension `json:"dimensions"`
}

type Score struct {
	Value    float64 `json:"value"`
	Evidence string  `json:"evidence"`
}

type Candidate struct {
	Name            string           `json:"name"`
	FamiliarityRank int              `json:"familiarity_rank"`
	Vetoes          map[string]bool  `json:"vetoes"`
	Scores          map[string]Score `json:"scores"`
}

type Input struct {
	WeightsSHA256 string      `json:"weights_sha256"`
	Candidates    []Candidate `json:"candidates"`
}

type Scored struct {
	Name  string
	Total float64
	Rank  int
}

var vetoNames = []string{"合规", "维护", "许可", "可导出", "支持"}

func main() {
	weightsPath := flag.String("weights", "weights.json", "预登记权重文件")
	candidatesPath := flag.String("candidates", "candidates.json", "打分证据文件")
	outPath := flag.String("out", "", "ADR 输出路径；留空表示 dry-run")
	from := flag.String("from", "", "敏感度：减权重的维度")
	to := flag.String("to", "", "敏感度：加权重的维度")
	step := flag.Float64("step", 0, "敏感度：转移的权重点数")
	flag.Parse()

	wBytes, err := os.ReadFile(*weightsPath)
	if err != nil {
		fail(5, "读权重文件失败：%v", err)
	}
	var w Weights
	if err := json.Unmarshal(wBytes, &w); err != nil {
		fail(5, "权重文件不是合法 JSON：%v", err)
	}
	if _, err := validateWeights(w); err != nil {
		fail(1, "%v", err)
	}

	sum256 := sha256.Sum256(wBytes)
	lock := hex.EncodeToString(sum256[:])

	inBytes, err := os.ReadFile(*candidatesPath)
	if err != nil {
		fail(5, "读打分文件失败：%v", err)
	}
	var in Input
	if err := json.Unmarshal(inBytes, &in); err != nil {
		fail(5, "打分文件不是合法 JSON：%v", err)
	}
	if in.WeightsSHA256 != lock {
		fail(2, "权重锁不一致：打分文件记录=%s，当前权重文件=%s；权重在打分后被改过，请重新打分", in.WeightsSHA256, lock)
	}
	if err := validateCandidates(w, in.Candidates); err != nil {
		fail(4, "%v", err)
	}

	admitted, blocked := classify(in.Candidates)
	if len(admitted) == 0 {
		names := make([]string, 0, len(blocked))
		for _, c := range blocked {
			names = append(names, c.Name)
		}
		fail(3, "一票否决后没有准入候选：%s", strings.Join(names, "；"))
	}

	base := score(w, admitted)
	report(w, admitted, blocked, base, lock)

	if *step != 0 {
		if *from == "" || *to == "" {
			fail(5, "敏感度分析要同时给 -from 和 -to")
		}
		adjusted, err := shiftWeights(w, *from, *to, *step)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(5)
		}
		after := score(adjusted, admitted)
		sensitivity(w, adjusted, *from, *to, *step, base, after)
	}

	if *outPath != "" {
		if err := os.WriteFile(*outPath, []byte(adr(w, admitted, blocked, base, lock)), 0644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(5)
		}
		fmt.Printf("ADR 已写入=%s（本次新建；可退：不写 -out 即为 dry-run）\n", *outPath)
	} else {
		fmt.Println("ADR=未写入（dry-run）")
	}
}

func fail(code int, format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(code)
}

func validateWeights(w Weights) (float64, error) {
	if w.DecisionID == "" || w.DecisionDate == "" {
		return 0, errors.New("决策编号或日期为空")
	}
	if w.Scale <= 0 {
		return 0, errors.New("标尺必须大于 0")
	}
	if w.TieGapRatio < 0 || w.TieGapRatio > 1 {
		return 0, errors.New("平手带必须在 0 到 1 之间")
	}
	if w.ExitCondition == "" {
		return 0, errors.New("退出条件不能为空；没有退出条件的选型等于一次性押注")
	}
	if len(w.Dimensions) == 0 {
		return 0, errors.New("评估维度不能为空")
	}
	seen := map[string]bool{}
	sum := 0.0
	for _, d := range w.Dimensions {
		if d.Name == "" || seen[d.Name] {
			return 0, fmt.Errorf("维度名为空或重复：%q", d.Name)
		}
		seen[d.Name] = true
		if d.Weight <= 0 {
			return 0, fmt.Errorf("维度 %s 的权重必须大于 0", d.Name)
		}
		sum += d.Weight
	}
	if math.Abs(sum-100) > 1e-9 {
		return 0, fmt.Errorf("权重和=%.0f，必须=100；拒绝打分", sum)
	}
	return sum, nil
}

func validateCandidates(w Weights, cs []Candidate) error {
	if len(cs) == 0 {
		return errors.New("候选列表为空")
	}
	names := map[string]bool{}
	for _, c := range cs {
		if c.Name == "" || names[c.Name] {
			return fmt.Errorf("候选名为空或重复：%q", c.Name)
		}
		names[c.Name] = true
		if c.FamiliarityRank <= 0 {
			return fmt.Errorf("%s 的熟悉度排序必须大于 0", c.Name)
		}
		for _, v := range vetoNames {
			if _, ok := c.Vetoes[v]; !ok {
				return fmt.Errorf("%s 缺否决项证据：%s", c.Name, v)
			}
		}
		for _, d := range w.Dimensions {
			s, ok := c.Scores[d.Name]
			if !ok {
				return fmt.Errorf("%s 缺维度分数：%s", c.Name, d.Name)
			}
			if s.Value < 0 || s.Value > w.Scale {
				return fmt.Errorf("%s 的 %s 分数 %.1f 超出 0–%.0f", c.Name, d.Name, s.Value, w.Scale)
			}
			if strings.TrimSpace(s.Evidence) == "" {
				return fmt.Errorf("%s 的 %s 分数没有事实出处", c.Name, d.Name)
			}
		}
	}
	return nil
}

func classify(cs []Candidate) (admitted, blocked []Candidate) {
	for _, c := range cs {
		failed := false
		for _, v := range vetoNames {
			if !c.Vetoes[v] {
				failed = true
				break
			}
		}
		if failed {
			blocked = append(blocked, c)
			continue
		}
		admitted = append(admitted, c)
	}
	return admitted, blocked
}

func score(w Weights, cs []Candidate) []Scored {
	out := make([]Scored, 0, len(cs))
	for _, c := range cs {
		total := 0.0
		for _, d := range w.Dimensions {
			total += c.Scores[d.Name].Value / w.Scale * d.Weight
		}
		out = append(out, Scored{c.Name, total, c.FamiliarityRank})
	}
	sort.Slice(out, func(i, j int) bool {
		if math.Abs(out[i].Total-out[j].Total) > 1e-9 {
			return out[i].Total > out[j].Total
		}
		return out[i].Rank < out[j].Rank
	})
	return out
}

func shiftWeights(w Weights, from, to string, step float64) (Weights, error) {
	if step <= 0 {
		return w, errors.New("转移点数必须大于 0")
	}
	fi, ti := -1, -1
	for i, d := range w.Dimensions {
		if d.Name == from {
			fi = i
		}
		if d.Name == to {
			ti = i
		}
	}
	if fi < 0 || ti < 0 || fi == ti {
		return w, fmt.Errorf("维度 %q 或 %q 不存在，或两者相同", from, to)
	}
	if w.Dimensions[fi].Weight < step {
		return w, fmt.Errorf("%s 只有 %.0f 点权重，不能减 %.0f 点", from, w.Dimensions[fi].Weight, step)
	}
	cp := w
	cp.Dimensions = append([]Dimension(nil), w.Dimensions...)
	cp.Dimensions[fi].Weight -= step
	cp.Dimensions[ti].Weight += step
	return cp, nil
}

func verdict(w Weights, rs []Scored) (string, string, float64, float64) {
	if len(rs) < 2 {
		return "无需比较", "", 0, 0
	}
	gap := rs[0].Total - rs[1].Total
	ratio := gap / rs[0].Total
	if ratio <= w.TieGapRatio+1e-9 {
		return "平手", rs[1].Name, gap, ratio
	}
	return "明确领先", rs[1].Name, gap, ratio
}

func report(w Weights, admitted, blocked []Candidate, rs []Scored, lock string) {
	sum := 0.0
	for _, d := range w.Dimensions {
		sum += d.Weight
	}
	fmt.Printf("决策=%s 日期=%s\n", w.DecisionID, w.DecisionDate)
	fmt.Printf("权重锁 sha256=%s\n", lock)
	fmt.Printf("权重和=%.0f 标尺=%.0f 平手带=%.0f%%\n", sum, w.Scale, w.TieGapRatio*100)
	if len(blocked) == 0 {
		fmt.Println("一票否决：全部候选通过")
	} else {
		for _, c := range blocked {
			fmt.Printf("一票否决：%s 不进入打分（%s=false）\n", c.Name, blockReason(c))
		}
	}
	fmt.Println("准入候选加权总分：")
	for _, r := range rs {
		fmt.Printf("  %-10s %6.1f\n", r.Name, r.Total)
	}
	v, second, gap, ratio := verdict(w, rs)
	fmt.Printf("首名=%s 次名=%s 分差=%.1f 相对分差=%.1f%% 判定=%s\n", rs[0].Name, second, gap, ratio*100, v)
	if v == "平手" {
		fmt.Printf("平手裁决=按预登记熟悉度选 %s（排序=%d）；仍需 POC 或二次评审\n", rs[0].Name, rs[0].Rank)
	}
	fmt.Printf("退出条件=%s\n", w.ExitCondition)
}

func blockReason(c Candidate) string {
	for _, v := range vetoNames {
		if !c.Vetoes[v] {
			return v
		}
	}
	return ""
}

func sensitivity(w, adjusted Weights, from, to string, step float64, before, after []Scored) {
	fmt.Printf("敏感度：%s 减 %.0f 点 → %s 加 %.0f 点\n", from, step, to, step)
	for i := range adjusted.Dimensions {
		old := w.Dimensions[i].Weight
		new := adjusted.Dimensions[i].Weight
		if old != new {
			fmt.Printf("  %s：%.0f → %.0f\n", adjusted.Dimensions[i].Name, old, new)
		}
	}
	fmt.Printf("调整后加权总分：\n")
	for _, r := range after {
		fmt.Printf("  %-10s %6.1f\n", r.Name, r.Total)
	}
	flipped := before[0].Name != after[0].Name
	fmt.Printf("原首名=%s 调整后首名=%s 是否翻转=%t\n", before[0].Name, after[0].Name, flipped)
}

func adr(w Weights, admitted, blocked []Candidate, rs []Scored, lock string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# 架构决策记录：%s\n\n", w.DecisionID)
	fmt.Fprintf(&b, "- 日期：%s\n- 权重锁：%s\n- 标尺：%.0f 分；平手带：%.0f%%\n\n", w.DecisionDate, lock, w.Scale, w.TieGapRatio*100)
	b.WriteString("## 一票否决\n\n")
	for _, c := range blocked {
		fmt.Fprintf(&b, "- %s：不过（%s=false），不进入打分\n", c.Name, blockReason(c))
	}
	if len(blocked) == 0 {
		b.WriteString("- 全部通过\n")
	}
	b.WriteString("\n## 加权总分\n\n")
	for _, r := range rs {
		fmt.Fprintf(&b, "- %s：%.1f\n", r.Name, r.Total)
	}
	v, second, gap, ratio := verdict(w, rs)
	fmt.Fprintf(&b, "\n## 裁决\n\n首名 %s，次名 %s，分差 %.1f（相对 %.1f%%），判定：%s。\n\n", rs[0].Name, second, gap, ratio*100, v)
	fmt.Fprintf(&b, "## 退出条件\n\n%s\n", w.ExitCondition)
	return b.String()
}
