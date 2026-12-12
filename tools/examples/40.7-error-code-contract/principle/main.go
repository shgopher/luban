// 原理版：不启 HTTP、不连数据库，只把错误穿过四层的过程打出来。
// 想验证契约怎么落地，看 ../code/ 的生产版（net/http + httptest）。
package main

import (
	"errors"
	"fmt"
)

type ErrorX struct {
	Code    int
	Reason  string
	Message string
	cause   error
}

// 实现 error 接口，才能作为错误值往上抛。
func (e *ErrorX) Error() string { return e.Reason }

var ErrUserNotFound = &ErrorX{Code: 404, Reason: "NotFound.UserNotFound", Message: "User not found."}

func FromError(err error) *ErrorX {
	if err == nil {
		return nil
	}
	var e *ErrorX
	if errors.As(err, &e) {
		return e
	}
	return &ErrorX{Code: 500, Reason: "InternalError", Message: "Internal server error."}
}

func main() {
	// 四层：store 加上下文 → biz 给出契约 → handler 加上下文 → 边界渲染
	store := fmt.Errorf("query user id=42: %w", ErrUserNotFound)
	biz := store // 业务层直接返回已定义好的 *ErrorX
	handlerErr := fmt.Errorf("GET /user/42: %w", biz)

	e := FromError(handlerErr)
	fmt.Printf("handler 看到的错误串: %s\n", handlerErr.Error())
	fmt.Printf("errors.As 取回: code=%d reason=%s\n", e.Code, e.Reason)
	fmt.Printf("边界渲染: HTTP %d + {reason:%q, message:%q}\n", e.Code, e.Reason, e.Message)

	// 对照：把 %w 写成 %v，错误链断在 handler 这一层
	lost := fmt.Errorf("GET /user/42: %v", biz)
	e2 := FromError(lost)
	fmt.Printf("换成 %%v 后: code=%d reason=%s\n", e2.Code, e2.Reason)
}
