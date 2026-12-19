// 原理版：用 Go 手写一个迷你列存表，实测「分区裁剪 / 行组统计裁剪 / 列裁剪 / 小文件」
// 各自省下多少字节。不依赖 Hive、不联网，也不模拟 Hive 的 SQL 解析。
//
// 自造文件格式（模仿 ORC / Parquet 的 footer + 列块 + 统计信息）：
// MAGIC | 每个 row group 的每列一段 zlib 压缩字节 ... | footer(JSON) | footer_len(8B)
// footer 记录每个 row group 的字节偏移、每列 [min, max, nulls]，
// 于是「只进需要的分区目录、跳掉不命中的 row group、只读需要的列」都能真实测出来。
package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const magic = "MCOL\x01"

var cols = []string{"order_id", "user_id", "dt", "status", "channel", "amount", "ts", "payload"}

type Row struct {
	OrderID, UserID, Dt, Status, Channel, Amount, Ts, Payload any
}

type Block struct {
	Rows  int                 `json:"rows"`
	Cols  map[string][2]int64 `json:"cols"`  // 列名 -> [字节偏移, 压缩后长度]
	Stats map[string][]any    `json:"stats"` // 列名 -> [min, max, nulls]
}

type Footer struct {
	Rows   int      `json:"rows"`
	RgRows int      `json:"rg_rows"`
	Cols   []string `json:"cols"`
	Blocks []Block  `json:"blocks"`
}

type Table struct {
	Files, Rgs, Parts, Rows, Raw, Comp, CSV, CSVZlib int
	Bytes                                            int64
}

func genRows(dt string, n int) []Row {
	statuses, channels := []string{"paid", "paid", "paid", "refunded", "created"}, []string{"app", "web", "mini"}
	rows := make([]Row, n)
	for i := 0; i < n; i++ {
		sec := 12*3600 + i
		payload := fmt.Sprintf("sku=%d;camp=%d;device=ios-17;ip=10.%d.%d.%d;", i%977, i%31, (i>>8)%255, i%255, (i*3)%255)
		if len(payload) > 72 {
			payload = payload[:72]
		}
		rows[i] = Row{
			fmt.Sprintf("o%s%07d", dt[5:7]+dt[8:10], i), 100000 + (i*7919)%500000, dt,
			statuses[i%5], channels[i%3], 100 + i*7,
			fmt.Sprintf("%s %02d:%02d:%02d", dt, sec/3600, (sec%3600)/60, sec%60), payload,
		}
	}
	return rows
}

func val(r Row, c string) any {
	switch c {
	case "order_id":
		return r.OrderID
	case "user_id":
		return r.UserID
	case "dt":
		return r.Dt
	case "status":
		return r.Status
	case "channel":
		return r.Channel
	case "amount":
		return r.Amount
	case "ts":
		return r.Ts
	default:
		return r.Payload
	}
}

func less(a, b any) bool {
	if x, ok := a.(int); ok {
		return x < b.(int)
	}
	return a.(string) < b.(string)
}

func writeFile(path string, rows []Row, rgRows int) (raw, comp int) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	f.WriteString(magic)
	var blocks []Block
	for i := 0; i < len(rows); i += rgRows {
		end := min(i+rgRows, len(rows))
		blk := Block{Rows: end - i, Cols: map[string][2]int64{}, Stats: map[string][]any{}}
		for _, c := range cols {
			vals := make([]any, end-i)
			for j, r := range rows[i:end] {
				vals[j] = val(r, c)
			}
			buf, _ := json.Marshal(vals)
			off, _ := f.Seek(0, io.SeekCurrent)
			zw := zlib.NewWriter(f)
			zw.Write(buf)
			zw.Close()
			after, _ := f.Seek(0, io.SeekCurrent)
			raw += len(buf)
			comp += int(after - off)
			blk.Cols[c] = [2]int64{off, after - off}
			blk.Stats[c] = statOf(vals)
		}
		blocks = append(blocks, blk)
	}
	fb, _ := json.Marshal(Footer{Rows: len(rows), RgRows: rgRows, Cols: cols, Blocks: blocks})
	f.Write(fb)
	var n [8]byte
	binary.LittleEndian.PutUint64(n[:], uint64(len(fb)))
	f.Write(n[:])
	return raw, comp
}

func statOf(vals []any) []any {
	var mn, mx any
	nulls := 0
	for _, v := range vals {
		if v == nil {
			nulls++
			continue
		}
		if mn == nil || less(v, mn) {
			mn = v
		}
		if mx == nil || less(mx, v) {
			mx = v
		}
	}
	return []any{mn, mx, nulls}
}

