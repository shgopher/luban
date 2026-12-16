// 生产版：把目录里的真实 Markdown 当成门禁输入，未过闸不写盘。
// 用法：gate -dir <fixture目录> [-apply|-rollback]
// 退出码：0 通过 / 1 用法错 / 2 PRD / 3 设计 / 4 SPEC / 5 Issue /
//         6 PLAN / 7 留痕 / 8 文件缺失 / 9 无可回滚备份 / 10 内部写盘错
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type result struct {
	name, why string
	want, got int
	code      int
}

func read(dir, name string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func lines(s string) []string { return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") }

func count(lines []string, test func(string) bool) int {
	n := 0
	for _, l := range lines {
		if test(l) {
			n++
		}
	}
	return n
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func gates(dir string) ([]result, string, error) {
	files := []string{"prd.md", "design.md", "spec.md", "issues.md", "plan.md", "walkthrough.md", "note.md"}
	var all strings.Builder
	text := map[string]string{}
	for _, f := range files {
		s, err := read(dir, f)
		if err != nil {
			return nil, "", err
		}
		text[f] = s
		all.WriteString(s)
	}
	p := lines(text["prd.md"])
	d := lines(text["design.md"])
	s := lines(text["spec.md"])
	i := lines(text["issues.md"])
	pl := lines(text["plan.md"])
	w := text["walkthrough.md"]
	n := text["note.md"]

	sections := count(p, func(l string) bool { return strings.HasPrefix(l, "## ") })
	approved := count(p, func(l string) bool { return strings.Contains(l, "Status: 已批准") })
	acs := count(p, func(l string) bool { return strings.Contains(l, "AC-") })
	rationale := count(d, func(l string) bool { return l == "## Rationale" })
	alternatives := count(d, func(l string) bool { return strings.Contains(l, "放弃:") })
	tbd := strings.Count(text["spec.md"], "TBD") + strings.Count(text["spec.md"], "TODO")
	mappings := count(s, func(l string) bool { return strings.Contains(l, " → ") })
	issues := count(i, func(l string) bool { return strings.HasPrefix(l, "- ISSUE-") && strings.Contains(l, "AC:") })
	plFiles := 0
	inFiles := false
	for _, l := range pl {
		if strings.HasPrefix(l, "## 文件") {
			inFiles = true
			continue
		}
		if strings.HasPrefix(l, "## ") {
			inFiles = false
		}
		if inFiles && strings.HasPrefix(l, "- ") {
			plFiles++
		}
	}
	acceptOK := count(pl, func(l string) bool { return strings.HasPrefix(l, "## 验收") })
	walkthrough := 0
	if strings.Contains(w, "证据:") {
		walkthrough = 1
	}
	notes := count(lines(n), func(l string) bool {
		return strings.Contains(l, "设计决策") || strings.Contains(l, "偏离") || strings.Contains(l, "取舍") || strings.Contains(l, "待确认")
	})
	evidence := walkthrough + notes

	rs := []result{
		{"PRD", fmt.Sprintf("9 段=%d + 批准=%d + 验收=%d", sections, approved, min(acs, 1)), 11, sections + approved + min(acs, 1), 2},
		{"设计", fmt.Sprintf("Rationale=%d + 放弃方案=%d", rationale, alternatives), 2, rationale + alternatives, 3},
		{"SPEC", fmt.Sprintf("TBD=%d + 映射达标=%d(共%d)", tbd, min(mappings, 1), mappings), 2, (1 - min(tbd, 1)) + min(mappings, 1), 4},
		{"Issue", fmt.Sprintf("带验收的卡=%d", issues), 2, issues, 5},
		{"PLAN", fmt.Sprintf("文件=%d + 验收=%d", min(plFiles, 3), acceptOK), 4, min(plFiles, 3) + acceptOK, 6},
		{"留痕", fmt.Sprintf("Walkthrough=%d + note-it 判断=%d", walkthrough, notes), 5, evidence, 7},
	}
	return rs, all.String(), nil
}

func digest(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func main() {
	if len(os.Args) < 3 {
		fmt.Println("用法: gate -dir <目录> [-apply|-rollback]")
		os.Exit(1)
	}
	dir, mode := "", ""
	for k := 1; k < len(os.Args); k++ {
		switch os.Args[k] {
		case "-dir":
			k++
			if k < len(os.Args) {
				dir = os.Args[k]
			}
		case "-apply", "-rollback":
			mode = os.Args[k]
		default:
			fmt.Println("用法: gate -dir <目录> [-apply|-rollback]")
			os.Exit(1)
		}
	}
	if dir == "" {
		fmt.Println("用法: gate -dir <目录> [-apply|-rollback]")
		os.Exit(1)
	}

	rs, all, err := gates(dir)
	if err != nil {
		fmt.Printf("文件缺失: %v\n", err)
		os.Exit(8)
	}
	fmt.Printf("[生产版] dir=%s mode=%s\n", dir, mode)
	fmt.Printf("%-8s %-8s %-34s %s\n", "闸门", "证据", "构成", "判定")
	pass := 0
	for _, r := range rs {
		v := "BLOCK"
		if r.got >= r.want {
			v = "PASS"
			pass++
		}
		fmt.Printf("%-8s %2d/%-2d   %-34s %s\n", r.name, r.got, r.want, r.why, v)
		if v == "BLOCK" {
			fmt.Printf("合计 %d/%d 道闸通过；停在此闸，不写盘\n", pass, len(rs))
			os.Exit(r.code)
		}
	}
	fmt.Printf("合计 %d/%d 道闸通过\n", pass, len(rs))

	sum := digest(all)
	record := fmt.Sprintf("# 决策实录（自动生成）\n\n输入摘要 sha256=%s\n\n", sum)
	for _, r := range rs {
		record += fmt.Sprintf("- %s %d/%d PASS\n", r.name, r.got, r.want)
	}
	record += "- 留痕: 此文件由 -apply 写入，回滚从 decision.bak 恢复\n"
	target := filepath.Join(dir, "decision.md")
	backup := filepath.Join(dir, "decision.bak")
	switch mode {
	case "":
		fmt.Printf("dry-run 未写盘；-apply 将写入 decision.md sha256=%s\n", digest(record))
	case "-apply":
		// 备份始终保持「最近一次通过门禁的实录」，回滚不会带回被篡改的版本。
		if err := os.WriteFile(backup, []byte(record), 0644); err != nil {
			fmt.Println("写备份失败:", err)
			os.Exit(10)
		}
		if err := os.WriteFile(target, []byte(record), 0644); err != nil {
			fmt.Println("写实录失败:", err)
			os.Exit(10)
		}
		fmt.Printf("apply 写入 decision.md sha256=%s；备份 decision.bak 已保留\n", digest(record))
	case "-rollback":
		b, err := os.ReadFile(backup)
		if err != nil {
			fmt.Printf("无可回滚备份: %v\n", err)
			os.Exit(9)
		}
		if err := os.WriteFile(target, b, 0644); err != nil {
			fmt.Println("回滚写盘失败:", err)
			os.Exit(10)
		}
		fmt.Printf("rollback 恢复 decision.md sha256=%s\n", digest(string(b)))
	}
}
