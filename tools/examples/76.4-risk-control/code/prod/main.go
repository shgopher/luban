package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

const (
	dayTTLSeconds   = 2 * 24 * 3600  // 日累计：留两天，跨日自然过期
	monthTTLSeconds = 40 * 24 * 3600 // 月累计：留 40 天，跨月自然过期
	idemTTLSeconds  = 2 * 24 * 3600  // 幂等键：与日键同寿命，重试窗口内有效
)

type Limit struct{ Single, Day, Month int64 } // 限额单位：元

type Txn struct {
	ID, Cust, Card, BizDate string
	Hour                    int
	Amt                     int64
	NewPayee                bool
}

var limits = map[string]Limit{
	"C001": {Single: 50000, Day: 200000, Month: 1000000},
	"C002": {Single: 20000, Day: 50000, Month: 200000},
	"C003": {Single: 100000, Day: 500000, Month: 5000000},
}

var gray = map[string]bool{"C002": true, "C003": true}
var white = map[string]bool{"C003": true}

// decide 只做不碰计数器的便宜检查：名单、单笔限额、行为规则。
// 日/月累计限额要在 Redis 里原子判断，见 reserve。
func decide(t Txn) (string, []string) {
	var deny, review []string
	lim := limits[t.Cust]
	if t.Card == "6222****9999" {
		deny = append(deny, "R01 黑名单-卡号")
	}
	if t.Amt > lim.Single {
		deny = append(deny, "R02 超单笔限额")
	}
	if !white[t.Cust] && gray[t.Cust] && t.Amt > 10000 {
		review = append(review, "R11 灰名单+大额")
	}
	if t.Hour < 6 && t.Amt > 10000 {
		review = append(review, "R12 深夜大额")
	}
	if t.NewPayee && t.Amt > 30000 {
		review = append(review, "R13 新对手方大额")
	}
	if len(deny) > 0 {
		return "拒绝", deny
	}
	if len(review) > 0 {
		return "复核", review
	}
	return "通过", nil
}

// reserveScript：读日/月累计 → 判限额 → 扣减 → 写幂等键，整段在 Redis 内一次执行。
// 返回 {0, 原金额} 幂等命中；{1, 当日已用} 超日限额；{2, 当月已用} 超月限额；{3, 新日累计, 新月累计} 成功
var reserveScript = redis.NewScript(`
-- KEYS[1]=日键  KEYS[2]=月键  KEYS[3]=幂等键
-- ARGV[1]=金额  ARGV[2]=日限额  ARGV[3]=月限额  后面是三个过期秒数
local done = redis.call('GET', KEYS[3])
if done then return {0, tonumber(done)} end
local amt = tonumber(ARGV[1])
local day = tonumber(redis.call('GET', KEYS[1]) or '0')
local mon = tonumber(redis.call('GET', KEYS[2]) or '0')
if day + amt > tonumber(ARGV[2]) then return {1, day} end
if mon + amt > tonumber(ARGV[3]) then return {2, mon} end
local nd = redis.call('INCRBY', KEYS[1], amt)
local nm = redis.call('INCRBY', KEYS[2], amt)
redis.call('EXPIRE', KEYS[1], ARGV[4])
redis.call('EXPIRE', KEYS[2], ARGV[5])
redis.call('SET', KEYS[3], amt, 'EX', ARGV[6])
return {3, nd, nm}
`)

// reserveNoIdemScript 故意不带幂等键，只用来对照“重试会重复扣”的失败路径
var reserveNoIdemScript = redis.NewScript(`
local amt = tonumber(ARGV[1])
local day = tonumber(redis.call('GET', KEYS[1]) or '0')
local mon = tonumber(redis.call('GET', KEYS[2]) or '0')
if day + amt > tonumber(ARGV[2]) then return {1, day} end
if mon + amt > tonumber(ARGV[3]) then return {2, mon} end
local nd = redis.call('INCRBY', KEYS[1], amt)
local nm = redis.call('INCRBY', KEYS[2], amt)
redis.call('EXPIRE', KEYS[1], ARGV[4])
redis.call('EXPIRE', KEYS[2], ARGV[5])
return {3, nd, nm}
`)

// releaseScript：下游失败时按幂等键里记的金额把额度加回去；重复调用返回 0，不会多退
var releaseScript = redis.NewScript(`
local amt = redis.call('GET', KEYS[3])
if not amt then return 0 end
amt = tonumber(amt)
local day = tonumber(redis.call('GET', KEYS[1]) or '0')
if day < amt then return -1 end
redis.call('DECRBY', KEYS[1], amt)
redis.call('DECRBY', KEYS[2], amt)
redis.call('DEL', KEYS[3])
return amt
`)

type reserveResult struct {
	status int64 // 0 幂等重放 / 1 超日限额 / 2 超月限额 / 3 成功
	a, b   int64
}

