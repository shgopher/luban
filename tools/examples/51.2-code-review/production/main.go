package main

// 生产版评审门禁：从真实 git 仓库读 diff / 提交历史，按团队规则给出合并决定。
// 规则：PR > 400 行拒绝；二次评审若历史里还留 fixup! 拒绝；
//      CODEOWNERS 要求的属主没批准拒绝；CI 非 success 拒绝。
// 退出码：0=准入 2=超大 3=fixup未折叠 4=缺属主批准 5=CI未绿 6=git错误
import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type state struct {
	Owners  []string `json:"owners"`
	Approved []string `json:"approved"`
	CI      string   `json:"ci"`
}

func git(dir string, args ...string) (string, error) {
	c := exec.Command("git", args...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	return string(out), err
}

func check(dir, base string, limit int) (int, string) {
	out, err := git(dir, "diff", "--numstat", base+"...HEAD")
	if err != nil {
		return 6, "git diff 失败：" + err.Error()
	}
	lines := 0
	for _, ln := range strings.Split(out, "\n") {
		f := strings.Fields(ln)
		if len(f) < 3 {
			continue
		}
		a, e1 := strconv.Atoi(f[0])
		d, e2 := strconv.Atoi(f[1])
		if e1 == nil && e2 == nil {
			lines += a + d
		}
	}
	fmt.Printf("改动 %d 行（上限 %d）\n", lines, limit)
	if lines > limit {
		return 2, fmt.Sprintf("超大 PR：%d > %d 行，退回拆分", lines, limit)
	}
	out, err = git(dir, "log", "--oneline", base+"..HEAD")
	if err != nil {
		return 6, "git log 失败：" + err.Error()
	}
	if regexp.MustCompile(`fixup!`).MatchString(out) {
		return 3, "历史里还有 fixup!，先 rebase -i --autosquash 折叠"
	}
	b, err := os.ReadFile(filepath.Join(dir, "review-state.json"))
	if err != nil {
		return 4, "读不到 review-state.json，缺属主批准证据"
	}
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		return 4, "review-state.json 格式错误：" + err.Error()
	}
	approved := map[string]bool{}
	for _, a := range st.Approved {
		approved[a] = true
	}
	for _, o := range st.Owners {
		if !approved[o] {
			return 4, "缺属主批准：" + o
		}
	}
	if st.CI != "success" {
		return 5, "CI 状态=" + st.CI + "，不是 success"
	}
	return 0, "准入：尺寸 / 历史 / 属主 / CI 四项全过"
}

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	base := "main"
	if len(os.Args) > 2 {
		base = os.Args[2]
	}
	limit := 400
	if len(os.Args) > 3 {
		if n, err := strconv.Atoi(os.Args[3]); err == nil {
			limit = n
		}
	}
	code, msg := check(dir, base, limit)
	fmt.Printf("%s（exit %d）\n", msg, code)
	os.Exit(code)
}
