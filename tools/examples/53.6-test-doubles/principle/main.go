// 原理版：四种测试替身的差别，用一段支付逻辑 + 四个依赖实现讲清。
// 输入固定，输出可手算：dummy 占位、stub 固定回答、spy 记录调用、fake 有真实状态。
package main

import (
	"errors"
	"fmt"
)

type Order struct {
	ID     string
	Status string
	Total  int
}

type Store interface {
	Get(id string) (Order, error)
	Save(o Order) error
}

type Notifier interface {
	Notify(userID, msg string) error
}

var ErrAlreadyPaid = errors.New("already paid")

// 被测代码：只依赖 Store 和 Notifier 两个接口，不知道背后是真实现还是替身。
func Pay(s Store, n Notifier, id, userID string) error {
	o, err := s.Get(id)
	if err != nil {
		return err
	}
	if o.Status == "paid" {
		return ErrAlreadyPaid // 这条分支提前返回，通知器根本不会被调用
	}
	o.Status = "paid"
	if err := s.Save(o); err != nil {
		return err
	}
	return n.Notify(userID, "order paid: "+id)
}

// dummy：占位，方法从不被调用，只为让参数合法。
type dummyNotifier struct{}

func (dummyNotifier) Notify(string, string) error { panic("dummy.Notify 不该被调用") }

// stub：固定回答，把被测代码推到指定分支，不关心被调了几次。
type stubStore struct{ order Order }

func (s stubStore) Get(string) (Order, error) { return s.order, nil }
func (stubStore) Save(Order) error            { return nil }

// spy：包一层真实实现，同时记录调用，测完断言“做了什么”。
type spyNotifier struct{ calls []string }

func (s *spyNotifier) Notify(userID, msg string) error {
	s.calls = append(s.calls, userID+"|"+msg)
	return nil
}

// fake：能工作的简化实现，状态存在内存 map 里，行为跟真 repo 一致。
type fakeStore struct{ orders map[string]Order }

func (f *fakeStore) Get(id string) (Order, error) {
	o, ok := f.orders[id]
	if !ok {
		return Order{}, errors.New("not found")
	}
	return o, nil
}

func (f *fakeStore) Save(o Order) error {
	f.orders[o.ID] = o
	return nil
}

func main() {
	unpaid := Order{ID: "o1", Total: 1999}

	// 1) stub 把 Get 固定成“已支付”，Pay 提前返回；通知器放 dummy，它一次都不会被调。
	err := Pay(stubStore{order: Order{ID: "o1", Status: "paid"}}, dummyNotifier{}, "o1", "u1")
	fmt.Printf("stub  已支付分支 → err=%v（dummy 通知器未被调用，没 panic）\n", err)

	// 2) fake + spy：首次支付成功，状态变成 paid，通知恰好一次。
	f := &fakeStore{orders: map[string]Order{"o1": unpaid}}
	spy := &spyNotifier{}
	err = Pay(f, spy, "o1", "u1")
	fmt.Printf("fake  首次支付   → err=%v status=%s notify=%d\n", err, f.orders["o1"].Status, len(spy.calls))

	// 3) 同一个 fake 再付一次：它记住了状态，重复支付被挡住，也不再通知。
	err = Pay(f, spy, "o1", "u1")
	fmt.Printf("fake  重复支付   → err=%v notify=%d（仍是 1，没有重复通知）\n", err, len(spy.calls))
}
