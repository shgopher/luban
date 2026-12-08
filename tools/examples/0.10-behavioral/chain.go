package main

import (
	"context"
	"errors"
)

type Order struct {
	ID    string
	State State
	Total int
	Trace []string
}

type Handler func(context.Context, *Order) error
type Middleware func(Handler) Handler

func Chain(h Handler, ms ...Middleware) Handler {
	for i := len(ms) - 1; i >= 0; i-- {
		h = ms[i](h) // 从后往前包，执行顺序 = 书写顺序
	}
	return h
}

func traced(name string) Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, o *Order) error {
			o.Trace = append(o.Trace, "→"+name)
			err := next(ctx, o)
			o.Trace = append(o.Trace, "←"+name)
			return err
		}
	}
}

func guard(ok bool) Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, o *Order) error {
			o.Trace = append(o.Trace, "→guard")
			if !ok {
				return errors.New("拒绝：风控未通过")
			}
			return next(ctx, o)
		}
	}
}

// silent 是反例：不调 next，也不返回 error。调用方以为成功了。
func silent() Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, o *Order) error {
			o.Trace = append(o.Trace, "→silent")
			return nil
		}
	}
}

func payHandler(_ context.Context, o *Order) error {
	ns, err := fire(o.State, EvPay)
	if err != nil {
		return err
	}
	o.State = ns
	if o.Total > 10000 {
		o.Total = o.Total * 8 / 10
	}
	return nil
}
