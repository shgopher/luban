// 生成 59.5 的示例数据：固定输入、固定输出，换机器重跑结果一致。
// 用法：go run main.go <输出目录>（默认当前目录）
package main

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"
)

var cst = time.FixedZone("CST", 8*3600)

// 20 个需求的前置时间（分钟）：合计 275640 = 4594h，P50 9.7d，P85 10.3d，最长 11.3d
var ltMin = []int{11400, 11900, 12300, 12600, 12850, 13100, 13300, 13500, 13732,
	13960, 13976, 14040, 14120, 14260, 14470, 14690, 14820, 14900, 15450, 16272}

// 被打回过的 7 个需求（1 基编号）
var rework = map[int]bool{4: true, 7: true, 9: true, 12: true, 14: true, 17: true, 19: true}

type step struct {
	from, to string
	min      int
}

func ts(t time.Time) string { return t.Format("2006-01-02T15:04:05-07:00") }

func write(dir, name string, rows [][]string) {
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		panic(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write([]string{"id", "ts", "from_state", "to_state", "source"})
	w.WriteAll(rows)
	fmt.Println(name, len(rows), "rows")
}

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	var base, bulk, noRework [][]string
	for i := 1; i <= 20; i++ {
		idx, lt := i-1, ltMin[i-1]
		ana, dev, fix, rev, tst, retest := 240, 1440, 0, 120, 780, 0
		if i == 3 {
			ana = 180 // 分析少 60 分钟，让增值合计正好 56580 分钟 = 943h
		}
		if rework[i] {
			fix, retest = 360, 360
		}
		vat := ana + dev + fix + rev + tst + retest
		wait := lt - vat
		// 等待拆 4 段：等排期 60%、等评审 10%、等测试 8%、等发布 22%（余数归最后一段）
		w1 := int(math.Round(float64(wait) * 0.60))
		w2 := int(math.Round(float64(wait) * 0.10))
		w3 := int(math.Round(float64(wait) * 0.08))
		w4 := wait - w1 - w2 - w3
		start := time.Date(2026, 9, 7, 9, 0, 0, 0, cst).
			AddDate(0, 0, (idx/3)*7+(idx%3)*2).Add(time.Duration((idx*3)%6) * time.Hour)
		steps := []step{
			{"提出", "分析", ana}, {"分析", "就绪", w1}, {"就绪", "开发中", dev},
			{"开发中", "待评审", w2}, {"待评审", "评审中", rev}, {"评审中", "待测试", w3},
			{"待测试", "测试中", tst},
		}
		if rework[i] {
			steps = append(steps, step{"测试中", "开发中", fix}, step{"开发中", "测试中", retest})
		}
		steps = append(steps, step{"测试中", "待发布", w4}, step{"待发布", "已发布", 0})
		id, t := fmt.Sprintf("R%02d", i), start
		for _, s := range steps {
			row := []string{id, ts(t), s.from, s.to, "platform"}
			base = append(base, row)
			isRework := (s.from == "测试中" && s.to == "开发中") || (s.from == "开发中" && s.to == "测试中")
			if !(rework[i] && isRework) {
				noRework = append(noRework, row) // 平台不记打回：删掉两条回流迁移
			}
			t = t.Add(time.Duration(s.min) * time.Minute)
		}
		// 批量拖拽对照组：每个需求上线后一次性拖两下，共 6 分钟，全部标 manual
		drag := time.Date(2026, 10, 30, 17, 0, 0, 0, cst).Add(time.Duration((i-1)*6) * time.Minute)
		bulk = append(bulk,
			[]string{id, ts(drag), "提出", "开发中", "manual"},
			[]string{id, ts(drag.Add(6 * time.Minute)), "开发中", "已发布", "manual"})
	}
	write(dir, "transitions.csv", base)
	write(dir, "transitions_bulk.csv", bulk)
	write(dir, "transitions_no_rework.csv", noRework)
}