func buildTable(root string, days, rowsPerDay, filesPerPart, rgRows int, shuffled bool) Table {
	var all []Row
	for d := 0; d < days; d++ {
		all = append(all, genRows(fmt.Sprintf("2026-10-%02d", d+1), rowsPerDay)...)
	}
	if shuffled { // 打乱 amount：拆掉「行号↔金额」相关性，min/max 失效
		amounts := make([]int, len(all))
		for i, r := range all {
			amounts[i] = r.Amount.(int)
		}
		sort.Ints(amounts)
		for k := range all {
			all[k].Amount = amounts[(k*7919+13)%len(amounts)]
		}
	}
	var sb strings.Builder
	for _, r := range all {
		for j, c := range cols {
			if j > 0 {
				sb.WriteByte(',')
			}
			fmt.Fprint(&sb, val(r, c))
		}
		sb.WriteByte('\n')
	}
	st := Table{Rows: len(all), Parts: days, CSV: sb.Len(), CSVZlib: zlibLen([]byte(sb.String()))}
	for d := 0; d < days; d++ {
		dt := fmt.Sprintf("2026-10-%02d", d+1)
		var rows []Row
		for _, r := range all {
			if r.Dt == dt {
				rows = append(rows, r)
			}
		}
		part := filepath.Join(root, "dt="+dt)
		os.MkdirAll(part, 0o755)
		step := (len(rows) + filesPerPart - 1) / filesPerPart
		for fi := 0; fi < filesPerPart; fi++ {
			lo, hi := fi*step, min((fi+1)*step, len(rows))
			if lo >= hi {
				continue
			}
			r, c := writeFile(filepath.Join(part, fmt.Sprintf("part-%03d.mcol", fi)), rows[lo:hi], rgRows)
			st.Raw, st.Comp, st.Files = st.Raw+r, st.Comp+c, st.Files+1
			st.Rgs += (hi - lo + rgRows - 1) / rgRows
		}
	}
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(p, ".mcol") {
			st.Bytes += info.Size()
		}
		return nil
	})
	return st
}

func zlibLen(b []byte) int {
	var n countingWriter
	zw := zlib.NewWriter(&n)
	zw.Write(b)
	zw.Close()
	return n.n
}

type countingWriter struct{ n int }

func (c *countingWriter) Write(p []byte) (int, error) { c.n += len(p); return len(p), nil }

func readFooter(f *os.File) (Footer, int64) {
	var fi Footer
	st, _ := f.Stat()
	var n [8]byte
	f.ReadAt(n[:], st.Size()-8)
	fn := int64(binary.LittleEndian.Uint64(n[:]))
	buf := make([]byte, fn)
	f.ReadAt(buf, st.Size()-8-fn)
	if err := json.Unmarshal(buf, &fi); err != nil {
		panic(err)
	}
	return fi, fn + 8
}

type Scan struct {
	Files, RgsTotal, RgsScanned, Bytes, RowsSeen, RowsMatched int
	Ms                                                        float64
}

func scan(root string, days, whereDays map[string]bool, amountMin *int, need []string, useStats bool) Scan {
	st := Scan{}
	filt := map[string]bool{}
	if amountMin != nil {
		filt["amount"] = true
	}
	if whereDays != nil {
		filt["dt"] = true
	}
	t0 := time.Now()
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		dt := strings.SplitN(e.Name(), "=", 2)[1]
		if days != nil && !days[dt] { // ① 分区裁剪：目录都不进
			continue
		}
		names, _ := os.ReadDir(filepath.Join(root, e.Name()))
		for _, ne := range names {
			st.Files++
			f, _ := os.Open(filepath.Join(root, e.Name(), ne.Name()))
			fi, _ := readFooter(f)
			for _, b := range fi.Blocks {
				st.RgsTotal++
				if useStats && amountMin != nil && int(b.Stats["amount"][1].(float64)) < *amountMin {
					continue // ② 整块跳过
				}
				st.RgsScanned++
				loaded := map[string][]any{}
				for _, c := range need { // ③ 只读需要的列块
					pos := b.Cols[c]
					buf := make([]byte, pos[1])
					f.ReadAt(buf, pos[0])
					st.Bytes += int(pos[1])
					if filt[c] {
						zr, _ := zlib.NewReader(bytes.NewReader(buf))
						raw, _ := io.ReadAll(zr)
						zr.Close()
						var vals []any
						json.Unmarshal(raw, &vals)
						loaded[c] = vals
					}
				}
				if len(filt) == 0 {
					st.RowsSeen += b.Rows
					continue
				}
				for i := 0; i < b.Rows; i++ {
					if whereDays != nil {
						if _, ok := whereDays[loaded["dt"][i].(string)]; !ok {
							continue
						}
					}
					if amountMin != nil && int(loaded["amount"][i].(float64)) < *amountMin {
						continue
					}
					st.RowsMatched++
				}
			}
			f.Close()
		}
	}
	st.Ms = float64(time.Since(t0).Microseconds()) / 1000.0
	return st
}

