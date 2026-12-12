// 用真实的 sqlite3 命令演示全量 / 增量 / 差异备份与恢复。
// 原理版在 principle/main.go（成本模型）；这一版真起数据库、真备份、真恢复。
package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var (
	verify  = flag.Bool("verify", true, "恢复前按 manifest 校验；-verify=off 演示静默坏备份")
	dryRun  = flag.Bool("dry-run", false, "只打印计划，不落盘（审计用）")
	caseArg = flag.String("case", "", "missing：故意不生成全量备份，演示恢复失败")
)

func sqlite(dir, db, script string) (string, error) {
	cmd := exec.Command("sqlite3", db)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0644)
}

func digest(path string) (string, int64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", 0, err
	}
	s := sha256.Sum256(b)
	return fmt.Sprintf("%x", s[:])[:16], int64(len(b)), nil
}

// 三张表分别承载全量基线与两次变化，后一段 WAL 不会顺带带回前一段的表。
func countRows(dir, db string) (string, error) {
	var parts []string
	for _, t := range []string{"base", "audit", "ship"} {
		out, err := sqlite(dir, db, "SELECT count(*) FROM "+t+";")
		if err != nil {
			parts = append(parts, t+"=missing")
			continue
		}
		parts = append(parts, t+"="+out)
	}
	return strings.Join(parts, " "), nil
}

