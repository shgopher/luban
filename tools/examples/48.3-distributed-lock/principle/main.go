// 48.3 分布式锁 · 原理版：租约 + 单调 token + 校验 token 的存储
//
// 一个进程里放三样东西：锁服务、存储、两个客户端。时钟是逻辑时钟（单位秒），
// 这样「暂停 6 秒」不用真的等 6 秒，也能和正文的手算表逐个时刻对上。
package main

import "fmt"

// lease 是一份租约：谁在什么时候之前有资格写。
// 注意它只有「到期时刻」，没有「还在不在跑」——锁服务看不见客户端是否卡住。
type lease struct {
	holder string
	expire int
}

type lockService struct {
	now int    // 逻辑时钟
	l   lease  // 当前租约
	seq uint64 // 单调递增的授权号，只增不减
}

// acquire 只有两条逻辑：租约还有效就不给；给了就把 seq 加一。
func (s *lockService) acquire(who string, ttl int) (uint64, bool) {
	if s.now < s.l.expire {
		return 0, false
	}
	s.seq++
	s.l = lease{holder: who, expire: s.now + ttl}
	return s.seq, true
}

// store 是真正被修改的地方。fencing 的全部工作就是这里一行比较。
type store struct {
	lastToken uint64
	value     int
}

func (st *store) write(token uint64, delta int) (bool, string) {
	if token <= st.lastToken {
		return false, fmt.Sprintf("拒绝 token=%d（已见过 %d），value 仍是 %d", token, st.lastToken, st.value)
	}
	st.lastToken = token
	st.value += delta
	return true, fmt.Sprintf("接受 token=%d，value=%d", token, st.value)
}

func main() {
	// 场景一：存储不认识 token——这是 2014 年最常见的写法，也是事故的起点。
	fmt.Println("场景一：只有锁，没有 fencing（TTL=5s，A 在 t=2 暂停 6s）")
	lk := &lockService{now: 0}
	naive := 100 // 直接改数字，不谈 token
	lk.acquire("A", 5)
	fmt.Println("  t=0   A 拿锁，租约到 t=5")
	lk.now = 2
	fmt.Println("  t=2   A 进入长暂停（GC / STW / VM 迁移），它什么都没做错")
	lk.now = 5
	lk.acquire("B", 5)
	fmt.Println("  t=5   租约到期，B 拿锁，租约到 t=10")
	naive--
	fmt.Println("  t=6   B 扣库存 -1 →", naive)
	lk.now = 8
	fmt.Println("  t=8   A 醒来，它仍认为自己持锁（没有任何通知）")
	naive--
	fmt.Println("  t=8   A 也扣库存 -1 →", naive)
	fmt.Printf("  结果：同一件商品被扣了两次，value=%d（只该 99）\n\n", naive)

	// 场景二：同样的事，存储改成校验单调 token。
	fmt.Println("场景二：同一时间线，存储校验单调 token")
	lk2 := &lockService{now: 0}
	st2 := &store{value: 100}
	aTok, _ := lk2.acquire("A", 5)
	fmt.Printf("  t=0   A 拿锁，token=%d，租约到 t=5\n", aTok)
	lk2.now = 2
	fmt.Println("  t=2   A 进入长暂停")
	lk2.now = 5
	bTok, _ := lk2.acquire("B", 5)
	fmt.Printf("  t=5   租约到期，B 拿锁，token=%d\n", bTok)
	_, msg := st2.write(bTok, -1)
	fmt.Printf("  t=6   B 扣库存 -1：%s\n", msg)
	lk2.now = 8
	fmt.Printf("  t=8   A 醒来，带 token=%d 继续写\n", aTok)
	okA, msg := st2.write(aTok, -1)
	fmt.Printf("  t=8   A 扣库存 -1：%s（这一次写成功了吗：%v）\n", msg, okA)
	fmt.Printf("  结果：只扣了一次，value=%d\n\n", st2.value)

	// 场景三：token 只保证顺序，不保证「先落地的那次不会被后来的覆盖」。
	fmt.Println("场景三：fencing 拦不住的那一半（A 的写先落地，B 的写后落地）")
	lk3 := &lockService{now: 0}
	st3 := &store{value: 100}
	a2, _ := lk3.acquire("A", 5)
	lk3.now = 5
	b2, _ := lk3.acquire("B", 5)
	_, msg = st3.write(a2, -1) // A 的写先到：token=201 被接受
	fmt.Printf("  A 的写先到：%s\n", msg)
	_, msg = st3.write(b2, -1) // B 的写后到：token=202 也被接受
	fmt.Printf("  B 的写后到：%s\n", msg)
	fmt.Printf("  结果：两次写都被接受，value=%d；如果业务写的是「置为 99」而不是「减 1」，A 那次就静默丢了\n", st3.value)
}
