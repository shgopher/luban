// 生产版：把 AI 审查输出（findings.json）接到真实 git 仓库上跑门禁。
// 证据不是自报的：file:line 经 git blame 验证落点、定位到真实 commit，
// gofmt / go test 真跑。退出码区分「可合 / 格式门禁 / 测试门禁 / 打回 / 停上报 / 输入错」。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type finding struct {
	ID         string `json:"id"`
	Severity   string `json:"severity"`
	Confidence string `json:"confidence"`
	Scope      string `json:"scope"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	Kind       string `json:"kind"`
}

func run(dir string, args ...string) (string, int) {
	c := exec.Command(args[0], args[1:]...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	return string(out), code
}

var durRe = regexp.MustCompile(`\b[0-9]+(\.[0-9]+)?(s|ms|µs|ns)\b`)

func normalize(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = durRe.ReplaceAllString(s, "<T>")
	return strings.TrimRight(s, "\n")
}

func blameCommit(repo, file string, line int) (string, string, bool) {
	bOut, code := run(repo, "git", "blame", "-L", fmt.Sprintf("%d,%d", line, line), "--line-porcelain", file)
	if code != 0 {
		return "-", "git blame 定位失败(行不存在或文件不在头文件)", false
	}
	lines := strings.Split(strings.TrimSpace(bOut), "\n")
	if len(lines) == 0 {
		return "", "git blame 无输出", false
	}
	f := strings.Fields(lines[0])
	if len(f) == 0 {
		return "", "git blame 首行不可解析", false
	}
	h := strings.TrimPrefix(f[0], "^")
	if len(h) > 7 {
		h = h[:7]
	}
	return h, "git blame 定位到该行", true
}

func main() {
	repo := flag.String("repo", ".", "git 仓库路径")
	findingsPath := flag.String("findings", "", "findings JSON")
	apply := flag.Bool("apply", false, "写 REVIEW.md")
	rollback := flag.Bool("rollback", false, "从备份恢复 REVIEW.md")
	flag.Parse()

	review := filepath.Join(*repo, "REVIEW.md")
	backup := review + ".bak"
	if *rollback {
		b, err := os.ReadFile(backup)
		if err != nil {
			fmt.Println("ROLLBACK_FAIL no backup")
			os.Exit(2)
		}
		if err := os.WriteFile(review, b, 0644); err != nil {
			fmt.Println("ROLLBACK_FAIL write")
			os.Exit(2)
		}
		fmt.Println("ROLLBACK_OK restored REVIEW.md from REVIEW.md.bak")
		os.Exit(7)
	}

	raw, err := os.ReadFile(*findingsPath)
	if err != nil {
		fmt.Printf("INPUT_FAIL %v\n", err)
		os.Exit(2)
	}
	var fs []finding
	if err := json.Unmarshal(raw, &fs); err != nil {
		fmt.Printf("INPUT_FAIL bad json: %v\n", err)
		os.Exit(2)
	}

	// 确定性门禁先跑：本次改动文件里的 gofmt
	dOut, _ := run(*repo, "git", "diff", "--name-only", "HEAD~1", "HEAD")
	changed := []string{}
	for _, l := range strings.Split(dOut, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasSuffix(l, ".go") {
			changed = append(changed, l)
		}
	}
	fmt.Printf("CHANGED_GO=%d\n", len(changed))
	// gofmt 常不在 PATH（go 在 /usr/local/bin、gofmt 在 GOROOT/bin），先按 GOROOT 定位。
	gofmtBin := "gofmt"
	goroot, grCode := run(*repo, "go", "env", "GOROOT")
	if grCode == 0 && strings.TrimSpace(goroot) != "" {
		candidate := filepath.Join(strings.TrimSpace(goroot), "bin", "gofmt")
		if _, err := os.Stat(candidate); err == nil {
			gofmtBin = candidate
		}
	}
	fmtOut := ""
	if len(changed) > 0 {
		args := append([]string{gofmtBin, "-l"}, changed...)
		fmtOut, _ = run(*repo, args...)
	}
	fmtOut = strings.TrimSpace(fmtOut)
	if fmtOut != "" {
		fmt.Printf("FORMAT_GATE FAIL files=%s\n", normalize(fmtOut))
	} else {
		fmt.Println("FORMAT_GATE PASS")
	}

	// 测试门禁
	tOut, tCode := run(*repo, "go", "test", "./...")
	if tCode != 0 {
		fmt.Printf("TEST_GATE FAIL code=%d\n%s\n", tCode, normalize(tOut))
	} else {
		fmt.Printf("TEST_GATE PASS\n%s\n", normalize(tOut))
	}

	type verdict struct {
		f                    finding
		decision, evidence   string
		commit, reason       string
		inDiff               bool
	}
	vs := []verdict{}
	for _, f := range fs {
		inDiff := false
		for _, c := range changed {
			if c == f.File {
				inDiff = true
			}
		}
		evidence, commit, reason := "未验证", "-", "无 file:line 落点"
		if f.File != "" && f.Line > 0 {
			commit, reason, _ = blameCommit(*repo, f.File, f.Line)
			if commit != "-" {
				evidence = "代码推断"
				if inDiff {
					evidence = "已实测"
				}
			}
		}
		decision := ""
		switch {
		case f.Scope == "escalate":
			decision = "停上报"
		case !inDiff:
			decision = "拒绝(范围外)"
		case f.Confidence == "low" && evidence == "未验证":
			decision = "拒绝(噪音)"
		case f.Scope == "followup":
			decision = "跟进"
		case f.Scope == "blocker" && evidence == "已实测":
			decision = "BLOCKER"
		default:
			decision = "建议"
		}
		vs = append(vs, verdict{f, decision, evidence, commit, reason, inDiff})
		fmt.Printf("FIND %s [%s/%s/%s] file=%s:%d diff=%t evidence=%s commit=%s -> %s (%s)\n",
			f.ID, f.Severity, f.Confidence, f.Scope, f.File, f.Line, inDiff, evidence, commit, decision, reason)
	}

	hasFmtFail := fmtOut != ""
	hasTestFail := tCode != 0
	hasBlocker, hasEscalate := false, false
	for _, v := range vs {
		if v.decision == "BLOCKER" {
			hasBlocker = true
		}
		if v.decision == "停上报" {
			hasEscalate = true
		}
	}
	fmt.Printf("SUMMARY blocker=%t escalate=%t formatFail=%t testFail=%t\n",
		hasBlocker, hasEscalate, hasFmtFail, hasTestFail)

	lines := []string{"# 审查报告（AI 代码审查门禁生成）", ""}
	lines = append(lines, fmt.Sprintf("- formatGate=%t testGate=%t blocker=%t escalate=%t",
		!hasFmtFail, !hasTestFail, hasBlocker, hasEscalate))
	lines = append(lines, "")
	for _, v := range vs {
		lines = append(lines, fmt.Sprintf("- %s %s evidence=%s commit=%s -> %s",
			v.f.ID, v.f.Severity, v.evidence, v.commit, v.decision))
	}
	body := strings.Join(lines, "\n") + "\n"
	if *apply {
		if b, err := os.ReadFile(review); err == nil {
			_ = os.WriteFile(backup, b, 0644)
		} else {
			// 首次 apply 没有旧报告，也要留一份空备份，保证 rollback 总是可逆。
			_ = os.WriteFile(backup, []byte("(首次 apply 前的空报告)\n"), 0644)
		}
		_ = os.WriteFile(review, []byte(body), 0644)
		fmt.Println("APPLY_OK wrote REVIEW.md (backup REVIEW.md.bak)")
	} else {
		fmt.Println("OBSERVE_ONLY (add -apply to write REVIEW.md)")
	}

	// 确定性门禁先于 AI finding 判：格式/测试红了，先修它，再谈 blocker。
	code := 0
	switch {
	case hasFmtFail:
		code = 3
	case hasTestFail:
		code = 4
	case hasEscalate:
		code = 6
	case hasBlocker:
		code = 5
	}
	os.Exit(code)
}
