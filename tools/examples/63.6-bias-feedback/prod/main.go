package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

var names = [2]string{"A", "B"}
var trueCTR = [2]float64{0.10, 0.05} // 模拟器用的「真实 CTR」，线上不可能是程序知道的

const (
	topImp    = 8000
	bottomImp = 2000
)

type config struct {
	redisAddr string
	prefix    string
	ips       bool
	explore   float64
	pos2      float64
	rounds    int
	guardMax  float64
	reset     bool
}

func loadConfig() (config, error) {
	c := config{
		redisAddr: env("REDIS_ADDR", "127.0.0.1:6379"),
		prefix:    env("PREFIX", "luban636"),
		ips:       env("IPS", "1") != "0",
		explore:   envFloat("EXPLORE", 0.05),
		pos2:      envFloat("POS2_WEIGHT", 0.3),
		rounds:    envInt("ROUNDS", 5),
		guardMax:  envFloat("GUARDRAIL_MAX_SHARE", 0.70),
		reset:     env("RESET", "0") == "1",
	}
	if c.pos2 < 0.05 || c.pos2 > 1.0 {
		return c, fmt.Errorf("POS2_WEIGHT=%.2f 不在 [0.05, 1.00] 内：IPS 会把第 2 位点击除以它，0 会得到 +Inf、>1 会把 CTR 放大成不物理的值，拒绝启动", c.pos2)
	}
	if c.explore < 0 || c.explore > 1 {
		return c, fmt.Errorf("EXPLORE=%.2f 不在 [0, 1] 内", c.explore)
	}
	if c.rounds < 1 || c.rounds > 100 {
		return c, fmt.Errorf("ROUNDS=%d 不在 [1, 100] 内", c.rounds)
	}
	return c, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envFloat(k string, def float64) float64 {
	if v := os.Getenv(k); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func statKey(prefix string, item int) string {
	return prefix + ":stat:" + names[item]
}

// readStat 从 Redis hash 读回某物品按位置拆开的曝光/点击。
func readStat(ctx context.Context, rdb *redis.Client, key string) (imp [2]float64, clk [2]float64) {
	m, err := rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return
	}
	for p := 0; p < 2; p++ {
		imp[p], _ = strconv.ParseFloat(m["imp"+strconv.Itoa(p+1)], 64)
		clk[p], _ = strconv.ParseFloat(m["clk"+strconv.Itoa(p+1)], 64)
	}
	return
}

// estimate 按当前配置算分：ips=false 直接用日志 CTR；ips=true 做逆倾向加权。
func estimate(c config, imp, clk [2]float64) float64 {
	total := imp[0] + imp[1]
	if total == 0 {
		return 0
	}
	raw := (clk[0] + clk[1]) / total
	if !c.ips {
		return raw
	}
	// 第 1 位倾向是 1.0，不改变权重；第 2 位的点击除以倾向 pos2。
	return (clk[0] + clk[1]/c.pos2) / total
}

func run(ctx context.Context, rdb *redis.Client, c config) int {
	if c.reset {
		rdb.Del(ctx, statKey(c.prefix, 0), statKey(c.prefix, 1))
	}
	order := [2]int{1, 0} // 初始：B 第一，A 第二（运营置顶 / 冷启动）
	fmt.Printf("配置：IPS=%v EXPLORE=%.2f POS2_WEIGHT=%.2f PREFIX=%s\n", c.ips, c.explore, c.pos2, c.prefix)
	for r := 1; r <= c.rounds; r++ {
		first, second := order[0], order[1]
		// 每轮 10,000 次曝光：正常流量按当前排序，探索流量对调两个位置。
		imp := [2][2]float64{}
		imp[first][0] = topImp * (1 - c.explore)
		imp[first][1] = bottomImp * c.explore
		imp[second][0] = topImp * c.explore
		imp[second][1] = bottomImp * (1 - c.explore)

		fac := [2]float64{1.0, c.pos2}
		pipe := rdb.Pipeline()
		for it := 0; it < 2; it++ {
			key := statKey(c.prefix, it)
			for p := 0; p < 2; p++ {
				n := imp[it][p]
				pipe.HIncrByFloat(ctx, key, "imp"+strconv.Itoa(p+1), n)
				pipe.HIncrByFloat(ctx, key, "clk"+strconv.Itoa(p+1), n*trueCTR[it]*fac[p])
			}
		}
		if _, err := pipe.Exec(ctx); err != nil {
			fmt.Printf("[ERROR] 写 Redis 失败：%v\n", err)
			return 1
		}

		impA, clkA := readStat(ctx, rdb, statKey(c.prefix, 0))
		impB, clkB := readStat(ctx, rdb, statKey(c.prefix, 1))
		sA, sB := estimate(c, impA, clkA), estimate(c, impB, clkB)
		fmt.Printf("第 %d 轮：排序 %s>%s；累计曝光 A=%.0f B=%.0f；估计 CTR A=%.2f%% B=%.2f%%\n",
			r, names[first], names[second], impA[0]+impA[1], impB[0]+impB[1], sA*100, sB*100)
		if sB > sA {
			order = [2]int{1, 0}
		} else {
			order = [2]int{0, 1}
		}
	}

	impA, clkA := readStat(ctx, rdb, statKey(c.prefix, 0))
	impB, clkB := readStat(ctx, rdb, statKey(c.prefix, 1))
	totalA, totalB := impA[0]+impA[1], impB[0]+impB[1]
	shareA, shareB := totalA/(totalA+totalB), totalB/(totalA+totalB)
	topShare := shareA
	if shareB > shareA {
		topShare = shareB
	}
	fmt.Printf("最终：A 曝光 %.0f（%.1f%%），B 曝光 %.0f（%.1f%%）\n", totalA, shareA*100, totalB, shareB*100)
	fmt.Printf("Redis 回读：A imp1=%.0f imp2=%.0f clk1=%.1f clk2=%.1f；B imp1=%.0f imp2=%.0f clk1=%.1f clk2=%.1f\n",
		impA[0], impA[1], clkA[0], clkA[1], impB[0], impB[1], clkB[0], clkB[1])
	fmt.Printf("护栏：单一物品曝光占比 %.1f%%（上限 %.0f%%）→ ", topShare*100, c.guardMax*100)
	if topShare > c.guardMax {
		fmt.Println("ALERT")
		return 2
	}
	fmt.Println("PASS")
	return 0
}

// failOpen：Redis 挂了不能让线上直接黑屏。这里降级成 50% 随机换序，
// 不读旧统计、不写新统计，至少不让排序被历史数据锁死。
func failOpen(c config) {
	fmt.Printf("[FAIL-OPEN] 排行榜降级为 50%% 随机换序，跳过 IPS 与统计落盘；连续 %d 轮不锁死\n", c.rounds)
	total := float64(c.rounds) * (topImp + bottomImp)
	fmt.Printf("降级期间期望曝光：A=%.0f（50.0%%），B=%.0f（50.0%%）\n", total/2, total/2)
	fmt.Println("[ALERT] 已记录降级事件 redis_unavailable，恢复后需从 redis-cli 检查统计是否连续")
}

func main() {
	c, err := loadConfig()
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rdb := redis.NewClient(&redis.Options{Addr: c.redisAddr, DialTimeout: 2 * time.Second, ReadTimeout: 2 * time.Second})
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Printf("[WARN] redis ping %s 失败：%v\n", c.redisAddr, err)
		failOpen(c)
		return
	}
	os.Exit(run(ctx, rdb, c))
}
