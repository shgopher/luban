package order

import (
	"os"
	"strings"
	"testing"
)

// shouldFail 读 REGRESS_FAIL 环境变量（逗号分隔的用例名），
// 用它注入「本次哪些用例失败」——真实项目里失败来自代码，这里用开关让同一份代码可复跑。
func shouldFail(name string) bool {
	for _, n := range strings.Split(os.Getenv("REGRESS_FAIL"), ",") {
		if strings.TrimSpace(n) == name {
			return true
		}
	}
	return false
}

func TestPay(t *testing.T) {
	if shouldFail("TestPay") {
		t.Fatalf("支付金额错：期望 200，得到 199")
	}
	if got := Total(100, 2); got != 200 {
		t.Fatalf("got %d", got)
	}
}

func TestCoupon(t *testing.T) {
	if shouldFail("TestCoupon") {
		t.Fatalf("优惠券未生效")
	}
}

func TestLogin(t *testing.T) {}

func TestCart(t *testing.T) {
	if shouldFail("TestCart") {
		t.Fatalf("购物车数量溢出")
	}
}
