package main

// 原理版演示：水位（watermark）增量抽取 + 业务主键幂等 upsert。
// 数据：一张订单源表，round1 是 2026-12-01 的三行，round2 是 2026-12-02
// 的全表状态（1003 被取消、新增 1004）。
//
// 关键设计：水位在【加载成功之后】才提交——模拟"加载成功、水位没来得及
// 提交就崩溃"的情况，重跑会抽出同一批数据，看幂等加载与追加写的差别。

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"time"
)

type order struct {
	ID        int
	Amount    float64
	Status    string
	UpdatedAt time.Time
}

func mustParse(t string) time.Time {
	v, err := time.Parse(time.RFC3339, t)
	if err != nil {
		panic(err)
	}
	return v
}

// extract：只取 updated_at 严格大于水位的行（增量抽取的全部逻辑）
func extract(rows []order, watermark time.Time) []order {
	var out []order
	for _, r := range rows {
		if r.UpdatedAt.After(watermark) {
			out = append(out, r)
		}
	}
	return out
}

func maxUpdated(rows []order) time.Time {
	var m time.Time
	for _, r := range rows {
		if r.UpdatedAt.After(m) {
			m = r.UpdatedAt
		}
	}
	return m
}

func loadCSV(path string) []order {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		panic(err)
	}
	var out []order
	for _, rec := range recs[1:] { // 跳过表头 id,amount,status,updated_at
		id, _ := strconv.Atoi(rec[0])
		amt, _ := strconv.ParseFloat(rec[1], 64)
		out = append(out, order{ID: id, Amount: amt, Status: rec[2], UpdatedAt: mustParse(rec[3])})
	}
	return out
}

func main() {
	var watermark time.Time            // 水位：上次抽到的最大 updated_at
	upsert := map[int]order{}          // 幂等加载：按业务主键覆盖
	var appendRows []order             // 追加写（反面教材）
	var committed []time.Time          // 已提交的水位历史

	run := func(label, src string) {
		src1 := loadCSV(src)
		batch := extract(src1, watermark)
		fmt.Printf("[%s] 水位=%s 抽到 %d 行:", label, watermark.Format(time.RFC3339), len(batch))
		for _, r := range batch {
			fmt.Printf(" %d(%s)", r.ID, r.Status)
		}
		// 加载：upsert 与 append 各写一份，对照结果
		for _, r := range batch {
			upsert[r.ID] = r
			appendRows = append(appendRows, r)
		}
		committed = append(committed, maxUpdated(batch))
		watermark = maxUpdated(batch) // 加载成功后才提交水位
		fmt.Printf(" | upsert表=%d行 append表=%d行 新水位=%s\n",
			len(upsert), len(appendRows), watermark.Format(time.RFC3339))
	}

	rerun := func(label, src string) { // 崩溃重跑：水位用【上一轮已提交】的旧值
		wm := committed[len(committed)-2] // 回退到崩溃前最后一次成功提交的水位
		batch := extract(loadCSV(src), wm)
		fmt.Printf("[%s] 重跑窗口 水位=%s 又抽到 %d 行:", label, wm.Format(time.RFC3339), len(batch))
		for _, r := range batch {
			fmt.Printf(" %d(%s)", r.ID, r.Status)
		}
		for _, r := range batch {
			upsert[r.ID] = r
			appendRows = append(appendRows, r)
		}
		fmt.Printf(" | upsert表=%d行 append表=%d行\n", len(upsert), len(appendRows))
	}

	run("第一轮 全量起步", "source_round1.csv")
	run("第二轮 增量", "source_round2.csv")
	rerun("重跑（模拟加载成功、水位未提交即崩溃）", "source_round2.csv")

	// 对账：两套目标表的金额合计
	var sumUpsert, sumAppend float64
	for _, r := range upsert {
		sumUpsert += r.Amount
	}
	for _, r := range appendRows {
		sumAppend += r.Amount
	}
	fmt.Printf("对账：upsert 合计 %.2f 元 / append 合计 %.2f 元（源表实际 4 行 %.2f 元）\n",
		sumUpsert, sumAppend, 129.00+58.50+260.00+99.00)
}
