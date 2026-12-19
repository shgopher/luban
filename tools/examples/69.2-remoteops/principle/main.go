// 69.2 设备远程运维与诊断：原理版（纯 Go 标准库）。
// 三条链路：远程配置（版本 + 灰度批次 + 失败率熔断回滚）、远程诊断（分片日志 + 校验和 + 超时重试）、
// 远程重启（请求号幂等 + 忙时拒绝），以及批量运维的汇总。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
)

type Device struct {
	ID          string
	Online      bool
	BusyOTA     bool
	CfgVersion  string
	AppliedReqs map[string]string // req -> 已应用的答复（幂等）
	SeenReboots map[string]bool
	RebootCount int
}

type Ops struct {
	devices        map[string]*Device
	rolloutMinRate float64 // 失败率阈值，超过就中止并回滚
}

func NewOps(devs ...*Device) *Ops {
	m := map[string]*Device{}
	for _, d := range devs {
		d.CfgVersion = "v1"
		d.AppliedReqs = map[string]string{}
		d.SeenReboots = map[string]bool{}
		m[d.ID] = d
	}
	return &Ops{devices: m, rolloutMinRate: 0.20}
}

func (o *Ops) cfgSet(id, req, version string) (string, bool) {
	d := o.devices[id]
	if !d.Online {
		return "timeout", false
	}
	if reply, ok := d.AppliedReqs[req]; ok {
		return reply + "（duplicate=true，未重复应用）", true
	}
	if version == "stale" {
		return "rejected: 版本号倒退且未声明回滚", false
	}
	d.CfgVersion = version
	reply := "cfg_ack version=" + version
	d.AppliedReqs[req] = reply
	return reply, true
}

func (o *Ops) diag(id, req string) string {
	d := o.devices[id]
	if !d.Online {
		return "timeout（重试 1 次仍超时）"
	}
	bundle := "boot ok; rssi=-61; temp=23.5; door=1; reset_reason=power_on"
	sum := sha256.Sum256([]byte(bundle))
	chunks := 2
	per := (len(bundle) + chunks - 1) / chunks
	got := ""
	for i := 0; i < chunks; i++ {
		a, b := i*per, (i+1)*per
		if b > len(bundle) {
			b = len(bundle)
		}
		got += bundle[a:b]
	}
	if got == bundle && hex.EncodeToString(sum[:])[:12] == hex.EncodeToString(sha256Sum(bundle))[:12] {
		return fmt.Sprintf("diag_done chunks=%d bytes=%d sha256=%s… ok", chunks, len(bundle), hex.EncodeToString(sum[:])[:12])
	}
	return "diag_failed: sha256 校验不符"
}

func sha256Sum(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func (o *Ops) reboot(id, req string) string {
	d := o.devices[id]
	if !d.Online {
		return "timeout"
	}
	if d.SeenReboots[req] {
		return "duplicate（executed=false，同一 req 只执行一次）"
	}
	if d.BusyOTA {
		return "rejected: busy_ota（正在升级，拒绝重启）"
	}
	d.SeenReboots[req] = true
	d.RebootCount++
	return fmt.Sprintf("reboot_ack executed=true（该设备累计重启 %d 次）", d.RebootCount)
}

// rollout 先下发到一批设备，统计失败率；超过阈值就中止并把已成功的设备回滚到旧版本。
func (o *Ops) rollout(ids []string, reqPrefix, newVersion, oldVersion string) {
	fmt.Printf("  批次下发 %s → 设备 %v（失败率阈值 %.0f%%）\n", newVersion, ids, o.rolloutMinRate*100)
	failed, okIDs := 0, []string{}
	for _, id := range ids {
		reply, ok := o.cfgSet(id, reqPrefix+"-"+id, newVersion)
		status := "ok"
		if !ok {
			status = "FAIL"
			failed++
		}
		fmt.Printf("    %s -> %s [%s]\n", id, reply, status)
		if ok {
			okIDs = append(okIDs, id)
		}
	}
	rate := float64(failed) / float64(len(ids))
	if rate <= o.rolloutMinRate {
		fmt.Printf("  批次结果：失败 %d/%d=%.0f%% ≤ 阈值 → 继续灰度\n", failed, len(ids), rate*100)
		return
	}
	fmt.Printf("  批次结果：失败 %d/%d=%.0f%% > 阈值 → 熔断，回滚已成功的 %d 台到 %s\n",
		failed, len(ids), rate*100, len(okIDs), oldVersion)
	rolled := 0
	for _, id := range okIDs {
		reply, _ := o.cfgSet(id, "rollback-"+id, oldVersion)
		if o.devices[id].CfgVersion == oldVersion {
			rolled++
		}
		fmt.Printf("    rollback %s -> %s\n", id, reply)
	}
	fmt.Printf("  回滚完成：%d/%d 台回到 %s\n", rolled, len(okIDs), oldVersion)
}

func main() {
	o := NewOps(
		&Device{ID: "D-1001", Online: true},
		&Device{ID: "D-1002", Online: true, BusyOTA: true},
		&Device{ID: "D-1003", Online: true},
		&Device{ID: "D-1004", Online: false},
	)
	fmt.Println("[69.2-remoteops] 设备远程运维与诊断 · 原理版（纯 Go，固定输入）")

	fmt.Println("\n== 1) 远程配置 v2 下发到 3 台在线设备 + 重复请求幂等 ==")
	for _, id := range []string{"D-1001", "D-1002", "D-1003"} {
		reply, _ := o.cfgSet(id, "cfg2-"+id, "v2")
		fmt.Printf("  %s -> %s\n", id, reply)
	}
	reply, _ := o.cfgSet("D-1001", "cfg2-D-1001", "v2")
	fmt.Printf("  D-1001 重复 cfg2-D-1001 -> %s\n", reply)
	fmt.Printf("  D-1001 下发非法版本 stale -> ")
	r, _ := o.cfgSet("D-1001", "cfg-stale", "stale")
	fmt.Println(r)

	fmt.Println("\n== 2) 远程诊断：在线分 2 片上传并校验，离线设备超时重试仍失败 ==")
	fmt.Printf("  D-1001 -> %s\n", o.diag("D-1001", "diag-1"))
	fmt.Printf("  D-1004 -> %s\n", o.diag("D-1004", "diag-2"))

	fmt.Println("\n== 3) 远程重启：幂等 + 忙时拒绝 ==")
	fmt.Printf("  D-1001 rb-1 第一次 -> %s\n", o.reboot("D-1001", "rb-1"))
	fmt.Printf("  D-1001 rb-1 第二次 -> %s\n", o.reboot("D-1001", "rb-1"))
	fmt.Printf("  D-1002 rb-2（升级中）-> %s\n", o.reboot("D-1002", "rb-2"))

	fmt.Println("\n== 4) 批量灰度 v3 到 4 台：1 台离线 → 失败率 25% > 20% → 熔断回滚 v2 ==")
	o.rollout([]string{"D-1001", "D-1002", "D-1003", "D-1004"}, "cfg3", "v3", "v2")

	fmt.Println("\n== 5) 最终配置版本 ==")
	ids := []string{"D-1001", "D-1002", "D-1003", "D-1004"}
	sort.Strings(ids)
	for _, id := range ids {
		d := o.devices[id]
		fmt.Printf("  %s online=%v cfg=%s reboots=%d\n", d.ID, d.Online, d.CfgVersion, d.RebootCount)
	}
}
