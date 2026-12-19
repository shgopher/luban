// 68.1 生产版：Redis 8.10.2（名单 + 实时特征 + 最小决策日志）+ Go 1.27.1 决策服务。
// 只依赖 Go 标准库；Redis 交互用最小 RESP 客户端，避免引入第三方依赖。
// 启动：REDIS_ADDR=redis:6379 LISTEN_ADDR=:8081 ./riskd
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	listKey       = "risk:list:black"
	modelDelayKey = "risk:cfg:model_delay_ms"
	switchKey     = "risk:switch:pay"
	logKey        = "risk:log:decision"

	modelDeadline     = 60 * time.Millisecond
	modelFallbackCost = 3 * time.Millisecond
	largeAmount       = 5000
	smallAmount       = 1000
	couponLimit       = 2
	scoreThreshold    = 0.75
)

type redisClient struct {
	addr    string
	timeout time.Duration
}

// do 发送一条 Redis 命令并读回一个 RESP 回复；每次请求新建连接，超时由 deadline 控制。
func (c *redisClient) do(args ...string) (string, error) {
	conn, err := net.DialTimeout("tcp", c.addr, 100*time.Millisecond)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(c.timeout))

	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := conn.Write([]byte(b.String())); err != nil {
		return "", err
	}
	return readRESP(bufio.NewReader(conn))
}

func readRESP(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errors.New("empty redis reply")
	}
	switch line[0] {
	case '+', ':':
		return line[1:], nil
	case '-':
		return "", errors.New(line[1:])
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return "", err
		}
		if n < 0 { // nil bulk reply
			return "", nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		return string(buf[:n]), nil
	default:
		return "", fmt.Errorf("unexpected redis reply: %q", line)
	}
}

type service struct {
	rdb          *redisClient
	defaultDelay time.Duration
}

type decision struct {
	Point      string         `json:"point"`
	User       string         `json:"user"`
	Device     string         `json:"device"`
	Amount     int            `json:"amount"`
	Decision   string         `json:"decision"`
	WouldBe    string         `json:"would_be,omitempty"`
	Reason     string         `json:"reason"`
	RuleHit    string         `json:"rule_hit,omitempty"`
	Mode       string         `json:"mode"`
	ModelUsed  bool           `json:"model_used"`
	ModelScore float64        `json:"model_score"`
	Degraded   bool           `json:"degraded"`
	Alert      bool           `json:"alert,omitempty"`
	Features   map[string]any `json:"features"`
	ElapsedMs  float64        `json:"elapsed_ms"`
	LogStored  bool           `json:"log_stored"`
	At         string         `json:"at"`

	modelDelayMs int
}

func envDuration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	ms, err := strconv.Atoi(v)
	if err != nil || ms <= 0 {
		return def
	}
	return time.Duration(ms) * time.Millisecond
}

func (s *service) handle(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/decide" {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	point, user, device := q.Get("point"), q.Get("user"), q.Get("device")
	amount, _ := strconv.Atoi(q.Get("amount"))
	if point == "" || user == "" {
		http.Error(w, "point and user are required", http.StatusBadRequest)
		return
	}
	start := time.Now()
	d := decision{
		Point: point, User: user, Device: device, Amount: amount,
		Mode: "normal", Features: map[string]any{},
		At:           time.Now().Format(time.RFC3339),
		modelDelayMs: int(s.defaultDelay / time.Millisecond),
	}

	// 从 Redis 读运行配置；读不到说明 Redis 本身不可用，直接按决策点的失败策略处理。
	delayStr, err := s.rdb.do("GET", modelDelayKey)
	if err != nil {
		s.applyRedisFailure(&d, point, amount)
		s.finish(w, &d, start, false)
		return
	}
	if ms, err := strconv.Atoi(delayStr); err == nil {
		d.modelDelayMs = ms
	}
	if mode, err := s.rdb.do("GET", switchKey); err == nil && mode != "" {
		d.Mode = mode
	}

	// 名单查询：命中即短路，后续特征、规则、模型都不再执行。
	hit, err := s.inBlacklist(user, device)
	if err != nil {
		s.applyRedisFailure(&d, point, amount)
		s.finish(w, &d, start, false)
		return
	}
	if hit {
		d.Decision = "deny"
		d.RuleHit = "BLACKLIST"
		d.Reason = "blacklist_hit"
		s.finish(w, &d, start, true)
		return
	}

	// 实时特征：最近 10 分钟该用户的交易/调用次数。INCR 返回自增后的值，EXPIRE 设 600 秒过期。
	count := 0
	featureKey := fmt.Sprintf("risk:feat:user:%s:10m", user)
	if v, err := s.rdb.do("INCR", featureKey); err != nil {
		d.Degraded = true
		d.Features["feature_missing"] = true
	} else {
		count, _ = strconv.Atoi(v)
		d.Features["tx_count_10m"] = count
		_, _ = s.rdb.do("EXPIRE", featureKey, "600")
	}

	// 规则引擎：这里用内存里的几条规则演示，真实系统会换成可配置规则（68.2）。
	ruleDecision, ruleHit := "allow", ""
	switch point {
	case "pay":
		if amount > largeAmount {
			ruleDecision, ruleHit = "review", "R2_AMOUNT_GT_5000"
		}
	case "coupon":
		if count > couponLimit {
			ruleDecision, ruleHit = "deny", "R3_COUPON_LIMIT_10M"
		}
	}
	d.Decision, d.RuleHit, d.Reason = ruleDecision, ruleHit, "rules_only"

	// 模型打分：只在支付点接入；超过 60ms deadline 就放弃等待，走规则兜底（+3ms）。
	if point == "pay" {
		switch d.Mode {
		case "degrade":
			d.Reason = ruleDecision + "_model_skipped_degrade_switch"
		case "dryrun":
			// 干跑：照常调用模型并记录建议动作，真正返回仍放行。
			if d.modelDelayMs > 0 && d.modelDelayMs <= int(modelDeadline/time.Millisecond) {
				time.Sleep(time.Duration(d.modelDelayMs) * time.Millisecond)
			}
			d.WouldBe = s.computePayDecision(amount, count, &d)
			d.Decision = "allow"
			d.Reason = "dryrun_would_" + d.WouldBe
		default:
			if d.modelDelayMs > int(modelDeadline/time.Millisecond) {
				time.Sleep(modelDeadline)
				time.Sleep(modelFallbackCost)
				d.Degraded = true
				d.Reason = ruleDecision + "_model_timeout_rule_fallback"
			} else {
				if d.modelDelayMs > 0 {
					time.Sleep(time.Duration(d.modelDelayMs) * time.Millisecond)
				}
				score := modelScore(amount, count)
				d.ModelScore, d.ModelUsed = score, true
				if score >= scoreThreshold {
					d.Reason = "model_high_score"
					if d.Decision == "allow" {
						d.Decision = "review"
					}
					if d.RuleHit == "" {
						d.RuleHit = "MODEL_SCORE_GE_0.75"
					}
				} else if d.Reason == "rules_only" {
					d.Reason = "model_low_score"
				}
			}
		}
	}

	s.finish(w, &d, start, true)
}

