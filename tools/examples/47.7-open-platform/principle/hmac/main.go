package main

// Webhook 验签的最小内核：签名 = HMAC-SHA256(secret, timestamp + "." + body)，
// 校验 = 重算一次 + 常数时间比较 + 时间窗 + 事件 ID 去重。四步缺一不可，所以都写出来。

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

const secret = "whsec_demo_2f9c"

// sign 把时间戳和正文一起签：时间戳进签名，攻击者就不能只改时间戳来绕过时间窗。
func sign(ts string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

type merchant struct {
	seen map[string]bool // 事件 ID 去重表；生产上要带过期时间，这里只演示语义
}

// receive 返回 (状态码, 说明)。四条检查按“先便宜后昂贵”的顺序排。
func (m *merchant) receive(ts string, body []byte, sig, eventID string, now time.Time) (int, string) {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return 400, "时间戳格式错"
	}
	if d := now.Sub(t); d > 300*time.Second || d < -300*time.Second {
		return 401, fmt.Sprintf("timestamp skew %s 超出 ±5 分钟，按重放丢弃", d.Round(time.Second))
	}
	if !hmac.Equal([]byte(sig), []byte(sign(ts, body))) {
		return 401, "签名不匹配（正文被改过，或不是平台发的）"
	}
	if m.seen[eventID] {
		return 200, "已处理过，直接回 200 不重复执行"
	}
	m.seen[eventID] = true
	return 200, "验签通过，执行一次"
}

func main() {
	m := &merchant{seen: map[string]bool{}}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	body := []byte(`{"event_id":"evt_1001","type":"order.paid","amount":20000}`)
	fresh := now.Format(time.RFC3339)
	stale := now.Add(-10 * time.Minute).Format(time.RFC3339)

	fmt.Println("=== 同一份正文、四种到达方式 ===")
	cases := []struct {
		name, ts, sig string
		b             []byte
	}{
		{"正常推送", fresh, sign(fresh, body), body},
		{"正文被人改了一个数字", fresh, sign(fresh, body), []byte(`{"event_id":"evt_1001","type":"order.paid","amount":99000}`)},
		{"10 分钟前的旧包重放", stale, sign(stale, body), body},
		{"平台重试导致同一事件第二次到达", fresh, sign(fresh, body), body},
	}
	for _, c := range cases {
		code, msg := m.receive(c.ts, c.b, c.sig, "evt_1001", now)
		fmt.Printf("%-34s -> %d  %s\n", c.name, code, msg)
	}
	fmt.Println("\n签名解决“是不是平台发的”，时间窗解决“旧包重放”，去重解决“重试重复执行”。")
}
