// 74.5 增补 · 广告质量与用户体验 · 原理版（纯 Go 标准库）
// 只演示三件事：信息流广告密度上限与 enforce/shadow/off 开关、
// 质量分（CTR 比值/落地页/相关性）与负反馈一票暂停、连续低分暂停与整改恢复。
package main

import (
	"fmt"
	"math"
	"sort"
)

type Policy struct {
	Mode          string // enforce / shadow / off
	MaxDensityPct int
	QNormal       float64
	QThrottle     float64
	LowDaysLimit  int
	NegPausePct   float64
}

type QualityState struct {
	AdID    string
	Status  string // normal / throttled / paused
	LowDays int
	Quality float64
	Reason  string
}

type Engine struct {
	policy Policy
	states map[string]*QualityState
	logs   []string
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

func NewEngine() *Engine {
	return &Engine{
		policy: Policy{Mode: "enforce", MaxDensityPct: 25, QNormal: 0.70, QThrottle: 0.60, LowDaysLimit: 3, NegPausePct: 5.0},
		states: map[string]*QualityState{},
	}
}

func (e *Engine) SetMode(mode string) error {
	switch mode {
	case "enforce", "shadow", "off":
		e.policy.Mode = mode
		return nil
	default:
		return fmt.Errorf("未知策略模式: %s（只允许 enforce/shadow/off）", mode)
	}
}

// CheckDensity 返回本次请求允许展示的广告数与动作说明
func (e *Engine) CheckDensity(feedItems, adCount int) (int, int, string) {
	if feedItems <= 0 || adCount < 0 {
		return 0, 0, "参数非法"
	}
	densityPct := adCount * 100 / feedItems
	maxAllowed := feedItems * e.policy.MaxDensityPct / 100
	if e.policy.Mode == "off" {
		return adCount, 0, fmt.Sprintf("off:不检查，放行 %d 条", adCount)
	}
	if adCount <= maxAllowed {
		return adCount, 0, fmt.Sprintf("%s:密度 %d%% ≤ %d%%，放行 %d 条", e.policy.Mode, densityPct, e.policy.MaxDensityPct, adCount)
	}
	wouldDrop := adCount - maxAllowed
	if e.policy.Mode == "shadow" {
		e.logs = append(e.logs, fmt.Sprintf("shadow_would_drop %d 条（密度 %d%% > %d%%）", wouldDrop, densityPct, e.policy.MaxDensityPct))
		return adCount, 0, fmt.Sprintf("shadow:放行 %d 条，本应丢弃 %d 条（密度 %d%% > %d%%，上限 %d 条）",
			adCount, wouldDrop, densityPct, e.policy.MaxDensityPct, maxAllowed)
	}
	e.logs = append(e.logs, fmt.Sprintf("enforce_drop %d 条（密度 %d%% > %d%%）", wouldDrop, densityPct, e.policy.MaxDensityPct))
	return maxAllowed, wouldDrop, fmt.Sprintf("enforce:丢弃 %d 条（密度 %d%% > %d%%，上限 %d 条）", wouldDrop, densityPct, e.policy.MaxDensityPct, maxAllowed)
}

func qualityScore(ctrRatio, lpScore, relevance float64) float64 {
	return round2(0.4*ctrRatio + 0.3*lpScore + 0.3*relevance)
}

// Recompute 写一天的投放质量数据并推进状态机
func (e *Engine) Recompute(adID, day string, ctrRatio, lpScore, relevance, negPct float64) string {
	q := qualityScore(ctrRatio, lpScore, relevance)
	st, ok := e.states[adID]
	if !ok {
		st = &QualityState{AdID: adID, Status: "normal"}
		e.states[adID] = st
	}
	st.Quality = q
	var msg string
	switch {
	case negPct > e.policy.NegPausePct:
		st.Status = "paused"
		st.Reason = fmt.Sprintf("负反馈率 %.1f%% > %.1f%%", negPct, e.policy.NegPausePct)
		msg = fmt.Sprintf("%s %s Q=%.2f → paused（%s）", day, adID, q, st.Reason)
	case q >= e.policy.QNormal:
		st.Status = "normal"
		st.LowDays = 0
		st.Reason = "质量分达标"
		msg = fmt.Sprintf("%s %s Q=%.2f → normal（low_days 归零）", day, adID, q)
	case q >= e.policy.QThrottle:
		st.Status = "throttled"
		st.LowDays = 0
		st.Reason = "中等质量，限流 50%"
		msg = fmt.Sprintf("%s %s Q=%.2f → throttled 50%%（low_days 归零）", day, adID, q)
	default:
		st.LowDays++
		if st.LowDays >= e.policy.LowDaysLimit {
			st.Status = "paused"
			st.Reason = fmt.Sprintf("连续 %d 天低分", st.LowDays)
			msg = fmt.Sprintf("%s %s Q=%.2f → 低分第 %d 天，paused（%s）", day, adID, q, st.LowDays, st.Reason)
		} else {
			st.Status = "throttled"
			st.Reason = "低分限流 50%"
			msg = fmt.Sprintf("%s %s Q=%.2f → 低分第 %d 天，throttled 50%%", day, adID, q, st.LowDays)
		}
	}
	e.logs = append(e.logs, msg)
	return msg
}

func main() {
	fmt.Println("=== 74.5 广告质量与用户体验：密度、负反馈与质量分 ===")
	e := NewEngine()
	fmt.Printf("默认策略：mode=%s 密度上限=%d%% 质量分 normal≥%.2f throttle≥%.2f 连续低分暂停=%d 天 负反馈暂停>%.1f%%\n",
		e.policy.Mode, e.policy.MaxDensityPct, e.policy.QNormal, e.policy.QThrottle, e.policy.LowDaysLimit, e.policy.NegPausePct)

	fmt.Println("\n1. 密度检查：10 条内容请求 3 条广告（30% > 25%，上限 2 条）")
	allowed, dropped, action := e.CheckDensity(10, 3)
	fmt.Printf("  allowed=%d dropped=%d | %s\n", allowed, dropped, action)

	fmt.Println("\n2. 开关可退：切 shadow 只记录不丢；切 off 完全不检查；未知模式被拒")
	if err := e.SetMode("shadow"); err != nil {
		fmt.Println(err)
	}
	allowed, dropped, action = e.CheckDensity(10, 3)
	fmt.Printf("  shadow: allowed=%d dropped=%d | %s\n", allowed, dropped, action)
	if err := e.SetMode("off"); err != nil {
		fmt.Println(err)
	}
	allowed, dropped, action = e.CheckDensity(10, 3)
	fmt.Printf("  off:    allowed=%d dropped=%d | %s\n", allowed, dropped, action)
	if err := e.SetMode("bogus"); err != nil {
		fmt.Println("  失败路径·未知模式被拒:", err)
	}
	e.SetMode("enforce")

	fmt.Println("\n3. 第 1 天质量核算：ad1 正常；ad2 低分限流；ad3 质量分高但负反馈 6% 一票暂停")
	fmt.Println("  " + e.Recompute("ad1", "2026-12-01", 0.80, 0.80, 0.80, 1.0))
	fmt.Println("  " + e.Recompute("ad2", "2026-12-01", 0.45, 0.65, 0.65, 2.0))
	fmt.Println("  " + e.Recompute("ad3", "2026-12-01", 0.90, 0.90, 0.90, 6.0))

	fmt.Println("\n4. 连续低分：ad2 第 2 天仍 0.57，第 3 天触发暂停")
	fmt.Println("  " + e.Recompute("ad2", "2026-12-02", 0.45, 0.65, 0.65, 2.0))
	fmt.Println("  " + e.Recompute("ad2", "2026-12-03", 0.45, 0.65, 0.65, 2.0))

	fmt.Println("\n5. 整改恢复：ad2 落地页与相关性改善到 0.73；ad3 负反馈降到 2.1% 且质量 0.88，均恢复 normal")
	fmt.Println("  " + e.Recompute("ad2", "2026-12-04", 0.70, 0.80, 0.70, 2.0))
	fmt.Println("  " + e.Recompute("ad3", "2026-12-04", 0.88, 0.88, 0.88, 2.1))

	fmt.Println("\n=== 最终状态 ===")
	var ids []string
	for id := range e.states {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		s := e.states[id]
		fmt.Printf("  %s status=%-9s Q=%.2f low_days=%d reason=%s\n", s.AdID, s.Status, s.Quality, s.LowDays, s.Reason)
	}
	fmt.Printf("  策略日志 %d 条：\n", len(e.logs))
	for _, l := range e.logs {
		fmt.Println("   -", l)
	}
}
