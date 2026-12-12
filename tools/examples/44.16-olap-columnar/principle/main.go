// 44.16 原理版：同一批逻辑数据按行摆放 / 按列摆放，各要读多少字节。
// 数据由本程序确定性生成；生产版 MySQL 与 ClickHouse 读同一份 CSV。
package main

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	rows      = 1_000_000
	blockSize = 8192
	layout    = "2006-01-02 15:04:05"
)

var cities = [6]string{"北京", "上海", "广州", "深圳", "成都", "杭州"}

var cutoff = time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)

func generate(path string) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 1<<20)
	defer w.Flush()
	fmt.Fprintln(w, "id,uid,amt,city,ts,flag")
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= rows; i++ {
		ts := base.Add(time.Duration(i-1) * 30 * time.Second)
		cents := (i*7919)%100000 + 100
		fmt.Fprintf(w, "%d,%d,%d.%02d,%s,%s,%d\n",
			i, i%50000+1, cents/100, cents%100, cities[i%6], ts.Format(layout), i%7/6)
	}
}

func analyze(path string) {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	st, _ := f.Stat()
	r := csv.NewReader(bufio.NewReaderSize(f, 1<<20))
	r.FieldsPerRecord = 6
	header, err := r.Read()
	if err != nil || strings.Join(header, ",") != "id,uid,amt,city,ts,flag" {
		panic("bad CSV header")
	}
	col := make([]int64, 6) // id uid amt city ts flag 各自字节数
	blockCol := make([]int64, 6)
	blockMaxTS := cutoff.Add(-time.Second)
	rowsInBlock, queryBytes, skipBytes, blocks, skipped := 0, int64(0), int64(0), 0, 0
	flush := func() {
		if rowsInBlock == 0 {
			return
		}
		blocks++
		if blockMaxTS.Before(cutoff) { // 这一块的 ts 全都小于过滤条件，整块跳过
			skipped++
			skipBytes += blockCol[2] + blockCol[3] + blockCol[4]
		} else {
			queryBytes += blockCol[2] + blockCol[3] + blockCol[4]
		}
		blockCol = make([]int64, 6)
		rowsInBlock = 0
		blockMaxTS = cutoff.Add(-time.Second)
	}
	for {
		rec, err := r.Read()
		if err != nil {
			break
		}
		for j, v := range rec {
			col[j] += int64(len(v))
			blockCol[j] += int64(len(v))
		}
		ts, err := time.ParseInLocation(layout, rec[4], time.UTC)
		if err != nil {
			panic(err)
		}
		if ts.After(blockMaxTS) {
			blockMaxTS = ts
		}
		rowsInBlock++
		if rowsInBlock == blockSize {
			flush()
		}
	}
	flush()
	totalCol := int64(0)
	for _, b := range col {
		totalCol += b
	}
	fmt.Printf("rows=%d csv_row_bytes=%d csv_col_bytes=%d\n", rows, st.Size(), totalCol)
	fmt.Printf("列字节 id=%d uid=%d amt=%d city=%d ts=%d flag=%d\n", col[0], col[1], col[2], col[3], col[4], col[5])
	fmt.Printf("查询 city+sum(amt) WHERE ts>=2026-07-01：不跳块读=%d B；按 ts 排序后 min/max 跳块读=%d B（%d/%d 块跳过）\n",
		col[2]+col[3]+col[4], queryBytes, skipped, blocks)
	_ = skipBytes
}

func main() {
	path := "/tmp/orders4416.csv"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		generate(path)
	}
	analyze(path)
}
