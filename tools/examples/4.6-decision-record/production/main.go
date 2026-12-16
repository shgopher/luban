// 生产版：决策台账门禁。读一个目录里的 *.dec 文件，逐条校验门类型、D/A 人数、失效条件。
// 用标准库手解析固定的 key: value 结构；不拉第三方 YAML 包。违规 exit 1，全通过 exit 0。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type item struct {
	id, title, typ, status, owner, review string
	d, a                                  int
	invalid, supersedes                   string
}

func parse(path string) (item, []string) {
	b, err := os.ReadFile(path)
	if err != nil { return item{}, []string{"读取失败: " + err.Error()} }
	it := item{}
	var bad []string
	for _, ln := range strings.Split(string(b), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "#") { continue }
		kv := strings.SplitN(ln, ":", 2)
		if len(kv) != 2 { bad = append(bad, "非法行: "+ln); continue }
		k, v := strings.TrimSpace(kv[0]), strings.TrimSpace(kv[1])
		if v == `""` { v = "" } // 显式空串写法当作空值
		switch k {
		case "id": it.id = v
		case "title": it.title = v
		case "type": it.typ = v
		case "status": it.status = v
		case "owner": it.owner = v
		case "review_at": it.review = v
		case "invalid_when": it.invalid = v
		case "supersedes": it.supersedes = v
		case "d": it.d, _ = strconv.Atoi(v)
		case "a": it.a, _ = strconv.Atoi(v)
		default: bad = append(bad, "未知字段: "+k)
		}
	}
	return it, bad
}

func check(it item) []string {
	var bad []string
	if it.id == "" { bad = append(bad, "缺 id") }
	if it.typ != "one-way" && it.typ != "two-way" { bad = append(bad, "type 非法: "+it.typ) }
	if it.status != "proposed" && it.status != "accepted" && it.status != "superseded" && it.status != "deprecated" {
		bad = append(bad, "status 非法: "+it.status)
	}
	if it.d != 1 { bad = append(bad, "D 必须恰好 1，实为 "+strconv.Itoa(it.d)) }
	if it.a > 2 { bad = append(bad, "A 超过 2，实为 "+strconv.Itoa(it.a)) }
	if it.owner == "" { bad = append(bad, "缺 owner") }
	if it.review == "" { bad = append(bad, "缺复核日 review_at") }
	if it.typ == "one-way" && it.invalid == "" { bad = append(bad, "单向门缺失效条件 invalid_when") }
	if it.status == "superseded" && it.supersedes == "" { bad = append(bad, "superseded 未链接新 ID") }
	return bad
}

func main() {
	if len(os.Args) != 2 { fmt.Fprintln(os.Stderr, "用法: gate <dir>"); os.Exit(2) }
	dir := os.Args[1]
	files, err := filepath.Glob(filepath.Join(dir, "*.dec"))
	if err != nil || len(files) == 0 { fmt.Fprintln(os.Stderr, "目录无 .dec 文件: "+dir); os.Exit(2) }
	sort.Strings(files)
	fmt.Printf("决策台账门禁 dir=%s 条目数=%d\n", dir, len(files))
	total := 0
	for _, f := range files {
		it, bad := parse(f)
		bad = append(bad, check(it)...)
		name := filepath.Base(f)
		if len(bad) == 0 {
			fmt.Printf("  ok   %-20s %-8s %s D=%d A=%d\n", name, it.typ, it.status, it.d, it.a)
		} else {
			fmt.Printf("  FAIL %-20s %s\n", name, strings.Join(bad, "；"))
			total++
		}
	}
	if total > 0 { fmt.Printf("结论 REJECT：%d 处条目违规，exit=1\n", total); os.Exit(1) }
	fmt.Println("结论 PASS：全部条目合法，exit=0")
}
