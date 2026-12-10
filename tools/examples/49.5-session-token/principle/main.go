// 原理版：一次登录 = 一个 family，家族内 refresh token 一次性使用、链式轮转。
// 只用内存 map 和标准库，`go run .` 直接跑；目的是把「重放检测」这条状态机走一遍，
// 不是为了上生产：两个副本各持一份 map 时，同一个 token 会被两边各自轮转，家族直接分叉。
package main

import "fmt"

type token struct {
	id, family string
	used       bool
}

type store struct {
	name    string
	tokens  map[string]*token
	revoked map[string]bool // family -> 是否整体撤销
	n       int
}

func newStore(name string) *store {
	return &store{
		name:    name,
		tokens:  map[string]*token{},
		revoked: map[string]bool{},
	}
}

func (s *store) issue(family string) *token {
	s.n++
	t := &token{id: fmt.Sprintf("%s-rt-%03d", s.name, s.n), family: family}
	s.tokens[t.id] = t
	return t
}

// rotate：旧令牌立刻作废并签发新令牌；旧令牌若已被用过 → 判定重放，整族撤销。
func (s *store) rotate(oldID string) (next *token, msg string) {
	old, ok := s.tokens[oldID]
	switch {
	case !ok:
		return nil, "令牌不存在"
	case s.revoked[old.family]:
		return nil, "family 已撤销"
	case old.used:
		s.revoked[old.family] = true // 宁可踢掉整族，也不放过攻击者
		return nil, "检测到重放，撤销整个 family"
	}
	old.used = true
	return s.issue(old.family), "ok"
}

func main() {
	s := newStore("A")
	first := s.issue("fam-A")
	cur := first
	fmt.Println("| 步骤 | 动作 | 结果 |")
	fmt.Println("|---|---|---|")
	fmt.Printf("| 1 | 登录，下发 %s | ok |\n", first.id)
	for i := 2; i <= 5; i++ {
		next, msg := s.rotate(cur.id)
		fmt.Printf("| %d | 轮转 %s → %s | %s |\n", i, cur.id, next.id, msg)
		cur = next
	}
	_, m := s.rotate(first.id) // 攻击者重放第 1 个令牌
	fmt.Printf("| 6 | 攻击者重放 %s | %s |\n", first.id, m)
	_, m = s.rotate(cur.id) // 受害者手里的最新令牌一起失效
	fmt.Printf("| 7 | 受害者续期 %s | %s，必须重新登录 |\n", cur.id, m)

	// 第二个副本：同一份数据摆在两个进程里，两边各自轮转同一个 token。
	a, b := newStore("A"), newStore("B")
	shared := a.issue("fam-X")
	b.tokens[shared.id] = &token{id: shared.id, family: shared.family} // B 只拿到了同一条记录
	na, _ := a.rotate(shared.id)
	nb, _ := b.rotate(shared.id)
	fmt.Printf("\n两个副本轮转同一个 %s：A 发 %s，B 发 %s —— 家族分叉，两个都能换新\n",
		shared.id, na.id, nb.id)
	fmt.Println("这一条就是原理版上不了生产的原因：状态在各自的内存里，没有共享的、原子的判据。")

	const qps, ttl = 10000.0, 900.0
	entries := qps * ttl
	fmt.Printf("\n若每个签发的 access token 都进黑名单：%.0f 条 × 100B ≈ %.0f MB\n",
		entries, entries*100/1024/1024)
}