func planOnly(root string, days map[string]bool) (files int, fbytes int64, ms float64) {
	t0 := time.Now()
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if !days[strings.SplitN(e.Name(), "=", 2)[1]] {
			continue
		}
		names, _ := os.ReadDir(filepath.Join(root, e.Name()))
		for _, ne := range names {
			files++
			f, _ := os.Open(filepath.Join(root, e.Name(), ne.Name()))
			_, fb := readFooter(f)
			fbytes += fb
			f.Close()
		}
	}
	return files, fbytes, float64(time.Since(t0).Microseconds()) / 1000.0
}

func best(fn func() Scan) Scan {
	best, times := Scan{}, []float64{}
	for i := 0; i < 5; i++ {
		r := fn()
		times = append(times, r.Ms)
		best = r
	}
	sort.Float64s(times)
	best.Ms = times[len(times)/2]
	return best
}

func fmtBytes(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.2f MB", float64(n)/1024/1024)
	}
	return fmt.Sprintf("%.1f KB", float64(n)/1024)
}

func width(s string) int {
	n := 0
	for _, c := range s {
		if c > 127 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func pad(s string, w int) string { // 左对齐
	if width(s) < w {
		return s + strings.Repeat(" ", w-width(s))
	}
	return s
}

func rpad(s string, w int) string { // 右对齐
	if width(s) < w {
		return strings.Repeat(" ", w-width(s)) + s
	}
	return s
}

func daySet(from, to int) map[string]bool {
	m := map[string]bool{}
	for d := from; d <= to; d++ {
		m[fmt.Sprintf("2026-10-%02d", d)] = true
	}
	return m
}

func main() {
	base, _ := os.MkdirTemp("", "minihive-")
	defer os.RemoveAll(base)
	t0 := time.Now()
	A := buildTable(filepath.Join(base, "clustered"), 30, 16000, 4, 400, false)
	B := buildTable(filepath.Join(base, "shuffled"), 30, 16000, 4, 400, true)
	C := buildTable(filepath.Join(base, "smallfiles"), 30, 16000, 40, 400, false)
	fmt.Printf("建表 %.1fs：三张表同数据量（%s 行 / %d 个分区）\n", time.Since(t0).Seconds(), comma(A.Rows), A.Parts)
	for _, d := range []struct {
		name string
		t    Table
		per  int
	}{{"A 聚簇", A, 4}, {"B 金额打乱", B, 4}, {"C 小文件", C, 40}} {
		fmt.Printf("  表 %s：%d 分区 × %2d 文件 = %4d 文件 / %4d row group / 单文件均 %5d 行 / %s\n",
			pad(d.name, 12), d.t.Parts, d.per, d.t.Files, d.t.Rgs, d.t.Rows/d.t.Files, fmtBytes(d.t.Bytes))
	}
	fmt.Println("\n压缩阶梯（同一份 480,000 行数据，8 列）")
	fmt.Println(pad("形态", 26) + rpad("字节", 10) + rpad("相对 CSV", 11))
	for _, x := range []struct {
		name string
		n    int64
	}{{"行存 CSV 未压缩", int64(A.CSV)}, {"行存 CSV + zlib", int64(A.CSVZlib)},
		{"列存 JSON 未压缩", int64(A.Raw)}, {"列存 JSON + 每列 zlib", int64(A.Comp)}} {
		fmt.Println(pad(x.name, 26) + rpad(fmtBytes(x.n), 10) + rpad(fmt.Sprintf("%.2fx", float64(A.CSV)/float64(x.n)), 11))
	}
	dts5, dts1, amin := daySet(5, 9), daySet(7, 7), 100000
	root := filepath.Join(base, "clustered")
	v1 := best(func() Scan { return scan(root, nil, nil, nil, cols, true) })
	v15 := best(func() Scan { return scan(root, dts5, nil, nil, cols, true) })
	v1d := best(func() Scan { return scan(root, dts1, nil, nil, cols, true) })
	v3 := best(func() Scan { return scan(root, dts5, nil, &amin, cols, true) })
	cols2 := []string{"order_id", "amount"}
	v4 := best(func() Scan { return scan(root, dts5, nil, &amin, cols2, true) })
	fmt.Println("\n查询：WHERE dt BETWEEN '2026-10-05' AND '2026-10-09' AND amount >= 100000")
	fmt.Println(pad("方案", 30) + rpad("文件", 5) + rpad("扫描 row group", 15) + rpad("读取字节", 10) + rpad("耗时", 8) + rpad("相对①", 7))
	type named struct {
		name string
		s    Scan
	}
	for _, x := range []named{{"① 全表 + 全列", v1}, {"② + 分区裁剪 5/30 天", v15}, {"③ + row group 统计裁剪", v3},
		{"④ + 列裁剪 2/8 列", v4}, {"②b 只查 1 天（分区裁剪 1/30）", v1d}} {
		fmt.Println(pad(x.name, 30) + rpad(strconv.Itoa(x.s.Files), 5) +
			rpad(fmt.Sprintf("%d/%d", x.s.RgsScanned, x.s.RgsTotal), 15) + rpad(fmtBytes(int64(x.s.Bytes)), 10) +
			rpad(fmt.Sprintf("%.1fms", x.s.Ms), 8) + rpad(fmt.Sprintf("%.1fx", float64(v1.Bytes)/float64(x.s.Bytes)), 7))
	}
	fmt.Println("\n裁剪是否改变结果（同一查询，两种读法）：")
	full := scan(root, nil, dts5, &amin, []string{"dt", "amount"}, false)
	pruned := scan(root, dts5, dts5, &amin, []string{"dt", "amount"}, true)
	same := "不一致"
	if full.RowsMatched == pruned.RowsMatched {
		same = "一致"
	}
	fmt.Printf("  全表逐块过滤 = %s 行；分区+统计裁剪 = %s 行 -> %s（读字节 %s vs %s）\n",
		comma(full.RowsMatched), comma(pruned.RowsMatched), same, fmtBytes(int64(full.Bytes)), fmtBytes(int64(pruned.Bytes)))
	vB := best(func() Scan { return scan(filepath.Join(base, "shuffled"), dts5, nil, &amin, cols, true) })
	fmt.Printf("\n同一条 ③ 查询，换成金额随机打散的表 B（统计信息还在，只是区间不紧）：\n  表 A 聚簇：扫 %d/%d 块，读 %s\n  表 B 打乱：扫 %d/%d 块，读 %s -> 是 A 的 %.1f 倍\n",
		v3.RgsScanned, v3.RgsTotal, fmtBytes(int64(v3.Bytes)), vB.RgsScanned, vB.RgsTotal,
		fmtBytes(int64(vB.Bytes)), float64(vB.Bytes)/float64(v3.Bytes))
	pAf, pAb, pAm := planOnly(root, dts5)
	pCf, pCb, pCm := planOnly(filepath.Join(base, "smallfiles"), dts5)
	sA := best(func() Scan { return scan(root, dts5, nil, nil, []string{"amount"}, true) })
	sC := best(func() Scan { return scan(filepath.Join(base, "smallfiles"), dts5, nil, nil, []string{"amount"}, true) })
	fmt.Printf("\n小文件：同样 5 天数据（%s 行、%d / %d 个 row group）\n", comma(A.Rows/6), sA.RgsScanned, sC.RgsScanned)
	fmt.Printf("  表 A：规划 %4d 文件 %5.1f ms（footer %s）；扫描 %4.1f ms / 读 %s\n", pAf, pAm, fmtBytes(pAb), sA.Ms, fmtBytes(int64(sA.Bytes)))
	fmt.Printf("  表 C：规划 %4d 文件 %5.1f ms（footer %s）；扫描 %4.1f ms / 读 %s\n", pCf, pCm, fmtBytes(pCb), sC.Ms, fmtBytes(int64(sC.Bytes)))
	fmt.Printf("  每多一个文件的本地文件系统开销 ≈ %.0f µs（open + 读 footer）\n", (pCm-pAm)/float64(pCf-pAf)*1000)
	fmt.Printf("  本地扫描慢 %.1f 倍；换成对象存储 10 ms/GET：表 C 光取 %d 个 footer 要 %.1f s，表 A 只要 %.1f s\n",
		sC.Ms/sA.Ms, pCf, float64(pCf)*10/1000, float64(pAf)*10/1000)
}

func comma(n int) string {
	s := strconv.Itoa(n)
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out)
}