func (s *service) computePayDecision(amount, count int, d *decision) string {
	dec := "allow"
	if amount > largeAmount {
		dec = "review"
	}
	if d.modelDelayMs <= int(modelDeadline/time.Millisecond) {
		d.ModelScore = modelScore(amount, count)
		d.ModelUsed = true
		if d.ModelScore >= scoreThreshold {
			dec = "review"
		}
	}
	return dec
}

func (s *service) inBlacklist(user, device string) (bool, error) {
	v, err := s.rdb.do("SISMEMBER", listKey, user)
	if err != nil {
		return false, err
	}
	if v == "1" {
		return true, nil
	}
	v, err = s.rdb.do("SISMEMBER", listKey, device)
	if err != nil {
		return false, err
	}
	return v == "1", nil
}

// applyRedisFailure 体现「决策点决定失败策略」：同一套服务，三个入口的兜底动作相反。
func (s *service) applyRedisFailure(d *decision, point string, amount int) {
	d.Degraded = true
	switch point {
	case "login":
		d.Decision = "allow"
		d.Reason = "redis_unavailable_fail_open"
		d.Alert = true
	case "coupon":
		d.Decision = "deny"
		d.Reason = "redis_unavailable_fail_close"
	case "pay":
		if amount > smallAmount {
			d.Decision = "review"
			d.Reason = "redis_unavailable_large_amount_review"
			d.Alert = true
		} else {
			d.Decision = "allow"
			d.Reason = "redis_unavailable_small_amount_allow"
		}
	default:
		d.Decision = "deny"
		d.Reason = "redis_unavailable_unknown_point_deny"
	}
}

func modelScore(amount, count int) float64 {
	x := float64(amount) / 10000.0
	if x > 0.7 {
		x = 0.7
	}
	score := 0.1 + x + 0.02*float64(count)
	if score > 1 {
		score = 1
	}
	return float64(int(score*100+0.5)) / 100
}

func (s *service) finish(w http.ResponseWriter, d *decision, start time.Time, tryLog bool) {
	d.ElapsedMs = float64(time.Since(start).Microseconds()) / 1000.0
	if tryLog {
		record := *d
		record.LogStored = true
		if b, err := json.Marshal(record); err == nil {
			if _, err := s.rdb.do("LPUSH", logKey, string(b)); err == nil {
				d.LogStored = true
				_, _ = s.rdb.do("LTRIM", logKey, "0", "99")
			}
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	out, _ := json.MarshalIndent(d, "", "  ")
	_, _ = w.Write(append(out, '\n'))
}

func main() {
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8081"
	}
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}
	timeout := envDuration("REDIS_TIMEOUT_MS", 5*time.Millisecond)
	modelDelay := envDuration("MODEL_DELAY_MS", 25*time.Millisecond)

	s := &service{
		rdb:          &redisClient{addr: redisAddr, timeout: timeout},
		defaultDelay: modelDelay,
	}
	http.HandleFunc("/decide", s.handle)
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})
	log.Printf("riskd listening on %s, redis=%s, redis_timeout=%s", addr, redisAddr, timeout)
	log.Fatal(http.ListenAndServe(addr, nil))
}
