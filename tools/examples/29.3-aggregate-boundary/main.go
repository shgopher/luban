// 原理版：纯 Go 标准库演示「版本号 = 并发边界」与单聚合写吞吐上限。
// 跑法：GO111MODULE=off go run main.go
package main

import (
	"errors"
	"fmt"
)

type Order struct {
	ID      string
	Version int
	Total   int // 元，整数避免浮点误差
	Status  string
}

var ErrConflict = errors.New("版本冲突")

func show(err error) string {
	if err == nil {
		return "OK"
	}
	return err.Error()
}

type Repo struct{ row Order }

// Load 返回带版本号的一份快照；它只是复印件，改它不会动库里的行。
func (r *Repo) Load() Order { return r.row }

// Save 只在期望版本与当前行一致时写入，并把版本 +1。
func (r *Repo) Save(o Order, expect int) error {
	if r.row.Version != expect {
		return fmt.Errorf("%w：期望 v%d，实际 v%d", ErrConflict, expect, r.row.Version)
	}
	o.Version = expect + 1
	r.row = o
	return nil
}

func main() {
	repo := &Repo{row: Order{ID: "ord-1001", Version: 1, Total: 129, Status: "pending"}}
	a, b := repo.Load(), repo.Load() // 两个命令几乎同时读到 v1
	fmt.Printf("两个命令都读到：v%d，总价 %d 元\n", a.Version, a.Total)

	a.Total = a.Total + 30 // cmd1：加一行 30 元
	fmt.Printf("cmd1 写回 expect=1, total=%d -> %s，当前 v%d\n", a.Total, show(repo.Save(a, 1)), repo.row.Version)

	b.Status = "cancelled" // cmd2：基于 v1 取消，仍带着旧总价 129
	err := repo.Save(b, 1)
	fmt.Printf("cmd2 写回 expect=1, total=%d -> %s\n", b.Total, show(err))

	if errors.Is(err, ErrConflict) {
		cur := repo.Load() // 重试第一步：重新加载，不是把旧快照再存一次
		cur.Status = "cancelled"
		fmt.Printf("重试：重新读到 v%d，保留 cmd1 的总价 %d -> %s，当前 v%d\n",
			cur.Version, cur.Total, show(repo.Save(cur, cur.Version)), repo.row.Version)
	}

	fmt.Println("\n事务时长 -> 单聚合写上限（1 / 事务时长，算术值）")
	for _, ms := range []int{2, 5, 10, 20, 50} {
		fmt.Printf("%2d ms -> %3d 写/秒；100 个实例仍是 %3d 写/秒\n", ms, 1000/ms, 1000/ms)
	}
}
