// 生产版测量程序：灌 3 个租户的 16 维向量，量 IVF 召回、前/后过滤与分区过滤。
// 这里的向量是确定性「替身编码器」：每个租户一个中心 + 固定种子的噪声，
// 用来把索引行为讲清楚；生产里把 genVec 换成 embedding 模型输出，SQL 不用改。
package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const dim = 16

var tenants = []string{"A", "B", "C"}

func center(t string) []float64 {
	v := make([]float64, dim)
	switch t {
	case "A":
		v[0] = 1
	case "B":
		v[1] = 1
	case "C":
		v[2] = 1
	}
	return v
}

func normalize(v []float32) {
	var s float64
	for _, x := range v {
		s += float64(x) * float64(x)
	}
	if s == 0 {
		return
	}
	n := float32(math.Sqrt(s))
	for i := range v {
		v[i] /= n
	}
}

// genVec：租户中心 + 高斯噪声，再归一化到单位向量（余弦距离只看方向）。
func genVec(t string, seed int64) []float32 {
	r := rand.New(rand.NewSource(seed))
	c := center(t)
	v := make([]float32, dim)
	for i := range v {
		v[i] = float32(c[i] + r.NormFloat64()*0.24)
	}
	normalize(v)
	return v
}

// boundaryVec 造一条「更像租户 A、但查询发起方是租户 B」的查询：
// 全局 top-10 会被 A 占满，正好用来演示后过滤为什么拿不到 B 的结果。
func boundaryVec() []float32 {
	v := make([]float32, dim)
	v[0], v[1] = 0.90, 0.20
	normalize(v)
	return v
}

func vecLit(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%.6f", x)
	}
	b.WriteByte(']')
	return b.String()
}

func die(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "失败：", err)
		os.Exit(1)
	}
}

func queryIDs(ctx context.Context, conn *pgx.Conn, sql string, args ...any) []int64 {
	rows, err := conn.Query(ctx, sql, args...)
	die(err)
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		die(rows.Scan(&id))
		out = append(out, id)
	}
	die(rows.Err())
	return out
}

