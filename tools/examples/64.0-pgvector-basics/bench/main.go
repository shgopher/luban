// bench 只做三件事：造数据、灌进 pgvector、量 ANN 的召回与延迟。
// 造数据的向量由 30 行「中文二元组 + 哈希」编码器生成，只为让数字可复跑；
// 生产里这一列由 embedding 模型产出（640/768/1536 维），接口完全一样。
package main

import (
	"context"
	"flag"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const dim = 768

var groups = [][]string{
	{"手机", "电池", "充电宝", "续航", "快充", "充电器", "数据线", "屏幕", "耳机", "电量",
		"快充头", "无线充电", "发热", "掉电", "信号", "刷新率", "摄像头", "钢化膜", "手机壳", "充电线"},
	{"扫地机器人", "吸尘器", "拖把", "清洁", "灰尘", "地毯", "厨房", "收纳", "抹布", "除螨",
		"洗衣机", "洗碗机", "垃圾袋", "卫生间", "油烟机", "水垢", "拖地", "擦窗", "消毒", "异味"},
	{"婴儿", "奶粉", "纸尿裤", "辅食", "推车", "安全座椅", "尿布", "宝宝", "奶瓶", "湿疹",
		"孕妇", "哺乳", "早教", "玩具", "学步", "疫苗", "断奶", "米粉", "湿巾", "睡袋"},
	{"帐篷", "露营", "徒步", "登山", "睡袋", "背包", "防晒", "营地", "防潮垫", "头灯",
		"冲锋衣", "登山杖", "野餐", "折叠椅", "保温杯", "驱蚊", "雨衣", "营地灯", "水壶", "地图"},
	{"咖啡", "坚果", "牛奶", "零食", "巧克力", "茶叶", "饼干", "蜂蜜", "燕麦", "果干",
		"豆浆", "面包", "酸奶", "糖果", "黄油", "大米", "面条", "火锅底料", "辣椒酱", "橄榄油"},
	{"羽绒服", "运动鞋", "牛仔裤", "衬衫", "尺码", "面料", "卫衣", "风衣", "袜子", "帽子",
		"围巾", "手套", "拖鞋", "睡衣", "西装", "连衣裙", "T恤", "腰带", "棉服", "短裤"},
}

var templates = []string{
	"想买%[1]s，主要在%[2]s的时候用，预算不高",
	"%[1]s用了一个月，%[2]s都还好，就是有点小问题",
	"求推荐%[1]s，%[2]s要靠谱，别太贵",
	"%[1]s和%[2]s哪个更值得买",
	"家里%[1]s坏了，顺便把%[2]s也换掉",
}

// encode 把一句话变成 768 维单位向量：每个词有自己的固定方向（由哈希确定），
// 句子向量 = 各词方向相加再除长度。这跟真实 embedding 模型的用法一致
// （词有方向、句取其和），只是真实模型的词向量是训练出来的，这里是哈希造的。
func encode(text string) []float32 {
	v := make([]float32, dim)
	for _, tok := range tokenize(text) {
		for i, f := range wordVec(tok) {
			v[i] += f
		}
	}
	var sum float64
	for _, f := range v {
		sum += float64(f) * float64(f)
	}
	if n := math.Sqrt(sum); n > 0 {
		for i := range v {
			v[i] = float32(float64(v[i]) / n)
		}
	}
	return v
}

var wordCache = map[string][]float32{}

// wordVec 用 splitmix64 把「词」摊成 768 个 [-1,1] 的数，同一个词永远同一组数。
func wordVec(tok string) []float32 {
	if v, ok := wordCache[tok]; ok {
		return v
	}
	h := fnv.New64a()
	h.Write([]byte(tok))
	x := h.Sum64()
	v := make([]float32, dim)
	for i := range v {
		x += 0x9e3779b97f4a7c15
		z := x
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		z ^= z >> 31
		v[i] = float32(float64(z>>11)/float64(1<<52))*2 - 1
	}
	wordCache[tok] = v
	return v
}

func tokenize(s string) []string {
	var out []string
	runes := []rune(s)
	var ascii []rune
	flush := func() {
		if len(ascii) > 0 {
			out = append(out, strings.ToLower(string(ascii)))
			ascii = ascii[:0]
		}
	}
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'):
			ascii = append(ascii, r)
		case r >= 0x4e00 && r <= 0x9fff:
			flush()
			out = append(out, string(r))
			if i+1 < len(runes) && runes[i+1] >= 0x4e00 && runes[i+1] <= 0x9fff {
				out = append(out, string(runes[i:i+2]))
			}
		default:
			flush()
		}
	}
	flush()
	return out
}

