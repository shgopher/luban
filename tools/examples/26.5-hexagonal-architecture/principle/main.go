// 原理版：一个核心，两个入口，两个出口。全部在内存里跑，不需要数据库。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"hex265/core"
)

// ---- 左侧：驱动适配器，只做"协议/命令 → 用例参数"的翻译 ----
type httpAdapter struct{ uc *core.CancelOrder }

func (a *httpAdapter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/orders/"), "/cancel")
	var body struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	o, err := a.uc.Handle(r.Context(), id, body.Reason)
	if err != nil {
		code := http.StatusInternalServerError
		switch {
		case errors.Is(err, core.ErrNotFound):
			code = http.StatusNotFound
		case errors.Is(err, core.ErrShipped):
			code = http.StatusConflict
		case errors.Is(err, core.ErrEmptyReason):
			code = http.StatusBadRequest
		}
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"order_id": o.ID, "status": o.Status})
}

type cliAdapter struct{ uc *core.CancelOrder }

func (c *cliAdapter) Run(id, reason string) string {
	if _, err := c.uc.Handle(context.Background(), id, reason); err != nil {
		return "CLI " + id + " -> err=" + err.Error()
	}
	return "CLI " + id + " -> ok"
}

// ---- 右侧：被驱动适配器，实现核心定义的端口 ----
type memoryRepo struct{ orders map[string]*core.Order }

func (r *memoryRepo) Find(_ context.Context, id string) (*core.Order, error) {
	o, ok := r.orders[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", core.ErrNotFound, id)
	}
	return o, nil
}
func (r *memoryRepo) Save(_ context.Context, o *core.Order) error {
	r.orders[o.ID] = o
	return nil
}

type logBus struct{ events []string }

func (b *logBus) Publish(_ context.Context, topic string, payload map[string]any) error {
	raw, _ := json.Marshal(payload)
	b.events = append(b.events, topic+" "+string(raw))
	return nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func main() {
	repo := &memoryRepo{orders: map[string]*core.Order{
		"O1": {ID: "O1", Status: "PAID"},
		"O2": {ID: "O2", Status: "SHIPPED"},
		"O3": {ID: "O3", Status: "CREATED"},
	}}
	bus := &logBus{}
	uc := core.NewCancelOrder(repo, bus, fixedClock{time.Date(2026, 10, 24, 16, 0, 0, 0, time.UTC)})

	h := &httpAdapter{uc: uc}
	for _, tc := range []struct{ path, body string }{
		{"/orders/O1/cancel", `{"reason":"用户改主意"}`},
		{"/orders/O2/cancel", `{"reason":"下错单"}`},
		{"/orders/O9/cancel", `{"reason":"测试"}`},
		{"/orders/O1/cancel", `{"reason":"重复取消"}`},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))
		fmt.Printf("HTTP %-22s -> %d %s", tc.path, rec.Code, rec.Body.String())
	}

	cli := &cliAdapter{uc: uc}
	fmt.Println(cli.Run("O3", "重复下单"))
	fmt.Printf("最终：O1=%s O3=%s（O3 版本号 %d）\n", repo.orders["O1"].Status, repo.orders["O3"].Status, repo.orders["O3"].Version)
	fmt.Println("事件：")
	for _, e := range bus.events {
		fmt.Println("  " + e)
	}
}
