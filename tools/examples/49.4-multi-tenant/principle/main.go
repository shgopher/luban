package main

import (
	"context"
	"errors"
	"fmt"
)

type ctxKey struct{}

func withToken(ctx context.Context, uid, tenant string) context.Context {
	return context.WithValue(ctx, ctxKey{}, [2]string{uid, tenant})
}

var ErrNoTenant = errors.New("缺少租户上下文，拒绝执行（fail closed）")

// requireTenant 是所有数据访问的必经关口：拿不到租户就不许查
func requireTenant(ctx context.Context) (uid, tenant string, err error) {
	v, ok := ctx.Value(ctxKey{}).([2]string)
	if !ok || v[1] == "" {
		return "", "", ErrNoTenant
	}
	return v[0], v[1], nil
}

type req struct {
	uid         string // 来自 token
	tokenTenant string // 来自 token
	pathTenant  string // 来自 URL /api/tenants/{tid}/orders/{oid}
	orderID     string
}

type order struct{ ID, Tenant, Owner string }

var db = map[string]order{
	"o-1": {"o-1", "t-001", "u-bob"},
	"o-3": {"o-3", "t-002", "u-bob"},
}

// GetOrder 把租户校验写进唯一的数据入口，而不是散在每个 handler 里
func GetOrder(ctx context.Context, r req) (order, error) {
	_, tenant, err := requireTenant(ctx)
	if err != nil {
		return order{}, err
	}
	if r.pathTenant != tenant { // 路径租户与令牌租户必须一致
		return order{}, fmt.Errorf("403 跨租户访问：token=%s path=%s", tenant, r.pathTenant)
	}
	o, ok := db[r.orderID]
	if !ok || o.Tenant != tenant { // 第二道闸：资源自身的租户
		return order{}, fmt.Errorf("404 资源不存在")
	}
	return o, nil
}

func main() {
	bob := withToken(context.Background(), "u-bob", "t-001")
	cases := []struct {
		name string
		ctx  context.Context
		req  req
	}{
		{"正常：本租户资源", bob, req{"u-bob", "t-001", "t-001", "o-1"}},
		{"越权：改路径租户去够别租户订单", bob, req{"u-bob", "t-001", "t-002", "o-3"}},
		{"越权：路径租户不改，直接换资源 ID", bob, req{"u-bob", "t-001", "t-001", "o-3"}},
		{"漏传租户上下文（忘了中间件）", context.Background(), req{"u-bob", "", "t-001", "o-1"}},
	}
	fmt.Println("| 场景 | 结果 |")
	fmt.Println("|---|---|")
	for _, c := range cases {
		_, err := GetOrder(c.ctx, c.req)
		res := "✅ 放行"
		if err != nil {
			res = "⛔ " + err.Error()
		}
		fmt.Printf("| %s | %s |\n", c.name, res)
	}
}
