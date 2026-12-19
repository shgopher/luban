package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// 原理版：不依赖数据库，只用标准库看清两件事——
// 1) 审计记录怎么用哈希链串起来、改一条为什么会被抓到；
// 2) RTO 怎么由六段相加、RPO 怎么由“复制延迟 × 写入速率”换算成丢多少笔。
//
// 生产版（PostgreSQL 16 只追加审计表 + 同步流复制）见 76.5/pg/。
type Audit struct {
	Seq                   int
	Actor, Action, Detail string
	Prev, Hash            string
}

// digest 把上一条哈希和本条内容揉成一个新哈希。
// 初始 prev_hash 是 64 个 0、公式与生产版一致；计算用完整 64 位 hex，屏幕只打印前 16 位。
func digest(prev, actor, action, detail string) string {
	h := sha256.Sum256([]byte(prev + "|" + actor + "|" + action + "|" + detail))
	return hex.EncodeToString(h[:])
}

const zeroHash = "0000000000000000000000000000000000000000000000000000000000000000"

func build(ops []Audit) []Audit {
	prev := zeroHash
	for i := range ops {
		ops[i].Prev = prev
		ops[i].Hash = digest(prev, ops[i].Actor, ops[i].Action, ops[i].Detail)
		prev = ops[i].Hash
	}
	return ops
}

type broken struct {
	Seq  int
	Why  string
	Line string
}

// verify 逐条重算：前序哈希接不上、或本条哈希与内容不符，都记一处异常。
func verify(ops []Audit) []broken {
	var bad []broken
	prev := zeroHash
	for i := range ops {
		if ops[i].Prev != prev {
			bad = append(bad, broken{ops[i].Seq, "前序哈希对不上", "prev=" + ops[i].Prev[:16] + " 期望=" + prev[:16]})
		}
		if ops[i].Hash != digest(ops[i].Prev, ops[i].Actor, ops[i].Action, ops[i].Detail) {
			bad = append(bad, broken{ops[i].Seq, "内容哈希不匹配", "hash=" + ops[i].Hash[:16]})
		}
		prev = ops[i].Hash
	}
	return bad
}

// pad 按显示宽度补空格：中文字符占两格，%-8s 会算错列。
func pad(s string, width int) string {
	w := 0
	for _, r := range s {
		if r > 127 {
			w += 2
		} else {
			w++
		}
	}
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func report(label string, ops []Audit) {
	bad := verify(ops)
	if len(bad) == 0 {
		fmt.Printf("%s：整链有效（%d 条，0 处异常）\n", label, len(ops))
		return
	}
	fmt.Printf("%s：断链，共 %d 处异常\n", label, len(bad))
	for _, b := range bad {
		fmt.Printf("  seq=%d %s（%s）\n", b.Seq, b.Why, b.Line)
	}
}

func main() {
	fmt.Println("== 1. 审计留痕：操作日志哈希链 ==")
	ops := build([]Audit{
		{Seq: 1, Actor: "ops-li", Action: "开户", Detail: "客户 C9001 开立 I 类户，证件已核验"},
		{Seq: 2, Actor: "ops-li", Action: "限额变更", Detail: "C9001 单笔限额 50000→20000，附审批单 SP-771"},
		{Seq: 3, Actor: "ops-wang", Action: "手工调账", Detail: "内部户 2002 转入 1000 元，双人复核：ops-zhao"},
		{Seq: 4, Actor: "ops-zhao", Action: "复核", Detail: "同意调账凭证 CZ-012，核对原始流水 P03"},
		{Seq: 5, Actor: "ops-li", Action: "导出", Detail: "导出 T 日流水 1200 条，用途：监管报送"},
	})
	for _, o := range ops {
		fmt.Printf("seq=%d %s %s hash=%s\n", o.Seq, pad(o.Actor, 10), pad(o.Action, 10), o.Hash[:16])
	}
	report("校验结果", ops)

	// 攻击者改第 3 条金额，并顺手重算第 3 条自己的哈希，想让本条也蒙混过关
	ops[2].Detail = "内部户 2002 转入 10000 元，双人复核：ops-zhao"
	ops[2].Hash = digest(ops[2].Prev, ops[2].Actor, ops[2].Action, ops[2].Detail)
	report("篡改 seq=3 并重算第 3 条哈希后", ops)
	fmt.Println("结论：改一条必须把它后面所有条的 Prev 和 Hash 全部重算；链尾摘要已对外报送，重算也过不了锚点比对。\n")

	fmt.Println("== 2. RTO 逐段估算（单位为秒；取值为示例假设，需按演练校准）==")
	steps := []struct {
		Name string
		Sec  int
	}{
		{"故障探测（心跳 3 次 × 5s）", 15},
		{"切换决策（值班 + 双人复核）", 60},
		{"流量切换（DNS TTL 30s + 网关生效）", 30},
		{"备库提升为主（改复制拓扑 + fencing）", 20},
		{"应用预热（连接池/缓存/热点数据）", 90},
		{"切换后 5 项数据校验", 150},
	}
	cum := 0
	for _, s := range steps {
		cum += s.Sec
		fmt.Printf("%s %4ds  累计 %3d 秒\n", pad(s.Name, 44), s.Sec, cum)
	}
	fmt.Printf("本机估算端到端 RTO = %d 秒 ≈ %.1f 分钟（六段之和，口径含探测/决策/预热/校验）\n\n",
		cum, float64(cum)/60)

	fmt.Println("== 3. RPO 估算：丢多少笔 = 复制延迟 × 写入速率 ==")
	lagSec, tps := 2.0, 1200.0
	for _, l := range []float64{0.2, 2.0, 30.0} {
		fmt.Printf("复制延迟 %5.1fs × %4.0f TPS → 最多丢 %6.0f 笔\n", l, tps, l*tps)
	}
	fmt.Printf("本次取值：延迟 %.1fs、写入 %.0f TPS → RPO ≈ %.0f 笔 ≈ %.0f 秒的写入量\n\n",
		lagSec, tps, lagSec*tps, lagSec)

	fmt.Println("== 4. 四种形态的 RTO / RPO（经验量级，按实际演练校准）==")
	for _, s := range []struct{ form, rto, rpo, cost string }{
		{"冷备（备份介质）", "小时级（4–8h）", "小时级（丢最后一次备份后的写入）", "1x"},
		{"温备（备机常驻不接流）", "10–40min", "分钟级（异步复制延迟）", "1.5–2x"},
		{"热备（同城，可接流）", "1–5min", "秒级（同步/半同步复制）", "2–3x"},
		{"两地三中心 / 双活", "秒级–0", "0–秒级（按复制模式定）", "4x 以上"},
	} {
		fmt.Printf("%s RTO %s RPO %s 成本 %s\n", pad(s.form, 26), pad(s.rto, 14), pad(s.rpo, 36), s.cost)
	}

	fmt.Println("\n== 5. 回切（切回来）的代价 ==")
	for _, s := range []struct {
		item string
		sec  int
	}{
		{"确认原主库数据已补齐（追平新增写入）", 300},
		{"回切流量（灰度 1%→10%→100%）", 180},
		{"回切后双跑校验", 120},
	} {
		fmt.Printf("%s %4ds\n", pad(s.item, 40), s.sec)
	}
	fmt.Println("回切总耗时 600 秒 = 10 分钟：切换方案必须把回切成本一起写进预案。")
}