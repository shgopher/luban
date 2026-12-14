package main

import "fmt"

// coordinator 只有三项状态：当前持有者、到期时刻、下一次授权编号。
// 真实锁服务把这三项放在多副本里（见正文「协调者」一节）。
type coordinator struct {
	owner string
	until int
	seq   int64 // 从 41 起，第一次授权得到原稿里的 token=42
}

// acquire 是「请求—授权」两步在协调者内部的判定；网络往返没有在这里模拟。
func (c *coordinator) acquire(who string, now, ttl int) (int64, bool) {
	if c.owner != "" && c.until > now {
		return 0, false
	}
	c.seq++
	c.owner, c.until = who, now+ttl
	return c.seq, true
}

// 存储侧记住「已接受过的最大编号」。编号更小 = 旧持有者的迟到写；
// 相等 = 当前持有者连续写，放行（真实存储用 mod_revision 比较实现）。
func write(lastSeen, token int64) string {
	if token < lastSeen {
		return fmt.Sprintf("REJECT stale token=%d < last=%d", token, lastSeen)
	}
	return fmt.Sprintf("ACCEPT token=%d >= last=%d", token, lastSeen)
}

func main() {
	c := &coordinator{seq: 41}
	tokA, okA := c.acquire("A", 0, 15)
	fmt.Printf("[1] t=0  A acquire(ttl=15)  -> token=%d ok=%v 到期 t=%d（一次往返）\n", tokA, okA, c.until)
	tokB, okB := c.acquire("B", 3, 15)
	fmt.Printf("[2] t=3  B acquire          -> token=%d ok=%v 原因=A 未到期\n", tokB, okB)
	tokC, okC := c.acquire("B", 21, 15)
	fmt.Printf("[3] t=21 A 暂停超过 t=15，B 再请求 -> token=%d ok=%v 到期 t=%d\n", tokC, okC, c.until)

	last := int64(0)
	fmt.Printf("[4] last=0  B 写 token=%d  -> %s\n", tokC, write(last, tokC))
	last = tokC
	fmt.Printf("[5] last=%d A 恢复后写 token=%d -> %s\n", last, tokA, write(last, tokA))
	fmt.Printf("[6] last=%d B 连续写 token=%d -> %s\n", last, tokC, write(last, tokC))
	fmt.Println("[7] 数字：TTL=15s，续租间隔=ttl/3=5s，故障后自动释放 <= 15s，加锁 1 RTT")
}
