package doubles

import (
	"testing"

	"go.uber.org/mock/gomock"
)

// mock 测试：预设“怎么调用”。Save 之后必须 Notify，且参数精确匹配。
// 一旦被测代码改了调用形状（哪怕对外行为不变），这个测试就红——这正是它的价值，也是它的代价。
func TestPay_WithMock(t *testing.T) {
	ctrl := gomock.NewController(t)
	store := NewMockStore(ctrl)
	notify := NewMockNotifier(ctrl)

	store.EXPECT().Get("o1").Return(Order{ID: "o1", Status: "unpaid", Total: 1999}, nil)
	store.EXPECT().Save(Order{ID: "o1", Status: "paid", Total: 1999}).Return(nil)
	notify.EXPECT().Notify("u1", "order paid: o1").Return(nil)

	svc := NewService(store, notify)
	if err := svc.Pay("o1", "u1"); err != nil {
		t.Fatalf("Pay() = %v, want nil", err)
	}
}