func dayKey(cust, bizDate string) string   { return "risk:day:" + cust + ":" + bizDate }
func monthKey(cust, bizDate string) string { return "risk:month:" + cust + ":" + bizDate[:6] }
func idemKey(txID string) string           { return "risk:idem:" + txID }

func reserve(rdb *redis.Client, t Txn) (reserveResult, error) {
	lim := limits[t.Cust]
	vals, err := reserveScript.Run(ctx, rdb,
		[]string{dayKey(t.Cust, t.BizDate), monthKey(t.Cust, t.BizDate), idemKey(t.ID)},
		t.Amt, lim.Day, lim.Month, dayTTLSeconds, monthTTLSeconds, idemTTLSeconds).Int64Slice()
	if err != nil {
		return reserveResult{}, err
	}
	r := reserveResult{status: vals[0]}
	if len(vals) > 1 {
		r.a = vals[1]
	}
	if len(vals) > 2 {
		r.b = vals[2]
	}
	return r, nil
}

func reset(rdb *redis.Client) {
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		fmt.Println("FLUSHDB 失败:", err)
		os.Exit(1)
	}
}

func getInt(rdb *redis.Client, key string) int64 {
	n, err := rdb.Get(ctx, key).Int64()
	if err == redis.Nil {
		return 0
	}
	return n
}