func main() {
	flag.Parse()
	dir, err := os.MkdirTemp("", "luban362-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)

	ver, err := exec.Command("sqlite3", "--version").Output()
	if err != nil {
		panic(err)
	}
	fmt.Printf("环境：Go 1.27.1 · %s", ver)

	if *dryRun {
		fmt.Println("dry-run：只打印计划，不创建/恢复任何文件")
		fmt.Println("  1) sqlite3 demo.db < 初始化脚本 → VACUUM INTO 'full.db'")
		fmt.Println("  2) 写入变化 → .shell cp demo.db-wal inc*.wal / diff*.wal → 记 sha256")
		fmt.Println("  3) cp full.db restore.db; cp <备份段> restore.db-wal; SELECT count(*)")
		fmt.Println("  4) 故意截短一段 WAL → 开/关 -verify 对照")
		return
	}

	// A 轨：全量 + 两个增量（每段之间 checkpoint，后段只含自己的变化）
	scriptA := `PRAGMA journal_mode=WAL;
PRAGMA wal_autocheckpoint=0;
CREATE TABLE base(id INTEGER PRIMARY KEY, note TEXT);
INSERT INTO base(note) VALUES ('base-1'),('base-2');
VACUUM INTO 'fullA.db';
CREATE TABLE audit(id INTEGER PRIMARY KEY, note TEXT);
INSERT INTO audit(note) VALUES ('inc-1');
.shell cp demoA.db-wal incA1.wal
PRAGMA wal_checkpoint(TRUNCATE);
CREATE TABLE ship(id INTEGER PRIMARY KEY, note TEXT);
INSERT INTO ship(note) VALUES ('inc-2');
.shell cp demoA.db-wal incA2.wal`
	if *caseArg == "missing" {
		scriptA = strings.Replace(scriptA, "VACUUM INTO 'fullA.db';", "-- 故意不做全量备份", 1)
	}
	out, err := sqlite(dir, "demoA.db", scriptA)
	if err != nil {
		fmt.Printf("初始化 A 失败：%v / %s\n", err, out)
		return
	}

	// B 轨：全量 + 两个差异（不 checkpoint，后一份 WAL 累积两轮变化）
	scriptB := `PRAGMA journal_mode=WAL;
PRAGMA wal_autocheckpoint=0;
CREATE TABLE base(id INTEGER PRIMARY KEY, note TEXT);
INSERT INTO base(note) VALUES ('base-1'),('base-2');
VACUUM INTO 'fullB.db';
CREATE TABLE audit(id INTEGER PRIMARY KEY, note TEXT);
INSERT INTO audit(note) VALUES ('inc-1');
.shell cp demoB.db-wal diffB1.wal
CREATE TABLE ship(id INTEGER PRIMARY KEY, note TEXT);
INSERT INTO ship(note) VALUES ('inc-2');
.shell cp demoB.db-wal diffB2.wal`
	if *caseArg == "missing" {
		scriptB = strings.Replace(scriptB, "VACUUM INTO 'fullB.db';", "-- 故意不做全量备份", 1)
	}
	out, err = sqlite(dir, "demoB.db", scriptB)
	if err != nil {
		fmt.Printf("初始化 B 失败：%v / %s\n", err, out)
		return
	}

	// 备份清单：文件名 → sha256 前 16 位 + 字节数
	manifest := map[string]string{}
	var lines []string
	for _, name := range []string{"fullA.db", "incA1.wal", "incA2.wal", "fullB.db", "diffB1.wal", "diffB2.wal"} {
		h, n, e := digest(filepath.Join(dir, name))
		if e != nil {
			fmt.Printf("读取 %s 失败：%v\n", name, e)
			continue
		}
		manifest[name] = h
		lines = append(lines, fmt.Sprintf("%-10s %s %6d B", name, h, n))
	}
	os.WriteFile(filepath.Join(dir, "manifest.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0644)
	fmt.Println("\n【备份清单】文件名  sha256前16位  字节数")
	fmt.Print(strings.Join(lines, "\n"), "\n")

	restore := func(label, full string, wals ...string) {
		dst := filepath.Join(dir, "restore.db")
		for _, suffix := range []string{"", "-wal", "-shm"} {
			os.Remove(dst + suffix)
		}
		if err := copyFile(filepath.Join(dir, full), dst); err != nil {
			fmt.Printf("%s：全量 %s 不可用 → %v\n", label, full, err)
			oe, oerr := sqlite(dir, dst, "SELECT count(*) FROM base;")
			fmt.Printf("  实际查询回显：%s（err=%v）\n", oe, oerr)
			return
		}
		for _, w := range wals {
			h, _, e := digest(filepath.Join(dir, w))
			if *verify && e == nil && manifest[w] != "" && h != manifest[w] {
				fmt.Printf("%s：%s 校验失败（期望 %s，实际 %s），拒绝恢复\n", label, w, manifest[w], h)
				return
			}
			if e := copyFile(filepath.Join(dir, w), dst+"-wal"); e != nil {
				fmt.Printf("%s：应用 %s 失败：%v\n", label, w, e)
				return
			}
			step, _ := countRows(dir, dst)
			fmt.Printf("  %s 应用 %s → %s\n", label, w, step)
		}
		res, e := countRows(dir, dst)
		fmt.Printf("%s：%s（err=%v）\n", label, res, e)
	}

	fmt.Println("\n【三种恢复】")
	restore("全量 alone", "fullA.db")
	restore("增量链 full+inc1+inc2", "fullA.db", "incA1.wal", "incA2.wal")
	restore("差异 full+diff2", "fullB.db", "diffB2.wal")

	// 失败路径一：只损坏 incA1，incA2 不会把 audit 表带回来
	bad := filepath.Join(dir, "incA1.wal")
	b, _ := os.ReadFile(bad)
	os.WriteFile(bad, b[:40], 0644)
	fmt.Println("\n【失败路径一：incA1.wal 被截短到 40 字节（不足一个 WAL 帧）】")
	restore("默认开启校验", "fullA.db", "incA1.wal", "incA2.wal")
	*verify = false
	restore("-verify=off（静默少数据）", "fullA.db", "incA1.wal", "incA2.wal")
	*verify = true

	// 失败路径二：全量备份不存在
	fmt.Println("\n【失败路径二：全量备份不存在】")
	restore("缺少 fullA.db", "does-not-exist.db", "incA1.wal")
}
