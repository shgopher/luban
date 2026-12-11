// 原理版：一个进程内的小 broker。
//
// 它不靠 if 把重复次数算出来，而是真的走三条路径：
//   - 追加日志（broker.log）
//   - 生产端 ack 在回程丢掉，只能重发同一条 (pid, seq)
//   - 消费端处理完一批、提交位点之前进程被杀，重启后从上次提交的位点重放
//
// 三个开关对应生产版里的三个真实配置：
//
//	idem  = Kafka 的 enable.idempotence（broker 按 PID + 序列号查重）
//	txn   = Kafka 事务（副作用与位点一起提交或一起回滚）
//	dedup = 消费端幂等写（唯一键；重复消息只落一份）
package main

import "fmt"

const (
	msgs    = 1000 // 业务上唯一的消息数
	ackLoss = 5    // 每 5 条有 1 条 ack 在回程丢了，生产端只能重发
	batch   = 10   // 每 10 条提交一次位点
	crashAt = 500  // 处理到第 500 条、提交位点之前被打死
)

type entry struct {
	biz string // 业务 ID：判断"这两条是不是同一条消息"
	pid int    // 生产者 ID（Kafka 里叫 PID）
	seq int    // 序列号
}

type broker struct {
	log  []entry
	seen map[int]int // pid -> 已接受的最大 seq
	idem bool
}

// produce 写一条；返回 false 表示 broker 认出这是重发，丢掉了。
func (b *broker) produce(e entry) bool {
	if b.idem {
		if last, ok := b.seen[e.pid]; ok && e.seq <= last {
			return false
		}
		b.seen[e.pid] = e.seq
	}
	b.log = append(b.log, e)
	return true
}

// send 是生产端：写完等 ack；某些 ack 丢了，它就重发同一条。
func send(b *broker) {
	for i := 0; i < msgs; i++ {
		e := entry{biz: fmt.Sprintf("m%04d", i), pid: 1, seq: i}
		b.produce(e)
		if i%ackLoss == 0 { // ack 丢在回程：生产端并不知道已经写成功
			b.produce(e) // 重发，pid 和 seq 都不变
		}
	}
}

type consumer struct {
	b         *broker
	off       int            // 当前读到的位置
	committed int            // 已提交的位点
	side      map[string]int // 副作用账本：业务 ID -> 真正执行的次数
	dedup     bool
	txn       bool
	crashed   bool
}

// apply 执行副作用。txn 打开时先写进暂存区，提交时才落账。
func (c *consumer) apply(e entry, staged map[string]int) {
	if c.dedup {
		if c.side[e.biz] > 0 || staged[e.biz] > 0 {
			return // 唯一键挡住：这条业务消息已经处理过
		}
	}
	if c.txn {
		staged[e.biz]++
		return
	}
	c.side[e.biz]++
}

func (c *consumer) run() {
	for c.off < len(c.b.log) {
		end := c.off + batch
		if end > len(c.b.log) {
			end = len(c.b.log)
		}
		staged := map[string]int{}
		for i := c.off; i < end; i++ {
			c.apply(c.b.log[i], staged)
		}
		if !c.crashed && end >= crashAt {
			c.crashed = true
			return // 事务：暂存区连同位点一起丢；非事务：副作用已生效，位点没动
		}
		if c.txn {
			for k, v := range staged {
				c.side[k] += v
			}
		}
		c.committed, c.off = end, end
	}
}

// run 跑一次"生产 + 消费 + 崩溃重启"，返回日志条数与副作用次数。
func run(idem, txn, dedup bool) (logN, effects int) {
	b := &broker{seen: map[int]int{}, idem: idem}
	send(b)

	first := &consumer{b: b, side: map[string]int{}, dedup: dedup, txn: txn}
	first.run() // 崩在提交之前
	restart := &consumer{
		b: b, off: first.committed, committed: first.committed,
		side: first.side, dedup: dedup, txn: txn, crashed: true,
	}
	restart.run()

	for _, v := range restart.side {
		effects += v
	}
	return len(b.log), effects
}

// runAtMost 是"先记位点、后干活"：位点提交了才算处理过，崩在两者之间就丢。
func runAtMost() (done, lost int) {
	b := &broker{seen: map[int]int{}, idem: true}
	send(b)
	committed, crashed := 0, false
	for committed < len(b.log) {
		end := committed + batch
		if end > len(b.log) {
			end = len(b.log)
		}
		if !crashed && end >= crashAt {
			crashed = true
			lost += end - committed // 位点已提交，消息还没处理，重启后直接从 end 接着跑
			committed = end
			continue
		}
		done += end - committed
		committed = end
	}
	return done, lost
}

func main() {
	maxLog := float64(msgs) * (1 + 1.0/ackLoss)

	fmt.Printf("场景：%d 条唯一消息，每 %d 条丢 1 次 ack（生产端重发），每 %d 条提交位点，第 %d 条提交前被杀\n\n",
		msgs, ackLoss, batch, crashAt)

	fmt.Println("=== 一、三种语义的最小对照（只差一个提交顺序） ===")
	proc, lost := runAtMost()
	fmt.Printf("at-most-once（先提交位点，再干活）：处理 %d 条，丢 %d 条\n", proc, lost)

	b := &broker{seen: map[int]int{}, idem: true}
	send(b)
	c := &consumer{b: b, side: map[string]int{}, crashed: false}
	c.run()
	c2 := &consumer{b: b, off: c.committed, committed: c.committed, side: c.side, crashed: true}
	c2.run()
	eff := 0
	for _, v := range c2.side {
		eff += v
	}
	fmt.Printf("at-least-once（先干活，再提交位点）：处理 %d 条，重复 %d 条\n", eff, eff-msgs)
	fmt.Printf("日志里一共 %d 条（理论上限 %.0f：%d 条唯一 + %d 条重发）\n\n", len(b.log), maxLog, msgs, msgs/ackLoss)

	fmt.Println("=== 二、八个开关组合（生产幂等 / 事务 / 消费去重） ===")
	fmt.Println("幂等\t事务\t去重\t日志条数\t副作用次数\t重复\t语义")
	for _, combo := range []struct {
		idem, txn, dedup bool
	}{
		{false, false, false},
		{true, false, false},
		{false, true, false},
		{false, false, true},
		{true, true, false},
		{true, false, true},
		{false, true, true},
		{true, true, true},
	} {
		logN, effects := run(combo.idem, combo.txn, combo.dedup)
		dup := effects - msgs
		sem := "at-least-once"
		if dup == 0 {
			sem = "exactly-once（效果）"
		}
		fmt.Printf("%v\t%v\t%v\t%d\t\t%d\t\t%d\t\t%s\n",
			combo.idem, combo.txn, combo.dedup, logN, effects, dup, sem)
	}
}
