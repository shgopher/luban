// 第 24 章概论的八组整数账：同一笔 A→B 转账 100 分，八种收场。
// 只用标准库；每个数字都能在正文的手算表里逐项对上。
package main

import "fmt"

type state struct {
	A, B   int // 两个库里能直接看到的余额
	frozen int // A 上被预留、还没真正扣掉的金额
	msg    int // 待投递消息条数
}

func base() state { return state{A: 1000, B: 1000} }

func main() {
	s := base()

	// 24.1 同一个库：整组改动一起提交，失败就整组撤销。
	committed := s
	committed.A, committed.B = s.A-100, s.B+100
	fmt.Printf("24.1 本地事务：提交 A=%d B=%d 合计=%d；失败回滚 A=%d B=%d\n",
		committed.A, committed.B, committed.A+committed.B, s.A, s.B)

	// 24.1/24.2 跨两个库：库 1 先扣成功，库 2 加款失败，没有撤销点。
	partial := s
	partial.A -= 100
	fmt.Printf("24.2 跨库无协议：库1扣成、库2加失败 → A=%d B=%d 合计=%d，中间态被看见\n",
		partial.A, partial.B, partial.A+partial.B)

	// 24.2 两阶段提交：prepare 只预留，协调者缺席时谁也不敢单点决定。
	prepared := s
	prepared.A, prepared.frozen = s.A-100, 100
	fmt.Printf("24.2 2PC：prepare 后 A可用=%d 冻结=%d，B挂起1笔；协调者挂 → 等待\n",
		prepared.A, prepared.frozen)
	fmt.Println("24.3 3PC：超时仍分不清挂机与网断，分区时两边判断相反，挡不住分区")

	// 24.4 TCC：Try 用业务字段冻结，Confirm 真扣，Cancel 只放冻结。
	try := s
	try.A, try.frozen = s.A-100, 100
	confirm := try
	confirm.B, confirm.frozen = try.B+100, 0
	cancel := try
	cancel.A, cancel.frozen = try.A+100, 0
	fmt.Printf("24.4 TCC：Try A可用=%d冻结=%d；Confirm A=%d B=%d；Cancel A=%d B=%d\n",
		try.A, try.frozen, confirm.A, confirm.B, cancel.A, cancel.B)

	// 24.5 Saga：每个本地事务立刻生效，失败只能沿原路补偿。
	t1 := s
	t1.A -= 100
	compensated := t1
	compensated.A += 100
	fmt.Printf("24.5 Saga：T1后 A=%d B=%d（中间态可见），T2失败 → C1补偿，终 A=%d B=%d\n",
		t1.A, t1.B, compensated.A, compensated.B)

	// 24.6 本地消息表：消息和业务在同一个库、同一个事务里落盘，再由搬运工投递。
	outbox := s
	outbox.A, outbox.msg = s.A-100, 1
	delivered := outbox
	delivered.B, delivered.msg = outbox.B+100, 0
	fmt.Printf("24.6 本地消息表：同库提交 A=%d+消息%d条；重试2次第3次送达 B=%d，消息清零\n",
		outbox.A, outbox.msg, delivered.B)

	// 24.7 事务消息：半消息不进真实队列；本地结局决定转正还是丢弃。
	fmt.Println("24.7 事务消息：本地提交转正1条可见；回滚0条可见；丢确认回查补转正1条")

	// 24.8 最大努力通知：多次通知 + 对端幂等 + 主动查询，不承诺必达。
	fmt.Println("24.8 最大努力通知：通知3次（2次失败）→ 幂等入账1次 B=1100；漏单主动查询补1次")

	// 24.9–24.12 是判据与落位，不产生新的余额数字。
	fmt.Println("24.9 选型：同库用本地事务；短且能锁用2PC；长流程跨服务用补偿/消息，代价是中间态与对账")
	fmt.Println("24.10-24.12 落地：Biz管边界、Store管SQL；事件放内存/CDC/MQ；抢购按次数→库存→支付，对账兜底")
}
