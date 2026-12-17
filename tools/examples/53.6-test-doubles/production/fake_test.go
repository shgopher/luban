package doubles

import (
	"errors"
	"testing"
)

// fake 测试：断言“发生了什么”。订单状态变成 paid、通知恰好一次。
// 被测代码内部先 Save 还是先 Notify、调几次私有方法，fake 测试一概不关心。
type memStore struct{ orders map[string]Order }

func (m *memStore) Get(id string) (Order, error) {
	o, ok := m.orders[id]
	if !ok {
		return Order{}, errors.New("not found")
	}
	return o, nil
}
func (m *memStore) Save(o Order) error { m.orders[o.ID] = o; return nil }

type recordingNotifier struct{ calls []string }

func (r *recordingNotifier) Notify(userID, msg string) error {
	r.calls = append(r.calls, userID+"|"+msg)
	return nil
}

func TestPay_WithFake(t *testing.T) {
	store := &memStore{orders: map[string]Order{"o1": {ID: "o1", Status: "unpaid", Total: 1999}}}
	notify := &recordingNotifier{}
	svc := NewService(store, notify)

	if err := svc.Pay("o1", "u1"); err != nil {
		t.Fatalf("Pay() = %v, want nil", err)
	}
	if got := store.orders["o1"].Status; got != "paid" {
		t.Fatalf("status = %q, want paid", got)
	}
	if len(notify.calls) != 1 {
		t.Fatalf("notify calls = %d, want 1", len(notify.calls))
	}
}

// 故障路径：存储返回错误时，通知不应发生。用的是 stub（固定错误），不是 mock。
type failingStore struct{ err error }

func (f failingStore) Get(string) (Order, error) { return Order{}, f.err }
func (f failingStore) Save(Order) error          { return f.err }

func TestPay_StoreDown(t *testing.T) {
	notify := &recordingNotifier{}
	svc := NewService(failingStore{err: errors.New("db down")}, notify)
	if err := svc.Pay("o1", "u1"); err == nil {
		t.Fatal("Pay() = nil, want error")
	}
	if len(notify.calls) != 0 {
		t.Fatalf("notify calls = %d, want 0", len(notify.calls))
	}
}
