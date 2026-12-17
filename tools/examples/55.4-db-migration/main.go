package main

import (
	"fmt"
	"strings"
)

type user struct {
	id        int
	email     string // 旧列
	emailNorm string // 新列（expand 阶段后才有）
}

type schema struct {
	phase     string // baseline / expanded / read-new / write-old-off / contracted
	oldColumn bool
	newColumn bool
	dualWrite bool
}

func norm(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// backfill 处理 rows[start:end]：已经是目标值的行跳过，所以同一批重跑不会写坏数据。
func backfill(rows []user, start, end int) int {
	changed := 0
	for i := start; i < end; i++ {
		if rows[i].emailNorm != norm(rows[i].email) {
			rows[i].emailNorm = norm(rows[i].email)
			changed++
		}
	}
	return changed
}

// verify 返回两个数：新列仍为空的行数、与旧列规范化后不一致的行数。
func verify(rows []user) (nullNew, mismatch int) {
	for _, r := range rows {
		if r.emailNorm == "" {
			nullNew++
		}
		if r.emailNorm != norm(r.email) {
			mismatch++
		}
	}
	return
}

// canContract 把「什么时候能删旧列」写成一条可执行的规则：只有切读之后才行。
func canContract(s schema) bool { return s.phase == "read-new" || s.phase == "write-old-off" }

func main() {
	rows := []user{
		{1, "A@Example.com", ""}, {2, "b@example.com", ""}, {3, "C@EXAMPLE.COM", ""},
		{4, "d@example.com", ""}, {5, "E@Example.com", ""}, {6, "f@example.com", ""},
		{7, "G@Example.com", ""}, {8, "h@example.com", ""},
	}
	s := schema{phase: "baseline", oldColumn: true}

	fmt.Println("① expand：加新列（可空）+ 部署双写代码")
	s.newColumn, s.dualWrite, s.phase = true, true, "expanded"
	fmt.Printf("   schema=%s old=%v new=%v dualWrite=%v\n", s.phase, s.oldColumn, s.newColumn, s.dualWrite)
	fmt.Println("   新写入会同时写两列；历史 8 行仍是 NULL，等下一步回填")

	fmt.Println("\n② migrate：分批回填历史行（batch=3，可重入、可断点续跑）")
	const batch = 3
	filled := 0
	for start := 0; start < len(rows); start += batch {
		end := start + batch
		if end > len(rows) {
			end = len(rows)
		}
		changed := backfill(rows, start, end)
		filled += changed
		fmt.Printf("   batch %d-%d 写入 %d 行，累计 %d/%d\n", start+1, end, changed, filled, len(rows))
	}
	again := backfill(rows, 0, batch)
	nullNew, mismatch := verify(rows)
	fmt.Printf("   重跑第一批写入 %d 行（幂等）；校验 null_new=%d mismatch=%d\n", again, nullNew, mismatch)

	fmt.Println("\n③ 非法顺序：回填后、切读前就想 contract")
	if !canContract(s) {
		fmt.Println("   REFUSED：旧代码仍在读/写 email 列，删列会让它立刻报 1054 Unknown column")
	}

	fmt.Println("\n④ 切读：读走新列，双写继续（仍可退回到读旧列）")
	s.phase = "read-new"
	fmt.Printf("   schema=%s read=new dualWrite=%v\n", s.phase, s.dualWrite)

	fmt.Println("\n⑤ 停旧写：旧列不再写入（回滚开始变贵的点）")
	s.dualWrite, s.phase = false, "write-old-off"
	fmt.Println("   ⚠ 此后新写入的行旧列为 NULL，回退到旧代码前必须先把新列补回旧列")

	fmt.Println("\n⑥ contract：删旧列（不可逆，必须等旧代码下线 + 回滚窗口结束 + 有备份）")
	if canContract(s) {
		s.oldColumn, s.phase = false, "contracted"
	}
	fmt.Printf("   schema=%s old=%v new=%v\n", s.phase, s.oldColumn, s.newColumn)

	fmt.Println("\n回填耗时估算（按 5,000 行/秒）：")
	for _, n := range []int{1_000_000, 100_000_000, 1_000_000_000} {
		sec := float64(n) / 5000
		if sec < 3600 {
			fmt.Printf("   %d 行 → %.1f 分钟\n", n, sec/60)
		} else {
			fmt.Printf("   %d 行 → %.1f 小时\n", n, sec/3600)
		}
	}
}