func main() {
	addr := flag.String("redis", "127.0.0.1:6379", "Redis 地址")
	db := flag.Int("db", 15, "演示专用库号（启动时会清空这个库）")
	flag.Parse()

	rdb := redis.NewClient(&redis.Options{Addr: *addr, DB: *db})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Println("连不上 Redis:", err)
		os.Exit(1)
	}
	info, _ := rdb.Do(ctx, "INFO", "server").Text()
	ver := ""
	for _, line := range strings.Split(info, "\n") {
		if strings.HasPrefix(line, "redis_version:") {
			ver = strings.TrimSpace(strings.TrimPrefix(line, "redis_version:"))
		}
	}
	fmt.Printf("Redis 连接：%s db=%d，PING=PONG，server redis_version=%s\n", *addr, *db, ver)

	// 1. 失败路径 A：非原子 GET + SET，并发下同时读到 0
	fmt.Println("\n== 1. 失败路径 A：非原子 GET+SET，10 个并发请求各转 45000（日限额 200000）==")
	reset(rdb)
	const n = 10
	const amt = int64(45000)
	dk := dayKey("C001", "20261218")
	start := make(chan struct{})
	gate := make(chan struct{})
	readDone := make(chan int64, n)
	var wg sync.WaitGroup
	passed := make([]bool, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			cur, err := rdb.Get(ctx, dk).Int64()
			if err == redis.Nil {
				cur = 0
			}
			readDone <- cur
			<-gate // 等 10 个请求都读完，再一起写：必然丢更新
			if cur+amt <= 200000 {
				rdb.Set(ctx, dk, cur+amt, time.Duration(dayTTLSeconds)*time.Second)
				passed[i] = true
			}
		}(i)
	}
	close(start)
	for i := 0; i < n; i++ {
		<-readDone
	}
	close(gate)
	wg.Wait()
	passCnt := 0
	for _, ok := range passed {
		if ok {
			passCnt++
		}
	}
	fmt.Printf("放行 %d 笔，承诺占用 %d 元；Redis 里的日累计只有 %d 元；超出日限额 %d 元\n",
		passCnt, int64(passCnt)*amt, getInt(rdb, dk), int64(passCnt)*amt-200000)

	// 2. 生产路径：Lua 原子扣减，同一批并发请求
	fmt.Println("\n== 2. 生产路径：Lua 原子扣减，同样 10 个并发请求 ==")
	reset(rdb)
	start2 := make(chan struct{})
	var wg2 sync.WaitGroup
	statuses := make([]int64, n)
	for i := 0; i < n; i++ {
		wg2.Add(1)
		id := fmt.Sprintf("A%02d", i+1)
		go func(i int, id string) {
			defer wg2.Done()
			<-start2
			r, err := reserve(rdb, Txn{ID: id, Cust: "C001", Card: "6222****0001", BizDate: "20261218", Hour: 14, Amt: amt})
			if err != nil {
				fmt.Println("脚本出错:", err)
				os.Exit(1)
			}
			statuses[i] = r.status
		}(i, id)
	}
	close(start2)
	wg2.Wait()
	var okCnt, denyCnt int
	for _, st := range statuses {
		if st == 3 {
			okCnt++
		} else {
			denyCnt++
		}
	}
	fmt.Printf("通过 %d 笔，拒绝 %d 笔（R03 超日累计限额）；Redis 日累计 = %d 元（通过 4 笔 × 45000 = 180000，第 5 笔会到 225000 超限）\n",
		okCnt, denyCnt, getInt(rdb, dk))

	// 3. 失败路径 B：重试不幂等 vs 带幂等键
	fmt.Println("\n== 3. 失败路径 B：同一笔 T100（45000 元）因超时重试两次 ==")
	reset(rdb)
	t100 := Txn{ID: "T100", Cust: "C001", Card: "6222****0001", BizDate: "20261218", Hour: 14, Amt: 45000}
	lim := limits["C001"]
	var noIdemVals []int64
	for i := 0; i < 2; i++ {
		v, err := reserveNoIdemScript.Run(ctx, rdb, []string{dayKey(t100.Cust, t100.BizDate), monthKey(t100.Cust, t100.BizDate)},
			t100.Amt, lim.Day, lim.Month, dayTTLSeconds, monthTTLSeconds).Int64Slice()
		if err != nil {
			fmt.Println("脚本出错:", err)
			os.Exit(1)
		}
		noIdemVals = append(noIdemVals, v[1])
	}
	fmt.Printf("不带幂等键：第 1 次日累计=%d，第 2 次日累计=%d（同一笔钱扣了两次）\n", noIdemVals[0], noIdemVals[1])
	reset(rdb)
	r1, _ := reserve(rdb, t100)
	r2, _ := reserve(rdb, t100)
	fmt.Printf("带幂等键：第 1 次状态=%d 新日累计=%d；第 2 次状态=%d 返回原金额=%d；Redis 日累计=%d\n",
		r1.status, r1.a, r2.status, r2.a, getInt(rdb, dayKey(t100.Cust, t100.BizDate)))

	// 4. 日切按业务日期建键：跨日重置换、月累计继续累加
	fmt.Println("\n== 4. 日切：同一客户 C001 在 20261218 和 20261219 各通过 45000 元 ==")
	reset(rdb)
	for _, d := range []string{"20261218", "20261219"} {
		id := "D" + d[len(d)-2:]
		if _, err := reserve(rdb, Txn{ID: id, Cust: "C001", Card: "6222****0001", BizDate: d, Hour: 14, Amt: 45000}); err != nil {
			fmt.Println("脚本出错:", err)
			os.Exit(1)
		}
	}
	fmt.Printf("20261218 日累计=%d（TTL=%ds），20261219 日累计=%d，202612 月累计=%d\n",
		getInt(rdb, dayKey("C001", "20261218")), rdb.TTL(ctx, dayKey("C001", "20261218")).Val()/time.Second,
		getInt(rdb, dayKey("C001", "20261219")), getInt(rdb, monthKey("C001", "20261218")))

	// 5. 白名单只免名单类，不免限额与行为规则；复核单不占额度
	fmt.Println("\n== 5. 白名单边界与复核不占额度（C003 同时在灰名单与白名单）==")
	reset(rdb)
	f07 := Txn{ID: "F07", Cust: "C003", Card: "6222****0003", BizDate: "20261218", Hour: 2, Amt: 80000, NewPayee: true}
	dec, codes := decide(f07)
	fmt.Printf("F07 C003 02:00 80000 新对手方 → 决策=%s 原因码=%v（R11 被白名单豁免，R12/R13 照常命中）；未调用扣减，C003 日累计=%d\n",
		dec, codes, getInt(rdb, dayKey("C003", "20261218")))
	f08 := Txn{ID: "F08", Cust: "C003", Card: "6222****0003", BizDate: "20261218", Hour: 14, Amt: 600000}
	dec2, codes2 := decide(f08)
	fmt.Printf("F08 C003 14:00 600000 → 决策=%s 原因码=%v（白名单不免单笔限额）；C003 日累计=%d\n",
		dec2, codes2, getInt(rdb, dayKey("C003", "20261218")))

	// 6. 可退：下游失败，按幂等键补偿回滚；重复补偿安全
	fmt.Println("\n== 6. 可退：T900 先占 60000，下游账务失败后调用补偿 ==")
	reset(rdb)
	t900 := Txn{ID: "T900", Cust: "C001", Card: "6222****0001", BizDate: "20261218", Hour: 14, Amt: 60000}
	r, _ := reserve(rdb, t900)
	fmt.Printf("占用后：状态=%d 日累计=%d\n", r.status, getInt(rdb, dayKey(t900.Cust, t900.BizDate)))
	rel, err := releaseScript.Run(ctx, rdb, []string{dayKey(t900.Cust, t900.BizDate), monthKey(t900.Cust, t900.BizDate), idemKey(t900.ID)}).Int64()
	if err != nil {
		fmt.Println("脚本出错:", err)
		os.Exit(1)
	}
	rel2, _ := releaseScript.Run(ctx, rdb, []string{dayKey(t900.Cust, t900.BizDate), monthKey(t900.Cust, t900.BizDate), idemKey(t900.ID)}).Int64()
	fmt.Printf("补偿返回=%d，日累计=%d，幂等键存在=%v；再次补偿返回=%d（不会多退）\n",
		rel, getInt(rdb, dayKey(t900.Cust, t900.BizDate)), rdb.Exists(ctx, idemKey(t900.ID)).Val() == 1, rel2)
}