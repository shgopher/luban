// 68.4 原理版：名单匹配的优先级（黑 > 白 > 灰 > 规则）+ 有效期，命中即短路。
package main

import (
	"fmt"
	"time"
)

type entry struct {
	evidence string
	expire   time.Time
}

type lists struct{ black, white, grey map[string]entry }

func (l lists) hit(m map[string]entry, key string, now time.Time) bool {
	e, ok := m[key]
	return ok && now.Before(e.expire) // 过期条目当不存在，等后台清理
}

func (l lists) match(user, device, ip string, now time.Time) string {
	switch {
	case l.hit(l.black, user, now) || l.hit(l.black, device, now):
		return "命中黑名单 → 直接拒绝"
	case l.hit(l.white, user, now):
		return "命中白名单 → 放行（跳过后续规则）"
	case l.hit(l.grey, ip, now):
		return "命中灰名单 → 降额或加验证"
	default:
		return "未命中名单 → 进入规则引擎"
	}
}

func main() {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	l := lists{
		black: map[string]entry{"u1001": {"order=O-1001", now.Add(90 * 24 * time.Hour)}},
		white: map[string]entry{"u2001": {"merchant=M-88", now.Add(30 * 24 * time.Hour)}},
		grey: map[string]entry{
			"ip-10.0.0.7": {"rule=R12", now.Add(7 * 24 * time.Hour)},
			"ip-10.0.0.8": {"rule=R12", now.Add(-time.Hour)}, // 昨天加的，已过期
		},
	}
	reqs := []struct{ user, device, ip string }{
		{"u1001", "dev-1234", "ip-10.0.0.7"}, // 黑名单优先于灰名单
		{"u2001", "dev-5678", "ip-10.0.0.7"}, // 白名单优先于灰名单
		{"u3003", "dev-9abc", "ip-10.0.0.7"}, // 灰名单未过期
		{"u3003", "dev-9abc", "ip-10.0.0.8"}, // 灰名单已过期
	}
	for _, r := range reqs {
		fmt.Printf("%s/%s/%s → %s\n", r.user, r.device, r.ip, l.match(r.user, r.device, r.ip, now))
	}
}