func p50(ls []time.Duration) time.Duration {
	if len(ls) == 0 {
		return 0
	}
	s := append([]time.Duration{}, ls...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[len(s)/2]
}

func recall(truth, got []int64) (int, int) {
	set := map[int64]bool{}
	for _, id := range got {
		set[id] = true
	}
	hit := 0
	for _, id := range truth {
		if set[id] {
			hit++
		}
	}
	return hit, len(truth)
}

func load(ctx context.Context, conn *pgx.Conn, per int) {
	start := time.Now()
	batch := 500
	for ti, t := range tenants {
		for i := 0; i < per; i += batch {
			end := i + batch
			if end > per {
				end = per
			}
			var sb strings.Builder
			fmt.Fprintf(&sb, "INSERT INTO docs4418 (tenant, body, emb) VALUES ")
			args := make([]any, 0, (end-i)*3)
			for j := i; j < end; j++ {
				if j > i {
					sb.WriteByte(',')
				}
				n := len(args)
				fmt.Fprintf(&sb, "($%d,$%d,$%d::vector)", n+1, n+2, n+3)
				args = append(args, t, fmt.Sprintf("租户%s 文档%05d", t, j), vecLit(genVec(t, int64(441800+ti*100000+j))))
			}
			_, err := conn.Exec(ctx, sb.String(), args...)
			die(err)
		}
	}
	var cnt int
	die(conn.QueryRow(ctx, "SELECT count(*) FROM docs4418").Scan(&cnt))
	fmt.Printf("灌入 %d 个租户 × %d 条 = %d 条，耗时 %s；表内现有 %d 条\n",
		len(tenants), per, len(tenants)*per, time.Since(start).Round(time.Millisecond), cnt)
}

func exactB(ctx context.Context, conn *pgx.Conn, queries [][]float32, k int) [][]int64 {
	_, err := conn.Exec(ctx, "SET enable_indexscan=off")
	die(err)
	out := make([][]int64, len(queries))
	for i, q := range queries {
		out[i] = queryIDs(ctx, conn,
			"SELECT id FROM docs4418 WHERE tenant='B' ORDER BY emb <=> $1::vector LIMIT $2", vecLit(q), k)
	}
	_, err = conn.Exec(ctx, "SET enable_indexscan=on")
	die(err)
	return out
}

func measure(ctx context.Context, conn *pgx.Conn, table string, queries [][]float32, truth [][]int64, k int) (time.Duration, float64) {
	var lat []time.Duration
	hit, got := 0, 0
	for i, q := range queries {
		start := time.Now()
		ids := queryIDs(ctx, conn,
			fmt.Sprintf("SELECT id FROM %s WHERE tenant='B' ORDER BY emb <=> $1::vector LIMIT $2", table), vecLit(q), k)
		lat = append(lat, time.Since(start))
		h, g := recall(truth[i], ids)
		hit += h
		got += g
	}
	return p50(lat), float64(hit) / float64(got)
}

func main() {
	dsn := flag.String("dsn", "postgres://postgres:luban4418@127.0.0.1:55418/vlab?default_query_exec_mode=simple_protocol", "连接串")
	mode := flag.String("mode", "load", "load / recall / filter")
	per := flag.Int("per", 4000, "每个租户灌多少条")
	queries := flag.Int("queries", 20, "评测查询数")
	k := flag.Int("k", 10, "top-k")
	flag.Parse()

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, *dsn)
	die(err)
	defer conn.Close(ctx)

	switch *mode {
	case "load":
		load(ctx, conn, *per)
	case "recall":
		qs := make([][]float32, *queries)
		for i := range qs {
			qs[i] = genVec("B", int64(9000+i))
		}
		truth := exactB(ctx, conn, qs, *k)
		_, err = conn.Exec(ctx, "SET enable_seqscan=off")
		die(err)
		fmt.Printf("表 docs4418，查询 %d 条，租户 B，top-%d，标准答案=关索引全表扫\n", *queries, *k)
		fmt.Printf("%-10s %-8s %-14s %-10s\n", "索引", "参数", "p50延迟ms", "recall@10")
		for _, p := range []int{1, 3, 8} {
			_, err = conn.Exec(ctx, fmt.Sprintf("SET ivfflat.probes=%d", p))
			die(err)
			lat, r := measure(ctx, conn, "docs4418", qs, truth, *k)
			fmt.Printf("%-10s %-8d %-14.2f %.3f\n", "ivfflat", p, float64(lat.Microseconds())/1000, r)
		}
		_, err = conn.Exec(ctx, "RESET enable_seqscan")
		die(err)
	case "filter":
		q := boundaryVec()
		fmt.Println("边界查询向量：", vecLit(q))
		truth := exactB(ctx, conn, [][]float32{q}, *k)
		fmt.Printf("租户 B 精确 top%d：%v\n", *k, truth[0])

		rows, err := conn.Query(ctx, `SELECT id FROM (
			SELECT id, tenant, emb <=> $1::vector AS d FROM docs4418
			ORDER BY emb <=> $1::vector LIMIT $2) t
			WHERE tenant='B' ORDER BY d`, vecLit(q), *k)
		die(err)
		var post []int64
		for rows.Next() {
			var id int64
			die(rows.Scan(&id))
			post = append(post, id)
		}
		rows.Close()
		h, _ := recall(truth[0], post)
		fmt.Printf("后过滤：全局 top%d 再筛租户 B → 剩 %d 条，命中 %d/%d\n", *k, len(post), h, len(truth[0]))

		_, err = conn.Exec(ctx, "SET enable_seqscan=off")
		die(err)
		latPre, rPre := measure(ctx, conn, "docs4418", [][]float32{q}, truth, *k)
		fmt.Printf("前过滤：WHERE tenant='B' ORDER BY ... LIMIT %d → 命中 %.3f，p50 %.2f ms\n",
			*k, rPre, float64(latPre.Microseconds())/1000)
		latPart, rPart := measure(ctx, conn, "docs4418_part", [][]float32{q}, truth, *k)
		fmt.Printf("分区过滤：docs4418_part 按租户分区 → 命中 %.3f，p50 %.2f ms\n",
			rPart, float64(latPart.Microseconds())/1000)
		_, err = conn.Exec(ctx, "RESET enable_seqscan")
		die(err)
	default:
		die(fmt.Errorf("未知 mode=%s", *mode))
	}
}
