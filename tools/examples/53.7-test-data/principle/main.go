// 53.7 原理版：测试数据管理的四件事——独立、确定、最小、可清理。
// 只用标准库，go run . 即可跑，不依赖任何数据库。
package main

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type User struct {
	ID        string
	Email     string
	Plan      string
	CreatedAt time.Time
}

// MemRepo 是一个带锁的内存仓库，模拟"测试数据库"。
type MemRepo struct {
	mu    sync.Mutex
	users map[string]User
}

func NewMemRepo() *MemRepo { return &MemRepo{users: map[string]User{}} }

func (r *MemRepo) Save(u User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.users[u.ID]; dup {
		return fmt.Errorf("duplicate id %q", u.ID)
	}
	r.users[u.ID] = u
	return nil
}

func (r *MemRepo) Delete(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.users, id)
}

func (r *MemRepo) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.users)
}

// Factory 把"唯一 ID + 固定时钟 + 字段默认值"集中在一处。
type Factory struct {
	prefix string
	seq    atomic.Int64
	now    func() time.Time
}

func NewFactory(prefix string, now func() time.Time) *Factory {
	return &Factory{prefix: prefix, now: now}
}

func (f *Factory) User(mut ...func(*User)) User {
	n := f.seq.Add(1)
	u := User{
		ID:        fmt.Sprintf("%s-%04d", f.prefix, n),
		Email:     fmt.Sprintf("%s+%04d@example.test", f.prefix, n),
		Plan:      "free",
		CreatedAt: f.now(),
	}
	for _, m := range mut { // 局部覆盖：只改这个测试关心的字段
		m(&u)
	}
	return u
}

func main() {
	fixed := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)

	// ---- 手算表：factory 决定的前三个 User，可直接预测 ----
	fmt.Println("=== 手算表：factory 决定的前三个 User（前缀 t）===")
	fmt.Println(" n | ID      | Email                | Plan | CreatedAt")
	hand := NewFactory("t", func() time.Time { return fixed })
	for i, u := range []User{hand.User(), hand.User(), hand.User()} {
		fmt.Printf(" %d | %-7s | %-20s | %-4s | %s\n", i+1, u.ID, u.Email, u.Plan, u.CreatedAt.Format("2006-01-02 15:04:05 MST"))
	}

	// ---- 独立 + 可清理：20 个并发，各自造数、各自注册 cleanup ----
	repo := NewMemRepo()
	f := NewFactory("p", func() time.Time { return fixed })
	var mu sync.Mutex
	var cleanups []string
	var wg sync.WaitGroup
	errs := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			u := f.User(func(u *User) { u.Plan = "pro" }) // 局部覆盖默认值
			if err := repo.Save(u); err != nil {
				mu.Lock()
				errs++
				mu.Unlock()
				return
			}
			mu.Lock()
			cleanups = append(cleanups, u.ID)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Strings(cleanups)

	fmt.Println("\n=== 并行 20 个测试（前缀 p，独立 + 可清理）===")
	fmt.Printf("ID 范围：%s .. %s\n", cleanups[0], cleanups[len(cleanups)-1])
	fmt.Printf("保存冲突数：%d（期望 0）\n", errs)
	fmt.Printf("保存后仓库条数：%d（期望 20）\n", repo.Count())

	// LIFO：后注册的先执行，模拟 testing 的 t.Cleanup。
	for i := len(cleanups) - 1; i >= 0; i-- {
		repo.Delete(cleanups[i])
	}
	fmt.Printf("清理后仓库条数：%d（期望 0）\n", repo.Count())

	// ---- 确定：所有 User 的 CreatedAt 都等于注入的固定时钟 ----
	f2 := NewFactory("d", func() time.Time { return fixed })
	a, b := f2.User(), f2.User()
	fmt.Println("\n=== 确定性：固定时钟 ===")
	fmt.Printf("注入 fixed=%s\n", fixed.Format("2006-01-02 15:04:05 MST"))
	fmt.Printf("a.CreatedAt==fixed：%v  b.CreatedAt==fixed：%v\n", a.CreatedAt.Equal(fixed), b.CreatedAt.Equal(fixed))

	// ---- 唯一性：factory 连造的 ID 不重复 ----
	f3 := NewFactory("u", func() time.Time { return fixed })
	seen := map[string]bool{}
	dup := 0
	for i := 0; i < 100; i++ {
		id := f3.User().ID
		if seen[id] {
			dup++
		}
		seen[id] = true
	}
	fmt.Println("\n=== 唯一性：连造 100 个 ID ===")
	fmt.Printf("重复 ID 个数：%d（期望 0）\n", dup)

	// ---- 反例：把唯一 ID 换成硬编码常量，第二次就撞 ----
	badRepo := NewMemRepo()
	_ = badRepo.Save(User{ID: "1"})
	err := badRepo.Save(User{ID: "1"})
	fmt.Println("\n=== 反例：硬编码固定 ID ===")
	fmt.Printf("第二次插入固定 id=1：%v\n", err)
}
