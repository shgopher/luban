// Package main 演示错误码契约：稳定标识给机器、文案给人、HTTP 状态给网关。
package main

import "errors"

// ErrorX 是把四件事拆开后的最小错误契约。
// Error() 方法让 *ErrorX 实现 Go 的 error 接口——这是很多手写契约最容易漏的一行。
type ErrorX struct {
	Code    int    `json:"code"`    // HTTP 状态码，网关与重试中间件消费
	Reason  string `json:"reason"`  // 稳定业务码，客户端分支用；一旦发布只增不改
	Message string `json:"message"` // 用户文案，可改；绝不承载内部细节
	cause   error  // 底层原因：只进日志，不进响应
}

func (e *ErrorX) Error() string { return e.Reason }

// 预定义的业务错误。Reason 是兼容性资产，发布后含义不能变。
var (
	ErrInternal      = &ErrorX{Code: 500, Reason: "InternalError", Message: "Internal server error."}
	ErrBind          = &ErrorX{Code: 400, Reason: "BindError", Message: "Invalid request."}
	ErrUserNotFound  = &ErrorX{Code: 404, Reason: "NotFound.UserNotFound", Message: "User not found."}
	ErrPasswordWrong = &ErrorX{Code: 401, Reason: "Unauthenticated.PasswordIncorrect", Message: "Password is incorrect."}
)

// FromError 是边界取契约的唯一入口。
// errors.As 会沿 %w 链一路往外找，所以包一层、两层都能取回最里层的 *ErrorX。
// 不认识的错误一律走固定 500 契约，绝不把 err.Error() 透给客户端。
func FromError(err error) *ErrorX {
	if err == nil {
		return nil
	}
	var e *ErrorX
	if errors.As(err, &e) {
		return e
	}
	return ErrInternal
}

// render 把错误拆成 (状态码, JSON 响应体所需的字段)。
func render(err error) (int, map[string]string) {
	e := FromError(err)
	if e == nil {
		return 0, nil
	}
	return e.Code, map[string]string{"reason": e.Reason, "message": e.Message}
}