func vecLiteral(v []float32) string {
	var b strings.Builder
	b.Grow(dim*8 + 2)
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%.5f", f)
	}
	b.WriteByte(']')
	return b.String()
}

func genCorpus(n int) (texts, cats []string, prices []int) {
	r := rand.New(rand.NewSource(64))
	for i := 0; i < n; i++ {
		g := r.Intn(len(groups))
		w := groups[g]
		a, b := w[r.Intn(len(w))], w[r.Intn(len(w))]
		tpl := templates[r.Intn(len(templates))]
		// 再补 4 个同类词：文档越长，和查询的「重叠几个词」就越有层次，
		// top-k 才有梯度；只有 2 个词的短句会让上千条文档距离几乎相同。
		extra := make([]string, 4)
		for i := range extra {
			extra[i] = w[r.Intn(len(w))]
		}
		text := fmt.Sprintf(tpl, a, b) + " " + strings.Join(extra, " ")
		// 三成文档掺一个别组的词：真实语料不会按类目分得那么干净，
		// 簇边界模糊了，ANN 才有「漏召回」的空间。
		if r.Float64() < 0.3 {
			other := groups[r.Intn(len(groups))]
			text += " " + other[r.Intn(len(other))]
		}
		p := 20 + r.Intn(1980)
		// 预算数字也进正文：真实库里没有两条完全一样的文档，
		// 文本全同会让向量完全相同，top-k 全是并列，召回率就没法算了。
		text += fmt.Sprintf(" 预算%d元", p)
		texts = append(texts, text)
		cats = append(cats, fmt.Sprintf("c%d", g+1))
		prices = append(prices, p)
	}
	return
}

// genQueries 从已有语料里挑文档，去掉价格后当查询：
// 真实场景就是用户拿一句话来搜，谁也没法保证查询和文档用词完全一样。
func genQueries(texts []string, n int) []string {
	r := rand.New(rand.NewSource(640))
	var qs []string
	for i := 0; i < n; i++ {
		// 取文档里一半的词 + 一半同类新词：既不是原文照抄（那太容易），
		// 也不是毫不相干（那算不出梯度），更像用户真实的说法。
		words := strings.Fields(texts[r.Intn(len(texts))])
		keep := words[:len(words)/2]
		g := groups[r.Intn(len(groups))]
		for i := 0; i < 3; i++ {
			keep = append(keep, g[r.Intn(len(g))])
		}
		qs = append(qs, strings.Join(keep, " ")+" 怎么选")
	}
	return qs
}

func die(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "失败：", err)
		os.Exit(1)
	}
}

