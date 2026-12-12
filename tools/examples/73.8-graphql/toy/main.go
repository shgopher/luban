// 原理版：不用任何 GraphQL 库，手写一个最小的「按字段解析」执行器。
// 目的只有一个：让你亲眼看到 N+1 不是写法笨，而是「按字段解析」这个执行模型的必然结果；
// 以及 DataLoader 怎么把它合并掉。
//
// 运行：cd toy && go run .
package main

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// ---------- 模拟下游（把它想成一个数据库 / 用户服务） ----------

var (
	downCalls int // 下游被调了几次
	mu        sync.Mutex
)

func downCall(label string) {
	mu.Lock()
	downCalls++
	mu.Unlock()
	time.Sleep(200 * time.Microsecond) // 每次下游调用 0.2ms，让差距肉眼可见
	_ = label
}

func fetchUsers(ids []int) map[int]string {
	downCall("batch")
	out := make(map[int]string, len(ids))
	for _, id := range ids {
		out[id] = fmt.Sprintf("user-%d", id)
	}
	return out
}

// ---------- 数据 ----------

type order struct {
	id     string
	userID int
}

func fetchOrders() []order {
	downCall("orders")
	out := make([]order, 0, 100)
	for i := 0; i < 100; i++ {
		out = append(out, order{id: fmt.Sprintf("o-%03d", i), userID: i})
	}
	return out
}

// ---------- 最小 DataLoader：把 100 个单独请求合并成 1 个批量请求 ----------
//
// 原理：不立刻发请求，先攒起来；等同一轮的所有 resolver 都交了 id，一次批量查回去。
// 生产上用的库（dataloaden、graph-gophers/dataloader-go）做的事相同，只是多了并发与去重。

type loader struct {
	mu sync.Mutex
}

func (l *loader) load(id int, ids *[]int) string { // 收集阶段：只记 id，不查
	*ids = append(*ids, id)
	return ""
}

// dispatch：收集完之后一次性批量查（真实实现里由「本轮执行结束」或微任务触发）
func (l *loader) dispatch(ids []int) map[int]string {
	mu.Lock()
	uniq := ids[:0:0]
	seen := map[int]bool{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	mu.Unlock()
	return fetchUsers(uniq)
}

// ---------- 查询与执行 ----------

// query { orders { id user { name } } }
// GraphQL 的查询是一棵「选择集」：根上要 orders，orders 下面要 id 和 user，user 下面要 name。
// 执行器做的事就是照着这棵树，逐层逐字段调 resolver。

func execute(useLoader bool) (string, int, time.Duration) {
	downCalls = 0
	start := time.Now()

	users := map[int]string{}
	var ids []int
	var ld *loader
	if useLoader {
		ld = &loader{}
	}

	// ① orders resolver：一次，返回 100 条
	orders := fetchOrders()

	// ② 每条订单的 user resolver：GraphQL 会为列表里的**每一条**都调一次
	for _, o := range orders {
		if useLoader {
			ld.load(o.userID, &ids) // DataLoader：这一步不发请求，只记 id
		} else {
			us := fetchUsers([]int{o.userID}) // 裸 resolver：每条都发一次 → N+1
			users[o.userID] = us[o.userID]
		}
	}
	if useLoader {
		users = ld.dispatch(ids) // 一轮结束后批量查一次 → N+1 变 2
	}

	// ③ 组装响应（真实库负责这一步，这里手写让你看清形状）
	type userT struct{ Name string `json:"name"` }
	type orderT struct {
		ID   string `json:"id"`
		User userT  `json:"user"`
	}
	type respT struct {
		Orders []orderT `json:"orders"`
	}
	resp := respT{}
	for _, o := range orders {
		resp.Orders = append(resp.Orders, orderT{ID: o.id, User: userT{Name: users[o.userID]}})
	}
	b, _ := json.Marshal(resp)
	_ = b

	return fmt.Sprintf("orders[0]={id:%s user.name:%s}（共 %d 条）", resp.Orders[0].ID, resp.Orders[0].User.Name, len(resp.Orders)),
		downCalls,
		time.Since(start)
}

func main() {
	for _, useLoader := range []bool{false, true} {
		label := "裸 resolver（逐条查）"
		if useLoader {
			label = "DataLoader（批量合并）"
		}
		_, calls, took := execute(useLoader)
		fmt.Printf("%-24s 下游调用 %3d 次，耗时 %v\n", label, calls, took)
	}
	fmt.Println()
	fmt.Println("同一个查询 query { orders { id user { name } } }：")
	fmt.Println("  裸 resolver：1（orders）+ 100（user）= 101 次 —— 这就是 N+1")
	fmt.Println("  DataLoader：1（orders）+ 1（batch users）= 2 次")
	fmt.Println()
	fmt.Println("N+1 不是写法笨，是执行模型决定的：GraphQL 按「字段」解析，列表里每一条都要走一遍 user 这个字段的 resolver。")
	fmt.Println("决定权从服务端挪到了客户端（客户端写「每条要带 user.name」），合并请求的责任就落回服务端（DataLoader）。")
}
