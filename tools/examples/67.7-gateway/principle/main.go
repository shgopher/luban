// 支付网关与渠道路由 · 原理版：按费率从低到高选通道，校验限额/日额度/证书/熔断；超时先查单再决定是否重试；回调验签与防重放。
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
)

type channel struct {
	code        string
	feeBps      int64 // 费率基点：38 = 0.38%
	singleLimit int64
	dayLimit    int64
	dayUsed     int64
	status      string
	certExpire  string
	failCount   int
	openUntil   int // 熔断到第几步（含）
	// 演练用结果：模拟该渠道对该笔返回什么
}

const today = "2026-12-19"

func eligible(c *channel, amount int64, step int) bool {
	return c.status == "UP" && c.certExpire >= today &&
		amount <= c.singleLimit && c.dayUsed+amount <= c.dayLimit && step > c.openUntil
}

func route(chs []*channel, amount int64, step int) *channel {
	var ok []*channel
	for _, c := range chs {
		if eligible(c, amount, step) {
			ok = append(ok, c)
		}
	}
	if len(ok) == 0 {
		return nil
	}
	sort.Slice(ok, func(i, j int) bool {
		if ok[i].feeBps != ok[j].feeBps {
			return ok[i].feeBps < ok[j].feeBps
		}
		return ok[i].code < ok[j].code
	})
	return ok[0]
}

func sign(secret, payload string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(payload))
	return hex.EncodeToString(h.Sum(nil))[:16] // 屏幕只显示前 16 位
}

func main() {
	chs := []*channel{
		{code: "wechat", feeBps: 38, singleLimit: 50000, dayLimit: 80000, status: "UP", certExpire: "2027-06-30"},
		{code: "alipay", feeBps: 45, singleLimit: 100000, dayLimit: 500000, status: "UP", certExpire: "2027-03-31"},
		{code: "unionpay", feeBps: 55, singleLimit: 500000, dayLimit: 1000000, status: "UP", certExpire: "2027-12-31"},
	}
	byCode := map[string]*channel{}
	for _, c := range chs {
		byCode[c.code] = c
	}
	orders := []struct {
		no     string
		amount int64
		script string // OK / TIMEOUT_NOT_FOUND / TIMEOUT_FOUND / FAIL
	}{
		{"O1", 30000, "OK"},
		{"O2", 30000, "OK"},
		{"O3", 30000, "OK"},
		{"O4", 60000, "TIMEOUT_NOT_FOUND"},
		{"O5", 60000, "TIMEOUT_FOUND"},
		{"O6", 60000, "OK"},
		{"O7", 400000, "OK"},
	}
	used := map[string]int{}
	usedAmt := map[string]int64{}
	var totalFee, success int
	for i, o := range orders {
		step := i + 1
		c := route(chs, o.amount, step)
		if c == nil {
			fmt.Printf("[路由] %s %d → 无可用通道，拒绝\n", o.no, o.amount)
			continue
		}
		switch o.script {
		case "OK":
			fee := o.amount * c.feeBps / 10000
			c.dayUsed += o.amount
			totalFee += int(fee)
			success++
			used[c.code]++
			usedAmt[c.code] += o.amount
			fmt.Printf("[路由] %s %d → %s fee=%d 成功 dayUsed=%d\n", o.no, o.amount, c.code, fee, c.dayUsed)
		case "TIMEOUT_NOT_FOUND":
			c.failCount++
			fmt.Printf("[路由] %s %d → %s 超时，查单=NOT_FOUND → PAY_FAILED 不重复扣款 failCount=%d\n",
				o.no, o.amount, c.code, c.failCount)
		case "TIMEOUT_FOUND":
			c.failCount++
			c.dayUsed += o.amount
			fee := o.amount * c.feeBps / 10000
			totalFee += int(fee)
			success++
			used[c.code]++
			usedAmt[c.code] += o.amount
			if c.failCount >= 2 {
				c.openUntil = step + 3 // 连续 2 次超时 → 熔断 3 步（演练里以步数计）
			}
			fmt.Printf("[路由] %s %d → %s 超时，查单=SUCCESS → 置 PAID 不再重扣 fee=%d failCount=%d openUntil=%d\n",
				o.no, o.amount, c.code, fee, c.failCount, c.openUntil)
		}
	}
	fmt.Printf("汇总：成功=%d 笔 总手续费=%d 分；渠道 微信=%d 笔/%d 分 支付宝=%d 笔/%d 分 银联=%d 笔/%d 分；支付宝熔断 openUntil=%d\n",
		success, totalFee, used["wechat"], usedAmt["wechat"], used["alipay"], usedAmt["alipay"],
		used["unionpay"], usedAmt["unionpay"], byCode["alipay"].openUntil)

	// 回调验签：payload = order|amount|status|nonce|ts，HMAC-SHA256，带 300 秒时间窗与 nonce 去重
	now := int64(1797580800)
	secret := "ch-wechat-secret"
	seen := map[string]bool{}
	verify := func(order string, amount int64, status, nonce string, ts int64, gotSig string) string {
		payload := fmt.Sprintf("%s|%d|%s|%s|%d", order, amount, status, nonce, ts)
		if sign(secret, payload) != gotSig {
			return "验签失败"
		}
		if now-ts > 300 {
			return "时间戳过期"
		}
		if seen[nonce] {
			return "重放"
		}
		seen[nonce] = true
		return "接受"
	}
	sig1 := sign(secret, fmt.Sprintf("O1|30000|SUCCESS|n1|%d", now))
	fmt.Printf("[回调] CB1 验签=%s\n", verify("O1", 30000, "SUCCESS", "n1", now, sig1))
	fmt.Printf("[回调] CB2 验签=%s\n", verify("O1", 30000, "SUCCESS", "n1", now, sig1))
	fmt.Printf("[回调] CB3 验签=%s\n", verify("O1", 29900, "SUCCESS", "n1", now, sig1))
	sig4 := sign(secret, fmt.Sprintf("O2|30000|SUCCESS|n4|%d", now-600))
	fmt.Printf("[回调] CB4 验签=%s\n", verify("O2", 30000, "SUCCESS", "n4", now-600, sig4))
}
