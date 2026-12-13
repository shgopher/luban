// 31.1 原理版：把「命令」和「事件」跑成两条路。
// 只用标准库；在 Linux / macOS 上 go run main.go 即可复现。
package main

import (
	"fmt"
	"sync"
)

// Command 是「请你做」：有明确处理者，可能拒绝，必须有结果。
type Command struct {
	ID, Type, IdempotencyKey string
	Amount                   int
}

// Event 是「已经发生」：只陈述事实，谁听都行，不能拒绝。
type Event struct {
	ID, Type, CausationID string
	Amount                int
}

// Envelope 只是信封：负责路由与追踪，不决定业务语义。
type Envelope struct {
	ID, Type, TraceID string
	SchemaVersion     int
	Payload           any
}

type Result struct {
	OK      bool
	Reason  string
	Receipt string
}

type CommandHandler struct {
	mu   sync.Mutex
	seen map[string]Result
}

func (h *CommandHandler) Handle(c Command) Result {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r, ok := h.seen[c.IdempotencyKey]; ok {
		return Result{r.OK, "duplicate-of-first-result", r.Receipt} // 重放第一次结果，不重复执行
	}
	r := Result{true, "accepted", "pay-" + c.ID}
	if c.Amount <= 0 {
		r = Result{false, "rejected: amount-must-be-positive", ""}
	}
	h.seen[c.IdempotencyKey] = r
	return r
}

type Subscriber func(Event) error

type Bus struct {
	subs []Subscriber
	dlq  []string
}

func (b *Bus) Publish(e Event) {
	for _, sub := range b.subs {
		err := retry(sub, e)
		if err != nil {
			b.dlq = append(b.dlq, fmt.Sprintf("%s→%s", e.ID, err))
		}
	}
}

func retry(sub Subscriber, e Event) error {
	var err error
	for i := 1; i <= 2; i++ {
		if err = sub(e); err == nil {
			return nil
		}
	}
	return err
}

func main() {
	h := &CommandHandler{seen: map[string]Result{}}
	c1 := Command{"c-1", "PlaceOrder", "req-42", 99}
	c2 := c1 // 客户端重试：同一个幂等键
	c3 := Command{"c-2", "PlaceOrder", "req-43", 0}

	for _, c := range []Command{c1, c2, c3} {
		r := h.Handle(c)
		fmt.Printf("command %s key=%s -> ok=%v reason=%s receipt=%s\n",
			c.ID, c.IdempotencyKey, r.OK, r.Reason, r.Receipt)
	}

	e := Event{"e-1", "OrderPlaced", "c-1", 99}
	env := Envelope{e.ID, e.Type, "t-1", 1, e}
	fmt.Printf("envelope id=%s type=%s version=%d payload=%+v\n",
		env.ID, env.Type, env.SchemaVersion, env.Payload)

	bus := &Bus{subs: []Subscriber{
		func(x Event) error { fmt.Printf("event %s -> inventory: reserved\n", x.ID); return nil },
		func(x Event) error { return fmt.Errorf("points-service-unavailable") },
	}}
	bus.Publish(e)
	fmt.Printf("dlq=%v\n", bus.dlq)
}