func main() {
	dsn := flag.String("dsn", "postgres://postgres:luban_demo_64@127.0.0.1:55432/demo?default_query_exec_mode=simple_protocol", "连接串")
	mode := flag.String("mode", "load", "load=灌数据；recall=量召回")
	n := flag.Int("n", 20000, "灌多少条")
	k := flag.Int("k", 10, "top-k")
	qs := flag.Int("queries", 50, "用多少条查询算召回")
	param := flag.String("param", "", "索引参数，如 ivfflat:1,5,10 或 hnsw:10,40,100")
	table := flag.String("table", "docs_big", "大表名")
	debug := flag.Bool("debug", false, "打印第一条查询的标准答案与 ANN 结果")
	force := flag.Bool("force-index", false, "强制走索引（关掉 seqscan，防止优化器在参数调大后改走全表扫）")
	flag.Parse()

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, *dsn)
	die(err)
	defer conn.Close(ctx)

	switch *mode {
	case "load":
		texts, cats, prices := genCorpus(*n)
		start := time.Now()
		batch := 500
		for i := 0; i < len(texts); i += batch {
			end := i + batch
			if end > len(texts) {
				end = len(texts)
			}
			var sb strings.Builder
			fmt.Fprintf(&sb, "INSERT INTO %s (text, cat, price, emb) VALUES ", *table)
			args := make([]any, 0, (end-i)*4)
			for j := i; j < end; j++ {
				if j > i {
					sb.WriteByte(',')
				}
				fmt.Fprintf(&sb, "($%d,$%d,$%d,$%d::vector)", len(args)+1, len(args)+2, len(args)+3, len(args)+4)
				args = append(args, texts[j], cats[j], prices[j], vecLiteral(encode(texts[j])))
			}
			_, err = conn.Exec(ctx, sb.String(), args...)
			die(err)
		}
		var cnt int
		die(conn.QueryRow(ctx, "SELECT count(*) FROM "+*table).Scan(&cnt))
		fmt.Printf("灌入 %d 条，耗时 %s，当前表内 %d 条\n", len(texts), time.Since(start).Round(time.Millisecond), cnt)

	case "seed-queries":
		qs := []string{
			"手机没电了想买个充电宝",
			"扫地机器人吸不干净地毯",
			"婴儿纸尿裤哪个牌子好",
			"露营帐篷和防潮垫怎么选",
			"咖啡豆和茶叶哪个更提神",
		}
		for i, q := range qs {
			_, err = conn.Exec(ctx,
				"INSERT INTO queries (id, text, emb) VALUES ($1,$2,$3::vector) ON CONFLICT (id) DO UPDATE SET text=EXCLUDED.text, emb=EXCLUDED.emb",
				i+1, q, vecLiteral(encode(q)))
			die(err)
		}
		fmt.Printf("写入 %d 条评测查询\n", len(qs))

	case "recall":
		parts := strings.SplitN(*param, ":", 2)
		if len(parts) != 2 {
			die(fmt.Errorf("-param 要写成 索引:值1,值2，例如 ivfflat:1,5,10"))
		}
		index, values := parts[0], strings.Split(parts[1], ",")
		texts, _, _ := genCorpus(*n)
		queries := genQueries(texts, *qs)
		// 先算精确 top-k 当标准答案：关掉索引扫描，就是全表扫。
		truth := make([][]int64, len(queries))
		_, err = conn.Exec(ctx, "SET enable_indexscan=off")
		die(err)
		for i, q := range queries {
			rows, err := conn.Query(ctx, fmt.Sprintf(
				"SELECT id FROM %s ORDER BY emb <=> $1::vector LIMIT %d", *table, *k), vecLiteral(encode(q)))
			die(err)
			for rows.Next() {
				var id int64
				die(rows.Scan(&id))
				truth[i] = append(truth[i], id)
			}
			rows.Close()
		}
		_, err = conn.Exec(ctx, "SET enable_indexscan=on")
		die(err)

		if *force {
			_, err = conn.Exec(ctx, "SET enable_seqscan=off")
			die(err)
		}
		fmt.Printf("表 %s，%d 条查询，top-%d，标准答案=关索引全表扫\n", *table, len(queries), *k)
		fmt.Printf("%-10s %-8s %-12s %-10s\n", "索引", "参数", "p50延迟ms", "recall@k")
		for _, v := range values {
			switch index {
			case "ivfflat":
				_, err = conn.Exec(ctx, "SET ivfflat.probes="+v)
			case "hnsw":
				_, err = conn.Exec(ctx, "SET hnsw.ef_search="+v)
			default:
				die(fmt.Errorf("未知索引 %s", index))
			}
			die(err)
			var lat []time.Duration
			hits, got := 0, 0
			for i, q := range queries {
				start := time.Now()
				rows, err := conn.Query(ctx, fmt.Sprintf(
					"SELECT id FROM %s ORDER BY emb <=> $1::vector LIMIT %d", *table, *k), vecLiteral(encode(q)))
				die(err)
				seen := map[int64]bool{}
				for rows.Next() {
					var id int64
					die(rows.Scan(&id))
					seen[id] = true
					got++
				}
				rows.Close()
				lat = append(lat, time.Since(start))
				for _, id := range truth[i] {
					if seen[id] {
						hits++
					}
				}
			}
			if *debug {
				fmt.Println("  真值：", truth[0])
				rows, err := conn.Query(ctx, fmt.Sprintf(
					"SELECT id FROM %s ORDER BY emb <=> $1::vector LIMIT %d", *table, *k), vecLiteral(encode(queries[0])))
				die(err)
				var got0 []int64
				for rows.Next() {
					var id int64
					die(rows.Scan(&id))
					got0 = append(got0, id)
				}
				rows.Close()
				fmt.Println("  ANN ：", got0)
			}
			sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
			p50 := lat[len(lat)/2]
			fmt.Printf("%-10s %-8s %-12.2f %.3f\n", index, v,
				float64(p50.Microseconds())/1000, float64(hits)/float64(got))
		}
	}
}
